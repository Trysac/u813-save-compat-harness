package savecompatharness

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"
)

// RuleEqual requires the new value to equal the stored expectation.
const RuleEqual = "equal"

// RuleNoDecrease requires numbers not to shrink and lists not to lose elements.
const RuleNoDecrease = "no-decrease"

// DefaultFuturePrefix is prepended to a save to build the future-version mutant.
const DefaultFuturePrefix = "FUTURE-VERSION\n"

const defaultTimeoutMS = 5000

const maxTimeoutMS = 600000

// Conversion declares how an expected value changes when a save of an older format is opened.
type Conversion struct {
	// Multiply scales a numeric expected value; it is 1 when unset.
	Multiply *float64 `json:"multiply,omitempty"`

	// Add is added after scaling.
	Add float64 `json:"add,omitempty"`

	// Map translates expected values, keyed by the string or by the JSON text of the value.
	Map map[string]any `json:"map,omitempty"`
}

// FieldRule is the rule of one progress field.
type FieldRule struct {
	// Rule is RuleEqual or RuleNoDecrease.
	Rule string `json:"rule"`
}

// Config is the limits file of one game.
type Config struct {
	// CurrentFormat is the save format number the new build writes.
	CurrentFormat int `json:"current_format"`

	// Fields holds one rule per progress field.
	Fields map[string]FieldRule `json:"fields"`

	// Conversions is keyed by an old format number; presence declares the conversion.
	Conversions map[string]map[string]Conversion `json:"conversions,omitempty"`

	// TimeoutMS is the time allowed for one game command run; 5000 when zero.
	TimeoutMS int `json:"timeout_ms,omitempty"`

	// FuturePrefix is prepended to a save to build the future-version mutant.
	FuturePrefix string `json:"future_prefix,omitempty"`
}

// Timeout returns the game command timeout.
func (c Config) Timeout() time.Duration {
	return time.Duration(c.TimeoutMS) * time.Millisecond
}

// ParseConfig validates a limits file and returns it with the sha256 of its bytes.
func ParseConfig(data []byte) (Config, string, error) {
	if len(data) > MaxConfigBytes {
		return Config{}, "", newError(CodeLimit, "limits file exceeds %d bytes", MaxConfigBytes)
	}
	if !jsonDepthOK(data, MaxJSONDepth) {
		return Config{}, "", newError(CodeConfig, "limits file is nested too deeply")
	}
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, "", newError(CodeConfig, "limits file is not valid: %v", err)
	}
	if dec.More() {
		return Config{}, "", newError(CodeConfig, "limits file has trailing data")
	}
	if err := cfg.validate(); err != nil {
		return Config{}, "", err
	}
	return cfg, sha256Hex(data), nil
}

func (c *Config) validate() error {
	if c.CurrentFormat < 1 {
		return newError(CodeConfig, "current_format must be at least 1")
	}
	if len(c.Fields) == 0 {
		return newError(CodeConfig, "fields must declare at least one rule")
	}
	for name, fr := range c.Fields {
		if name == "" || (fr.Rule != RuleEqual && fr.Rule != RuleNoDecrease) {
			return newError(CodeConfig, "field %q needs rule %q or %q", name, RuleEqual, RuleNoDecrease)
		}
	}
	for key, fields := range c.Conversions {
		n, err := strconv.Atoi(key)
		if err != nil || n < 1 {
			return newError(CodeConfig, "conversion key %q must be a format number", key)
		}
		for name := range fields {
			if _, ok := c.Fields[name]; !ok {
				return newError(CodeConfig, "conversion for unknown field %q", name)
			}
		}
	}
	if c.TimeoutMS < 0 || c.TimeoutMS > maxTimeoutMS {
		return newError(CodeConfig, "timeout_ms must be between 0 and %d", maxTimeoutMS)
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = defaultTimeoutMS
	}
	if c.FuturePrefix == "" {
		c.FuturePrefix = DefaultFuturePrefix
	}
	return nil
}

// jsonDepthOK reports whether the nesting of brackets stays within max.
func jsonDepthOK(b []byte, max int) bool {
	depth := 0
	inString := false
	escaped := false
	for _, c := range b {
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			depth++
			if depth > max {
				return false
			}
		case '}', ']':
			depth--
		}
	}
	return true
}
