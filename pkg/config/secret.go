package config

import (
	"encoding/json"
	"log/slog"
)

// redacted is what a Secret prints, logs and encodes as.
const redacted = "[redacted]"

// Secret holds a secret value, such as a password or an API key. Every
// service gets its secrets as env vars: locally from .env, and in Cloud Run
// from Secret Manager references that Cloud Run turns into env vars. So a
// secret is loaded the same way everywhere, with SecretString.
//
// A Secret never shows its value when it is printed (fmt, including %v and
// %#v of a struct holding it), logged (log/slog) or encoded (JSON, text).
// Call Reveal only where the value is used, such as opening a connection.
type Secret struct {
	value string
}

// NewSecret wraps a value as a Secret.
func NewSecret(value string) Secret { return Secret{value: value} }

// SecretString returns the env var as a Secret, or def when unset or empty.
func SecretString(key, def string) Secret { return NewSecret(String(key, def)) }

// Reveal returns the secret value.
func (s Secret) Reveal() string { return s.value }

// IsSet reports whether the secret has a value.
func (s Secret) IsSet() bool { return s.value != "" }

// String implements fmt.Stringer.
func (s Secret) String() string { return s.redact() }

// GoString implements fmt.GoStringer, for %#v.
func (s Secret) GoString() string { return s.redact() }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(s.redact()) }

// MarshalText implements encoding.TextMarshaler.
func (s Secret) MarshalText() ([]byte, error) { return []byte(s.redact()), nil }

// MarshalJSON implements json.Marshaler.
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(s.redact()) }

// redact shows whether the secret is set, never its value.
func (s Secret) redact() string {
	if s.value == "" {
		return ""
	}
	return redacted
}
