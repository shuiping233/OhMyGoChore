package yaml_test

import (
	"strings"
	"testing"

	yamllib "go.yaml.in/yaml/v4"

	"github.com/shuiping233/ohmygochore/config"
	"github.com/shuiping233/ohmygochore/config/configtest"
	configyaml "github.com/shuiping233/ohmygochore/config/yaml"
)

type settings struct {
	Name  string `yaml:"name"`
	Count int    `yaml:"count"`
}

func TestRoundTrip(t *testing.T) {
	mem := configtest.New()
	f, err := config.Open[settings]("config.yaml", settings{}, config.Options[settings]{Format: config.FormatYAML, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "demo"; s.Count = 2 }); err != nil {
		t.Fatal(err)
	}
	data := string(mem.Files()["config.yaml"])
	if !strings.Contains(data, "name: demo") {
		t.Fatalf("stored YAML = %q", data)
	}
	g, err := config.Open[settings]("config.yaml", settings{}, config.Options[settings]{Format: config.FormatYAML, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Get(); got.Name != "demo" || got.Count != 2 {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestCustomIndent(t *testing.T) {
	mem := configtest.New()
	codec := configyaml.New(configyaml.WithIndent(2))
	f, err := config.Open[settings]("config.yaml", settings{}, config.Options[settings]{Format: config.FormatYAML, Codec: codec, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "demo" }); err != nil {
		t.Fatal(err)
	}
	if got := string(mem.Files()["config.yaml"]); !strings.Contains(got, "name: demo") {
		t.Fatalf("stored YAML = %q", got)
	}
}

func TestKnownFields(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.yaml", []byte("name: demo\nextra: 1\n"))
	codec := configyaml.New(configyaml.WithLoadOptions(yamllib.WithKnownFields()))
	_, err := config.Open[settings]("config.yaml", settings{}, config.Options[settings]{Format: config.FormatYAML, Codec: codec, Backend: mem})
	if err == nil {
		t.Fatal("unknown YAML field accepted")
	}
}
