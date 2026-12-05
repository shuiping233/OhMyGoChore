package toml_test

import (
	"strings"
	"testing"

	"github.com/shuiping233/ohmygochore/config"
	"github.com/shuiping233/ohmygochore/config/configtest"
	configtoml "github.com/shuiping233/ohmygochore/config/toml"
)

type settings struct {
	Name  string `toml:"name"`
	Count int    `toml:"count"`
}

func TestRoundTrip(t *testing.T) {
	mem := configtest.New()
	f, err := config.Open[settings]("config.toml", settings{}, config.Options[settings]{Format: config.FormatTOML, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "demo"; s.Count = 2 }); err != nil {
		t.Fatal(err)
	}
	data := string(mem.Files()["config.toml"])
	if !strings.Contains(data, `name = 'demo'`) && !strings.Contains(data, `name = "demo"`) {
		t.Fatalf("stored TOML = %q", data)
	}
	g, err := config.Open[settings]("config.toml", settings{}, config.Options[settings]{Format: config.FormatTOML, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Get(); got.Name != "demo" || got.Count != 2 {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestCustomMarshal(t *testing.T) {
	mem := configtest.New()
	codec := configtoml.New(configtoml.WithMarshal(func(any) ([]byte, error) {
		return []byte("name = \"custom\"\n"), nil
	}))
	f, err := config.Open[settings]("config.toml", settings{}, config.Options[settings]{Format: config.FormatTOML, Codec: codec, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "ignored" }); err != nil {
		t.Fatal(err)
	}
	if got := string(mem.Files()["config.toml"]); !strings.Contains(got, `name = "custom"`) {
		t.Fatalf("stored TOML = %q", got)
	}
}
