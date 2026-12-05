// Package toml provides a configurable pelletier/go-toml/v2 codec.
package toml

import (
	tomllib "github.com/pelletier/go-toml/v2"

	"github.com/shuiping233/ohmygochore/config"
)

// Codec encodes and decodes TOML.
type Codec struct {
	marshal   func(any) ([]byte, error)
	unmarshal func([]byte, any) error
}

// Option configures a Codec.
type Option func(*Codec)

// New returns a TOML codec.
func New(opts ...Option) *Codec {
	c := &Codec{marshal: tomllib.Marshal, unmarshal: tomllib.Unmarshal}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// WithMarshal replaces the marshal function.
func WithMarshal(fn func(any) ([]byte, error)) Option {
	return func(c *Codec) {
		if fn != nil {
			c.marshal = fn
		}
	}
}

// WithUnmarshal replaces the unmarshal function.
func WithUnmarshal(fn func([]byte, any) error) Option {
	return func(c *Codec) {
		if fn != nil {
			c.unmarshal = fn
		}
	}
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	return c.marshal(v)
}

func (c *Codec) Unmarshal(data []byte, v any) error {
	return c.unmarshal(data, v)
}

func init() {
	config.Register(config.FormatTOML, New())
}
