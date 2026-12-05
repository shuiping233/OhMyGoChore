package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Format names a configuration file format.
type Format uint8

const (
	FormatJSON Format = iota
	FormatYAML
	FormatTOML
)

// String returns the format name.
func (f Format) String() string {
	switch f {
	case FormatJSON:
		return "json"
	case FormatYAML:
		return "yaml"
	case FormatTOML:
		return "toml"
	default:
		return fmt.Sprintf("format(%d)", f)
	}
}

// Ext returns the conventional file extension, with the dot.
func (f Format) Ext() string {
	switch f {
	case FormatJSON:
		return ".json"
	case FormatYAML:
		return ".yaml"
	case FormatTOML:
		return ".toml"
	default:
		return ""
	}
}

func (f Format) valid() bool {
	return f == FormatJSON || f == FormatYAML || f == FormatTOML
}

func (f Format) importPath() string {
	switch f {
	case FormatYAML:
		return "github.com/shuiping233/ohmygochore/config/yaml"
	case FormatTOML:
		return "github.com/shuiping233/ohmygochore/config/toml"
	default:
		return ""
	}
}

// Codec encodes and decodes one configuration format.
type Codec interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
}

var (
	ErrUnknownFormat      = errors.New("config: unknown format")
	ErrCodecNotRegistered = errors.New("config: codec not registered")
	ErrDuplicateSource    = errors.New("config: duplicate source")
)

var registry = struct {
	mu     sync.RWMutex
	codecs map[Format]Codec
}{codecs: map[Format]Codec{FormatJSON: defaultJSONCodec{}}}

