package json_test

import (
	stdjson "encoding/json/v2"
	"strings"
	"testing"

	"github.com/shuiping233/ohmygochore/config"
	"github.com/shuiping233/ohmygochore/config/configtest"
	configjson "github.com/shuiping233/ohmygochore/config/json"
)

type settings struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestCustomIndent(t *testing.T) {
	mem := configtest.New()
	codec := configjson.New(configjson.WithIndent("  "))
	f, err := config.Open[settings]("config.json", settings{}, config.Options[settings]{Codec: codec, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "demo"; s.Count = 2 }); err != nil {
		t.Fatal(err)
	}
	data := string(mem.Files()["config.json"])
	if !strings.Contains(data, "\n  \"name\": \"demo\"") {
		t.Fatalf("stored JSON = %q", data)
	}
	g, err := config.Open[settings]("config.json", settings{}, config.Options[settings]{Codec: codec, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Get(); got.Name != "demo" || got.Count != 2 {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestStrictUnknownMembers(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte(`{"name":"demo","extra":1}`))
	codec := configjson.New(configjson.WithUnmarshalOptions(stdjson.RejectUnknownMembers(true)))
	_, err := config.Open[settings]("config.json", settings{}, config.Options[settings]{Codec: codec, Backend: mem})
	if err == nil {
		t.Fatal("unknown member accepted")
	}
}

func TestDeterministicMap(t *testing.T) {
	mem := configtest.New()
	codec := configjson.New(configjson.WithMarshalOptions(stdjson.Deterministic(true)))
	f, err := config.Open[map[string]int]("config.json", nil, config.Options[map[string]int]{Codec: codec, Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(m *map[string]int) { *m = map[string]int{"b": 2, "a": 1} }); err != nil {
		t.Fatal(err)
	}
	data := string(mem.Files()["config.json"])
	if !strings.Contains(data, `"a": 1`) || strings.Index(data, `"a"`) > strings.Index(data, `"b"`) {
		t.Fatalf("stored JSON = %q", data)
	}
}

func TestCompact(t *testing.T) {
	codec := configjson.New(configjson.WithIndent(""))
	data, err := codec.Marshal(settings{Name: "demo", Count: 2})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "\n") {
		t.Fatalf("compact JSON has a newline: %q", data)
	}
}
