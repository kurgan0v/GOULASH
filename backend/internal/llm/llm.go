// Package llm asks a language model through OpenRouter for an answer that must match a JSON
// schema.
//
// The model only ever reads text and answers with data: it has no tools, so text from a web page
// that tries to instruct it can at worst spoil the one answer, and the caller still checks every
// value of that answer before using it.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

const endpoint = "https://openrouter.ai/api/v1/chat/completions"

// ErrBadAnswer is an answer of the model that cannot be used: cut off, empty, or not matching the
// schema. It is not retried: the same prompt is likely to fail the same way.
var ErrBadAnswer = errors.New("llm: the model's answer does not match the schema")

// Client calls one model.
type Client struct {
	http  *outbound.Client
	key   config.Secret
	model string
}

// New returns a client of model, such as "anthropic/claude-haiku-5.5".
func New(key config.Secret, model string) *Client {
	return &Client{http: outbound.New("openrouter", 90*time.Second), key: key, model: model}
}

// Request is one question to the model.
type Request struct {
	// System says what the model does; User is the material, which may be untrusted text.
	System, User string
	// Name names the schema, as OpenRouter requires.
	Name string
	// Schema is a JSON schema with every property required and no additional properties, as
	// strict structured outputs require.
	Schema json.RawMessage
	// MaxTokens caps the answer.
	MaxTokens int
}

// Usage is what one answer cost.
type Usage struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	Cost             float64 `json:"cost"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type body struct {
	Model          string    `json:"model"`
	Messages       []message `json:"messages"`
	MaxTokens      int       `json:"max_tokens"`
	ResponseFormat struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Name   string          `json:"name"`
			Strict bool            `json:"strict"`
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	} `json:"response_format"`
	Provider struct {
		// RequireParameters sends the request only to providers that honour the schema.
		RequireParameters bool `json:"require_parameters"`
		// DataCollection "deny" keeps the request away from providers that store or train on it.
		DataCollection string `json:"data_collection"`
	} `json:"provider"`
}

type answer struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content *string `json:"content"`
		} `json:"message"`
		Error *apiError `json:"error"`
	} `json:"choices"`
	Usage Usage     `json:"usage"`
	Error *apiError `json:"error"`
}

type apiError struct {
	Code int `json:"code"`
}

// JSON asks the model and decodes its answer into out, which must be a pointer to a struct whose
// fields match the schema; an answer with fields the struct does not have is rejected.
func (c *Client) JSON(ctx context.Context, r Request, out any) (Usage, error) {
	var b body
	b.Model = c.model
	b.Messages = []message{{Role: "system", Content: r.System}, {Role: "user", Content: r.User}}
	b.MaxTokens = r.MaxTokens
	b.ResponseFormat.Type = "json_schema"
	b.ResponseFormat.JSONSchema.Name = r.Name
	b.ResponseFormat.JSONSchema.Strict = true
	b.ResponseFormat.JSONSchema.Schema = r.Schema
	b.Provider.RequireParameters = true
	b.Provider.DataCollection = "deny"
	payload, err := json.Marshal(b)
	if err != nil {
		return Usage{}, fmt.Errorf("llm: encoding the request: %w", err)
	}

	raw, err := c.http.Do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key.Reveal())
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Title", "Goulash supplier search")
		return req, nil
	})
	if err != nil {
		return Usage{}, err
	}

	var a answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return Usage{}, fmt.Errorf("%w: the answer is not JSON", ErrBadAnswer)
	}
	if a.Error != nil {
		return a.Usage, &outbound.StatusError{Service: "openrouter", Status: a.Error.Code}
	}
	if len(a.Choices) == 0 {
		return a.Usage, fmt.Errorf("%w: no choices", ErrBadAnswer)
	}
	ch := a.Choices[0]
	if ch.Error != nil {
		return a.Usage, &outbound.StatusError{Service: "openrouter", Status: ch.Error.Code}
	}
	if ch.FinishReason == "length" {
		return a.Usage, fmt.Errorf("%w: the answer was cut off at %d tokens", ErrBadAnswer, r.MaxTokens)
	}
	if ch.Message.Content == nil || *ch.Message.Content == "" {
		return a.Usage, fmt.Errorf("%w: empty content", ErrBadAnswer)
	}

	dec := json.NewDecoder(bytes.NewReader([]byte(*ch.Message.Content)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return a.Usage, fmt.Errorf("%w: %w", ErrBadAnswer, err)
	}
	if dec.More() {
		return a.Usage, fmt.Errorf("%w: text after the JSON value", ErrBadAnswer)
	}
	return a.Usage, nil
}