// Register adds a codec for a format. JSON is built in; codec packages call
// Register from init. It panics on a duplicate or invalid registration.
func Register(format Format, codec Codec) {
	if !format.valid() {
		panic(fmt.Sprintf("config: register %s", format))
	}
	if format == FormatJSON {
		panic("config: JSON is built in")
	}
	if codec == nil {
		panic("config: register nil codec")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.codecs[format] != nil {
		panic(fmt.Sprintf("config: codec for %s already registered", format))
	}
	registry.codecs[format] = codec
}

func codecFor(format Format, explicit map[Format]Codec) (Codec, error) {
	if codec := explicit[format]; codec != nil {
		return codec, nil
	}
	registry.mu.RLock()
	codec := registry.codecs[format]
	registry.mu.RUnlock()
	if codec != nil {
		return codec, nil
	}
	if !format.valid() {
		return nil, fmt.Errorf("%w: %s", ErrUnknownFormat, format)
	}
	return nil, fmt.Errorf("%w: %s; import %s", ErrCodecNotRegistered, format, format.importPath())
}

// Options configures New, Open and OpenFirst.
type Options[T any] struct {
	// Format is the file format; zero is JSON.
	Format Format
	// Codec overrides the codec for Format.
	Codec Codec
	// Codecs overrides codecs by format, used by OpenFirst for its sources.
	Codecs map[Format]Codec
	// Backend replaces the filesystem backend; nil is the OS backend.
	Backend Backend
	// Normalize adjusts a value after loading and after each update.
	Normalize func(*T)
}

func (o Options[T]) codecFor(format Format) (Codec, error) {
	if o.Codec != nil && format == o.Format {
		return o.Codec, nil
	}
	return codecFor(format, o.Codecs)
}

func (o Options[T]) backend() Backend {
	if o.Backend != nil {
		return o.Backend
	}
	return osBackend{}
}

// ErrorKind names the stage a config error came from.
type ErrorKind uint8

const (
	ErrLoadRead ErrorKind = iota
	ErrLoadDecode
	ErrSaveEncode
	ErrSaveWrite
)

// Error is a config load or save error.
type Error struct {
	Kind ErrorKind
	Path string
	Err  error
}

func (e *Error) Error() string {
	stage := "config"
	switch e.Kind {
	case ErrLoadRead:
		stage = "read config"
	case ErrLoadDecode:
		stage = "decode config"
	case ErrSaveEncode:
		stage = "encode config"
	case ErrSaveWrite:
		stage = "write config"
	}
	return fmt.Sprintf("%s %q: %v", stage, e.Path, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// File is a typed configuration value backed by one file.
type File[T any] struct {
	mu        sync.RWMutex
	path      string
	format    Format
	codec     Codec
	backend   Backend
	value     T
	normalize func(*T)
}

func newFile[T any](path string, format Format, codec Codec, backend Backend, defaults T, normalize func(*T)) *File[T] {
	if normalize != nil {
		normalize(&defaults)
	}
	return &File[T]{
		path:      path,
		format:    format,
		codec:     codec,
		backend:   backend,
		value:     defaults,
		normalize: normalize,
	}
}

// New creates a File without reading it. An empty path keeps the value in
// memory and makes Update skip disk writes.
func New[T any](path string, defaults T, opts Options[T]) (*File[T], error) {
	if !opts.Format.valid() {
		return nil, fmt.Errorf("%w: %s", ErrUnknownFormat, opts.Format)
	}
	codec, err := opts.codecFor(opts.Format)
	if err != nil {
		return nil, err
	}
	return newFile(path, opts.Format, codec, opts.backend(), defaults, opts.Normalize), nil
}

// Open creates a File and loads it. A missing file keeps defaults; a decode
// error returns the error and lets the caller decide whether to call New.
func Open[T any](path string, defaults T, opts Options[T]) (*File[T], error) {
	f, err := New(path, defaults, opts)
	if err != nil {
		return nil, err
	}
	if err := f.load(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *File[T]) load() error {
	if f.path == "" {
		return nil
	}
	data, err := f.backend.ReadFile(f.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return &Error{Kind: ErrLoadRead, Path: f.path, Err: err}
	}
	var value = f.value
	if err := f.codec.Unmarshal(data, &value); err != nil {
		return &Error{Kind: ErrLoadDecode, Path: f.path, Err: err}
	}
	if f.normalize != nil {
		f.normalize(&value)
	}
	f.mu.Lock()
	f.value = value
	f.mu.Unlock()
	return nil
}

// Path returns the file path.
func (f *File[T]) Path() string { return f.path }

// Format returns the file format.
func (f *File[T]) Format() Format { return f.format }

// Get returns the current value. Callers that mutate slices or maps must
// copy them before sharing.
func (f *File[T]) Get() T {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.value
}

// Update changes the value, normalizes it, and writes it atomically. A write
// error leaves the in-memory value changed.
func (f *File[T]) Update(fn func(*T)) error {
	if fn == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	fn(&f.value)
	if f.normalize != nil {
		f.normalize(&f.value)
	}
	data, err := f.codec.Marshal(f.value)
	if err != nil {
		return &Error{Kind: ErrSaveEncode, Path: f.path, Err: err}
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	if f.path == "" {
		return nil
	}
	if err := f.backend.WriteFileAtomic(f.path, data, 0o600); err != nil {
		return &Error{Kind: ErrSaveWrite, Path: f.path, Err: err}
	}
	return nil
}

// Source is one candidate file for OpenFirst.
type Source struct {
	Path   string
	Format Format
}

// MultipleFilesError means files with the same base name but different
// extensions exist at once.
type MultipleFilesError struct {
	Sources []Source
}

func (e *MultipleFilesError) Error() string {
	var b strings.Builder
	b.WriteString("config: multiple files with the same name: ")
	for i, source := range e.Sources {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s (%s)", source.Path, source.Format)
	}
	b.WriteString("; keep one")
	return b.String()
}

var knownExtensions = []string{".json", ".yaml", ".yml", ".toml"}

func conflictKey(path string) string {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	lower := strings.ToLower(base)
	for _, ext := range knownExtensions {
		if strings.HasSuffix(lower, ext) {
			base = base[:len(base)-len(ext)]
			break
		}
	}
	key := filepath.Join(dir, base)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

// OpenFirst opens the first existing source in order. If several sources
// with the same base name and different known extensions exist, it returns
// MultipleFilesError instead of picking one. A decode error does not fall
// through to the next source.
func OpenFirst[T any](sources []Source, defaults T, opts Options[T]) (*File[T], error) {
	if len(sources) == 0 {
		return nil, errors.New("config: no sources")
	}

	unique := make([]Source, 0, len(sources))
	codecs := make([]Codec, 0, len(sources))
	seen := map[string]Format{}
	for _, source := range sources {
		if source.Path == "" {
			return nil, errors.New("config: empty source path")
		}
		if !source.Format.valid() {
			return nil, fmt.Errorf("%w: %s", ErrUnknownFormat, source.Format)
		}
		if previous, ok := seen[source.Path]; ok {
			if previous != source.Format {
				return nil, fmt.Errorf("%w: %s (%s and %s)", ErrDuplicateSource, source.Path, previous, source.Format)
			}
			continue
		}
		codec, err := opts.codecFor(source.Format)
		if err != nil {
			return nil, err
		}
		seen[source.Path] = source.Format
		unique = append(unique, source)
		codecs = append(codecs, codec)
	}

	existing := make([]int, 0, len(unique))
	for i, source := range unique {
		info, err := opts.backend().Stat(source.Path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, &Error{Kind: ErrLoadRead, Path: source.Path, Err: err}
		}
		if info.IsDir() {
			return nil, &Error{Kind: ErrLoadRead, Path: source.Path, Err: errors.New("is a directory")}
		}
		existing = append(existing, i)
	}

	groups := map[string][]int{}
	keys := make([]string, 0, len(existing))
	for _, i := range existing {
		key := conflictKey(unique[i].Path)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], i)
	}
	for _, key := range keys {
		group := groups[key]
		if len(group) <= 1 {
			continue
		}
		conflicts := make([]Source, len(group))
		for i, index := range group {
			conflicts[i] = unique[index]
		}
		return nil, &MultipleFilesError{Sources: conflicts}
	}

	chosen := 0
	if len(existing) > 0 {
		chosen = existing[0]
	}
	f := newFile(unique[chosen].Path, unique[chosen].Format, codecs[chosen], opts.backend(), defaults, opts.Normalize)
	if len(existing) > 0 {
		if err := f.load(); err != nil {
			return nil, err
		}
	}
	return f, nil
}
