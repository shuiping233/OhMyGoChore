# config

配置**存储机制**，不包含业务 schema。app 自己定义 `Settings`、默认值、版本和 normalize；本包只负责编解码、原子写、格式选择和候选文件。

```go
type Settings struct {
	Name string `json:"name" yaml:"name" toml:"name"`
}

cfg, err := config.Open[Settings]("config.json", Settings{Name: "default"}, config.Options[Settings]{})
```

## 格式

| 格式 | 默认 codec | 额外 import |
| --- | --- | --- |
| JSON | `encoding/json/v2`，内置 | 不需要 |
| YAML | `go.yaml.in/yaml/v4` | `_ "github.com/shuiping233/ohmygochore/config/yaml"` |
| TOML | `github.com/pelletier/go-toml/v2` | `_ "github.com/shuiping233/ohmygochore/config/toml"` |

只用 JSON 时只 import `config`。YAML/TOML 没 import 对应包时，`Open` 返回：

```text
config: codec not registered: yaml; import github.com/shuiping233/ohmygochore/config/yaml
```

codec 包在 `init` 里注册默认实现；import 了才会进二进制，不 import 不会。JSON 是内建的，不要注册。

## Options

```go
type Options[T any] struct {
	Format    Format
	Codec     Codec
	Codecs    map[Format]Codec
	Backend   Backend
	Normalize func(*T)
}
```

| 字段 | 说明 |
| --- | --- |
| `Format` | 文件格式；零值是 `FormatJSON` |
| `Codec` | 覆盖 `Format` 的 codec；nil 用注册表/内建 |
| `Codecs` | 按格式覆盖 codec；`OpenFirst` 多格式时用 |
| `Backend` | 文件 IO；nil 用 OS backend |
| `Normalize` | 加载后、每次 update 后修正值 |

## API

```go
func New[T any](path string, defaults T, opts Options[T]) (*File[T], error)
func Open[T any](path string, defaults T, opts Options[T]) (*File[T], error)
func OpenFirst[T any](sources []Source, defaults T, opts Options[T]) (*File[T], error)

func (f *File[T]) Path() string
func (f *File[T]) Format() Format
func (f *File[T]) Get() T
func (f *File[T]) Update(fn func(*T)) error
```

- `New` 只创建，不读文件；`path == ""` 时只存内存，`Update` 不写盘。
- `Open` 读文件；缺失时用默认值；解码失败返回 `*config.Error`（`Kind == ErrLoadDecode`），调用方可以用 `New` 继续。
- `Open` 不会创建文件；第一次 `Update` 才创建。
- `Update` 同步执行：改内存 → normalize → marshal → 原子写。写盘失败时内存值仍然是新的，错误往上返回。
- `Get` 返回浅拷贝；map/slice 字段需要调用方自己 clone。

## 原子写

OS backend 的做法：

1. `MkdirAll(dir, 0700)`
2. 同目录 `CreateTemp`
3. 写入、`Sync`、关闭
4. `Rename` 覆盖目标

临时文件前缀 `.config-*`，失败会清理。路径和文件名完全由调用方传入，本包不假设 `config.json`。

## OpenFirst

```go
sources := []config.Source{
	{Path: "config.json", Format: config.FormatJSON},
	{Path: "config.yaml", Format: config.FormatYAML},
}
cfg, err := config.OpenFirst[Settings](sources, defaults, config.Options[Settings]{})
```

规则：

- 按 `sources` 顺序找第一个存在的文件。
- 同时存在同目录、同 stem、不同已知后缀的候选（`config.json` + `config.yaml`）时返回 `*config.MultipleFilesError`，不会 first-wins：

```text
config: multiple files with the same name: config.json (json), config.yaml (yaml); keep one
```

- 不同 stem 的文件同时存在时，按顺序取第一个。
- 选中的文件解码失败时直接返回错误，**不会**尝试下一个文件。
- 都不存在时用 `sources[0]` 作为写入目标。
- `OpenFirst` 的 codec 按 `Source.Format` 选择；自定义多格式用 `Options.Codecs`；`Options.Codec` 只在 `Source.Format == Options.Format` 时生效。

## 自定义序列化

```go
import (
	"encoding/json/v2"
	"encoding/json/jsontext"

	"github.com/shuiping233/ohmygochore/config"
	configjson "github.com/shuiping233/ohmygochore/config/json"
)

opts := config.Options[Settings]{
	Codec: configjson.New(
		configjson.WithIndent("  "),
		configjson.WithMarshalOptions(json.Deterministic(true)),
		configjson.WithUnmarshalOptions(json.RejectUnknownMembers(true)),
	),
}
cfg, err := config.Open[Settings]("config.json", defaults, opts)
```

YAML/TOML 同理，用 `config/yaml.New(...)` / `config/toml.New(...)` 配 `Options.Format` + `Options.Codec`。自定义 codec 只要实现：

```go
type Codec interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
}
```

## 测试 backend

```go
mem := configtest.New()
mem.Seed("config.json", []byte(`{"name":"demo"}`))
cfg, err := config.Open[Settings]("config.json", defaults,
	config.Options[Settings]{Backend: mem},
)
```

`configtest.Memory` 实现 `Backend`，不碰磁盘；`Files()` 可以检查写出的内容。库自身保留少量 OS backend 测试验证原子写。

## 不负责的事

- 不内建防抖：`Update` 是同步的；高频写由调用方用 `debounce` 包住，退出时 `Flush`。
- 不负责日志；错误返回给调用方。
- 不合并多份配置；`OpenFirst` 只是候选选择。
- 不自动迁移格式；JSON 换 YAML/TOML 需要 app 自己做一次性迁移。

## 格式注意

- `Options.Format` 是权威；扩展名只是约定，库不校验两者是否一致。
- YAML/TOML 保存会重写整个文件，注释会丢。
- TOML 没有 `null`；schema 不要用指针/nil map 表达“缺失”，用零值 + `omitempty`。
- YAML/TOML 的 struct tag 分别是 `yaml` / `toml`；JSON 用 `json`。只用一种格式就只写对应 tag。
