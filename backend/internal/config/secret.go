package config

import (
	"fmt"
	"log/slog"
)

const redacted = "[REDACTED]"

// Secret is a sensitive value such as an API key or a URL that contains a password.
//
// Every print path shows a fixed mask instead of the value: fmt with any verb, encoding/json and
// log/slog. The value is kept behind a pointer, so even fmt printing a struct that holds a Secret
// in an unexported field, where fmt cannot call its methods, shows only an address. Reveal is the
// only way to read the value; call it at the point of use and nowhere else.
type Secret struct {
	value *string
}

// NewSecret wraps value.
func NewSecret(value string) Secret {
	return Secret{value: &value}
}

// Reveal returns the value, an empty string for the zero Secret.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

// String returns the mask.
func (s Secret) String() string { return redacted }

// GoString returns the mask, so %#v does not print the value either.
func (s Secret) GoString() string { return redacted }

// Format prints the mask for every verb, including %x and %q, which would otherwise format the
// underlying string.
func (s Secret) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(redacted))
}

// MarshalJSON writes the mask as a JSON string.
func (s Secret) MarshalJSON() ([]byte, error) {
	return []byte(`"` + redacted + `"`), nil
}

// LogValue makes log/slog print the mask with any handler.
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
