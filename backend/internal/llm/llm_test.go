package llm

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"goulash/internal/config"
	"goulash/internal/outbound"
)

const testKey = "sk-or-test-key"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func client(t *testing.T, status int, reply string, seen *map[string]any) *Client {
	t.Helper()
	c := New(config.NewSecret(testKey), "test/model")
	c.http.Attempts = 1
	c.http.HTTP.Transport = outbound.Guard(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testKey {
			t.Errorf("Authorization = %q", got)
		}
		if seen != nil {
			if err := json.NewDecoder(r.Body).Decode(seen); err != nil {
				t.Error(err)
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	}))
	return c
}

func chat(content string, finish string) string {
	b, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"finish_reason": finish, "message": map[string]any{"content": content}}},
		"usage":   map[string]any{"prompt_tokens": 100, "completion_tokens": 20, "cost": 0.0001},
	})
	return string(b)
}

type card struct {
	Name string `json:"name"`
}

var req = Request{System: "s", User: "u", Name: "card", Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 500}

func TestJSONDecodesTheAnswerAndSendsAStrictSchema(t *testing.T) {
	var sent map[string]any
	c := client(t, 200, chat(`{"name":"Молпром"}`, "stop"), &sent)
	var out card
	usage, err := c.JSON(t.Context(), req, &out)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "Молпром" || usage.PromptTokens != 100 {
		t.Errorf("out %+v, usage %+v", out, usage)
	}
	format := sent["response_format"].(map[string]any)["json_schema"].(map[string]any)
	if format["strict"] != true || format["name"] != "card" {
		t.Errorf("response_format = %v", format)
	}
	// With require_parameters, OpenRouter routes only to providers that support every parameter
	// sent, and the providers of Claude Haiku 5.5 take no temperature: sending one made every
	// request fail with 404 "No endpoints found".
	if _, ok := sent["temperature"]; ok {
		t.Error("the request sets temperature, which some providers do not support")
	}
	provider := sent["provider"].(map[string]any)
	if provider["require_parameters"] != true || provider["data_collection"] != "deny" {
		t.Errorf("provider = %v", provider)
	}
}

func TestJSONRejectsUnusableAnswers(t *testing.T) {
	cases := map[string]string{
		"cut off":       chat(`{"name":"Мол`, "length"),
		"unknown field": chat(`{"name":"x","admin":true}`, "stop"),
		"not json":      chat(`Конечно! Вот ответ`, "stop"),
		"two values":    chat(`{"name":"a"}{"name":"b"}`, "stop"),
		"no choices":    `{"choices":[]}`,
	}
	for name, reply := range cases {
		var out card
		if _, err := client(t, 200, reply, nil).JSON(t.Context(), req, &out); !errors.Is(err, ErrBadAnswer) {
			t.Errorf("%s: err = %v, want ErrBadAnswer", name, err)
		}
	}
}

func TestJSONReportsAnErrorInsideA200(t *testing.T) {
	var out card
	_, err := client(t, 200, `{"error":{"code":402,"message":"no credits"}}`, nil).JSON(t.Context(), req, &out)
	if se, ok := errors.AsType[*outbound.StatusError](err); !ok || se.Status != 402 {
		t.Errorf("err = %v, want status 402", err)
	}
}
