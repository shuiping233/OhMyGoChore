package config

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

type defaultJSONCodec struct{}

func (defaultJSONCodec) Marshal(v any) ([]byte, error) {
	return json.Marshal(v, jsontext.WithIndent("    "))
}

func (defaultJSONCodec) Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
