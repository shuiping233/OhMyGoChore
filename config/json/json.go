// Package json provides a configurable encoding/json/v2 codec.
package json

import (
	"encoding/json/jsontext"
	stdjson "encoding/json/v2"
)

// Codec encodes and decodes JSON v2.
type Codec struct {
	indent    string
	marshal   []stdjson.Options
	unmarshal []stdjson.Options
}

// Option configures a Codec.
type Option func(*Codec)

// New returns a JSON codec with four-space indentation by default.
func New(opts ...Option) *Codec {
	c := &Codec{indent: "    "}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// WithIndent sets the indentation. An empty indent writes compact JSON.
func WithIndent(indent string) Option {
	return func(c *Codec) { c.indent = indent }
}

// WithMarshalOptions adds encoding/json/v2 marshal options.
func WithMarshalOptions(opts ...stdjson.Options) Option {
	return func(c *Codec) { c.marshal = append(c.marshal, opts...) }
}

// WithUnmarshalOptions adds encoding/json/v2 unmarshal options.
func WithUnmarshalOptions(opts ...stdjson.Options) Option {
	return func(c *Codec) { c.unmarshal = append(c.unmarshal, opts...) }
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	opts := make([]stdjson.Options, 0, len(c.marshal)+1)
	if c.indent != "" {
		opts = append(opts, jsontext.WithIndent(c.indent))
	}
	opts = append(opts, c.marshal...)
	return stdjson.Marshal(v, opts...)
}

func (c *Codec) Unmarshal(data []byte, v any) error {
	return stdjson.Unmarshal(data, v, c.unmarshal...)
}
