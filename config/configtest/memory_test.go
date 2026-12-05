package configtest_test

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/shuiping233/ohmygochore/config/configtest"
)

func TestMemory(t *testing.T) {
	mem := configtest.New()
	if _, err := mem.ReadFile("config.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing read error = %v", err)
	}
	if _, err := mem.Stat("config.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing stat error = %v", err)
	}
	mem.Seed("config.json", []byte("one"))
	data, err := mem.ReadFile("config.json")
	if err != nil || string(data) != "one" {
		t.Fatalf("read = %q, %v", data, err)
	}
	info, err := mem.Stat("config.json")
	if err != nil || info.Size() != 3 || info.IsDir() {
		t.Fatalf("stat = %+v, %v", info, err)
	}
	if err := mem.WriteFileAtomic("config.json", []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := string(mem.Files()["config.json"]); got != "two" {
		t.Fatalf("files = %q", got)
	}
	data[0] = 'X'
	if got := string(mem.Files()["config.json"]); got != "two" {
		t.Fatalf("Files leaked a slice: %q", got)
	}
}
