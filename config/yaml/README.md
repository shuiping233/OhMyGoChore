# config/yaml

基于 `go.yaml.in/yaml/v4` 的 YAML codec。

```go
import (
	"github.com/shuiping233/ohmygochore/config"
	_ "github.com/shuiping233/ohmygochore/config/yaml"
)

cfg, err := config.Open[Settings]("config.yaml", defaults,
	config.Options[Settings]{Format: config.FormatYAML},
)
```

blank import 会注册默认 codec；没 import 时 `Open` 返回明确的 `codec not registered` 错误。

需要自定义时：

```go
import (
	yamllib "go.yaml.in/yaml/v4"

	configyaml "github.com/shuiping233/ohmygochore/config/yaml"
)

codec := configyaml.New(
	configyaml.WithIndent(2),
	configyaml.WithLoadOptions(yamllib.WithKnownFields()),
)
cfg, err := config.Open[Settings]("config.yaml", defaults,
	config.Options[Settings]{Format: config.FormatYAML, Codec: codec},
)
```

## API

```go
func New(opts ...Option) *Codec

func WithIndent(indent int) Option
func WithLoadOptions(opts ...yaml.Option) Option
func WithDumpOptions(opts ...yaml.Option) Option
```

- 默认 4 空格缩进；`WithIndent(0)` 保留 v4 默认（2 空格）。
- `WithLoadOptions` 直接接收 `go.yaml.in/yaml/v4` 的 options，例如 `WithKnownFields()`。
- `Load` 默认只接受一个 YAML document；多文档配置请用 app 自己的 stream 处理。
- 保存会重写整个文件，注释会丢。
- schema 使用 `yaml` tag；如果同时支持 JSON/TOML，需要同时写对应 tag。
