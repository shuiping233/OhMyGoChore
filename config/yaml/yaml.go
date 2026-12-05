// Package yaml provides a configurable go.yaml.in/yaml/v4 codec.
package yaml

import (
	yamllib "go.yaml.in/yaml/v4"

	"github.com/shuiping233/ohmygochore/config"
)

// Codec encodes and decodes YAML.
type Codec struct {
	indent int
	load   []yamllib.Option
	dump   []yamllib.Option
}

// Option configures a Codec.
type Option func(*Codec)

// New returns a YAML codec with four-space indentation by default.
func New(opts ...Option) *Codec {
	c := &Codec{indent: 4}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// WithIndent sets the dump indentation. Zero keeps the v4 default.
func WithIndent(indent int) Option {
	return func(c *Codec) { c.indent = indent }
}

// WithLoadOptions adds YAML load options.
func WithLoadOptions(opts ...yamllib.Option) Option {
	return func(c *Codec) { c.load = append(c.load, opts...) }
}

// WithDumpOptions adds YAML dump options.
func WithDumpOptions(opts ...yamllib.Option) Option {
	return func(c *Codec) { c.dump = append(c.dump, opts...) }
}

func (c *Codec) Marshal(v any) ([]byte, error) {
	opts := make([]yamllib.Option, 0, len(c.dump)+1)
	if c.indent > 0 {
		opts = append(opts, yamllib.WithIndent(c.indent))
	}
	opts = append(opts, c.dump...)
	return yamllib.Dump(v, opts...)
}

func (c *Codec) Unmarshal(data []byte, v any) error {
	return yamllib.Load(data, v, c.load...)
}

func init() {
	config.Register(config.FormatYAML, New())
}
