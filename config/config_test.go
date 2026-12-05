package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shuiping233/ohmygochore/config"
	"github.com/shuiping233/ohmygochore/config/configtest"
)

type settings struct {
	Version int      `json:"version"`
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitempty"`
}

func defaults() settings {
	return settings{Version: 1, Name: "default"}
}

func TestNewAndUpdate(t *testing.T) {
	mem := configtest.New()
	f, err := config.New[settings]("config.json", defaults(), config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if f.Path() != "config.json" || f.Format() != config.FormatJSON {
		t.Fatalf("path = %q format = %s", f.Path(), f.Format())
	}
	if got := f.Get(); got.Name != "default" {
		t.Fatalf("defaults = %+v", got)
	}
	if err := f.Update(func(s *settings) { s.Name = "updated"; s.Tags = []string{"a"} }); err != nil {
		t.Fatal(err)
	}
	data := string(mem.Files()["config.json"])
	if !strings.Contains(data, `"name": "updated"`) {
		t.Fatalf("stored JSON = %q", data)
	}
	g, err := config.Open[settings]("config.json", settings{}, config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Get(); got.Name != "updated" || len(got.Tags) != 1 {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestOpenMissingUsesDefaults(t *testing.T) {
	mem := configtest.New()
	f, err := config.Open[settings]("config.json", defaults(), config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Get(); got.Name != "default" {
		t.Fatalf("defaults = %+v", got)
	}
	if len(mem.Files()) != 0 {
		t.Fatalf("Open created files: %v", mem.Files())
	}
}

func TestOpenKeepsDefaultsForMissingFields(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte(`{"name":"partial"}`))
	f, err := config.Open[settings]("config.json", defaults(), config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	got := f.Get()
	if got.Version != 1 || got.Name != "partial" {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestOpenDecodeError(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte("{"))
	_, err := config.Open[settings]("config.json", defaults(), config.Options[settings]{Backend: mem})
	var cfgErr *config.Error
	if !errors.As(err, &cfgErr) || cfgErr.Kind != config.ErrLoadDecode {
		t.Fatalf("error = %v", err)
	}
}

func TestYAMLCodecNotRegistered(t *testing.T) {
	_, err := config.New[settings]("config.yaml", defaults(), config.Options[settings]{Format: config.FormatYAML})
	if !errors.Is(err, config.ErrCodecNotRegistered) {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "config/yaml") {
		t.Fatalf("error does not name the codec package: %v", err)
	}
}

func TestUnknownFormat(t *testing.T) {
	_, err := config.New[settings]("config.bin", defaults(), config.Options[settings]{Format: config.Format(99)})
	if !errors.Is(err, config.ErrUnknownFormat) {
		t.Fatalf("error = %v", err)
	}
}

func TestNormalize(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte("{}"))
	normalize := func(s *settings) {
		if s.Name == "" {
			s.Name = "normalized"
		}
	}
	f, err := config.Open[settings]("config.json", settings{}, config.Options[settings]{Backend: mem, Normalize: normalize})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Get(); got.Name != "normalized" {
		t.Fatalf("loaded = %+v", got)
	}
	if err := f.Update(func(s *settings) { s.Name = "" }); err != nil {
		t.Fatal(err)
	}
	if got := f.Get(); got.Name != "normalized" {
		t.Fatalf("updated = %+v", got)
	}
}

func TestUpdateAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.json")
	f, err := config.New[settings](path, defaults(), config.Options[settings]{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "disk" }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"name": "disk"`) {
		t.Fatalf("file = %q", data)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".config-") {
			t.Fatalf("temporary file left: %s", entry.Name())
		}
	}
	g, err := config.Open[settings](path, settings{}, config.Options[settings]{})
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Get(); got.Name != "disk" {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestEmptyPathIsMemory(t *testing.T) {
	f, err := config.New[settings]("", defaults(), config.Options[settings]{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(s *settings) { s.Name = "memory" }); err != nil {
		t.Fatal(err)
	}
	if got := f.Get(); got.Name != "memory" {
		t.Fatalf("value = %+v", got)
	}
}

func TestFormatExt(t *testing.T) {
	cases := map[config.Format]string{
		config.FormatJSON: ".json",
		config.FormatYAML: ".yaml",
		config.FormatTOML: ".toml",
	}
	for format, want := range cases {
		if got := format.Ext(); got != want {
			t.Errorf("%s.Ext() = %q, want %q", format, got, want)
		}
	}
	if got := config.Format(99).Ext(); got != "" {
		t.Errorf("unknown Ext() = %q", got)
	}
}

func sources() []config.Source {
	return []config.Source{
		{Path: "config.json", Format: config.FormatJSON},
		{Path: "config.yaml", Format: config.FormatJSON},
	}
}

func TestOpenFirstConflict(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte("{}"))
	mem.Seed("config.yaml", []byte("{}"))
	_, err := config.OpenFirst[settings](sources(), defaults(), config.Options[settings]{Backend: mem})
	var multi *config.MultipleFilesError
	if !errors.As(err, &multi) {
		t.Fatalf("error = %v", err)
	}
	if len(multi.Sources) != 2 {
		t.Fatalf("conflicts = %+v", multi.Sources)
	}
}

func TestOpenFirstPicksExistingAndWritesBack(t *testing.T) {
	mem := configtest.New()
	mem.Seed("override.json", []byte(`{"name":"override"}`))
	candidates := []config.Source{
		{Path: "config.json", Format: config.FormatJSON},
		{Path: "override.json", Format: config.FormatJSON},
	}
	f, err := config.OpenFirst[settings](candidates, defaults(), config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if f.Path() != "override.json" {
		t.Fatalf("path = %q", f.Path())
	}
	if got := f.Get(); got.Name != "override" {
		t.Fatalf("value = %+v", got)
	}
	if err := f.Update(func(s *settings) { s.Name = "updated" }); err != nil {
		t.Fatal(err)
	}
	if _, ok := mem.Files()["config.json"]; ok {
		t.Fatal("wrote to the missing source")
	}
	if !strings.Contains(string(mem.Files()["override.json"]), `"name": "updated"`) {
		t.Fatalf("override = %q", mem.Files()["override.json"])
	}
}

func TestOpenFirstNoneUsesFirst(t *testing.T) {
	mem := configtest.New()
	candidates := []config.Source{
		{Path: "config.json", Format: config.FormatJSON},
		{Path: "override.json", Format: config.FormatJSON},
	}
	f, err := config.OpenFirst[settings](candidates, defaults(), config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if f.Path() != "config.json" {
		t.Fatalf("path = %q", f.Path())
	}
	if err := f.Update(func(s *settings) { s.Name = "first" }); err != nil {
		t.Fatal(err)
	}
	if _, ok := mem.Files()["config.json"]; !ok {
		t.Fatal("did not write to the first source")
	}
	if _, ok := mem.Files()["override.json"]; ok {
		t.Fatal("wrote to a later source")
	}
}

func TestOpenFirstDecodeErrorDoesNotFallThrough(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte("{"))
	mem.Seed("override.json", []byte(`{"name":"ok"}`))
	candidates := []config.Source{
		{Path: "config.json", Format: config.FormatJSON},
		{Path: "override.json", Format: config.FormatJSON},
	}
	_, err := config.OpenFirst[settings](candidates, defaults(), config.Options[settings]{Backend: mem})
	var cfgErr *config.Error
	if !errors.As(err, &cfgErr) || cfgErr.Kind != config.ErrLoadDecode {
		t.Fatalf("error = %v", err)
	}
}

func TestOpenFirstDifferentStemsPickFirst(t *testing.T) {
	mem := configtest.New()
	mem.Seed("config.json", []byte(`{"name":"first"}`))
	mem.Seed("override.json", []byte(`{"name":"second"}`))
	candidates := []config.Source{
		{Path: "config.json", Format: config.FormatJSON},
		{Path: "override.json", Format: config.FormatJSON},
	}
	f, err := config.OpenFirst[settings](candidates, defaults(), config.Options[settings]{Backend: mem})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Get(); got.Name != "first" {
		t.Fatalf("value = %+v", got)
	}
}

func TestOpenFirstEmptySources(t *testing.T) {
	_, err := config.OpenFirst[settings](nil, defaults(), config.Options[settings]{})
	if err == nil {
		t.Fatal("empty sources accepted")
	}
}

func TestOpenFirstDuplicatePath(t *testing.T) {
	candidates := []config.Source{
		{Path: "config.json", Format: config.FormatJSON},
		{Path: "config.json", Format: config.FormatYAML},
	}
	_, err := config.OpenFirst[settings](candidates, defaults(), config.Options[settings]{})
	if !errors.Is(err, config.ErrDuplicateSource) {
		t.Fatalf("error = %v", err)
	}
}
