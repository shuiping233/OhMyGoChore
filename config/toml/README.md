# config/toml

基于 `github.com/pelletier/go-toml/v2` 的 TOML codec。

```go
import (
	"github.com/shuiping233/ohmygochore/config"
	_ "github.com/shuiping233/ohmygochore/config/toml"
)

cfg, err := config.Open[Settings]("config.toml", defaults,
	config.Options[Settings]{Format: config.FormatTOML},
)
```

blank import 会注册默认 codec；没 import 时 `Open` 返回明确的 `codec not registered` 错误。

需要自定义 marshal/unmarshal 时：

```go
codec := configtoml.New(
	configtoml.WithMarshal(func(v any) ([]byte, error) { ... }),
	configtoml.WithUnmarshal(func(data []byte, v any) error { ... }),
)
cfg, err := config.Open[Settings]("config.toml", defaults,
	config.Options[Settings]{Format: config.FormatTOML, Codec: codec},
)
```

## API

```go
func New(opts ...Option) *Codec

func WithMarshal(fn func(any) ([]byte, error)) Option
func WithUnmarshal(fn func([]byte, any) error) Option
```

## 注意

- TOML 没有 `null`；不要用指针/nil map 表达“缺失”，用零值 + `omitempty`。
- 保存会重写整个文件，注释会丢。
- schema 使用 `toml` tag；如果同时支持 JSON/YAML，需要同时写对应 tag。
- 默认 `init` 注册的是 `toml.Marshal` / `toml.Unmarshal`。
