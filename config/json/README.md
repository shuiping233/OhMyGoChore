# config/json

基于 `encoding/json/v2` 的可配置 JSON codec。默认 JSON 已经内建在 `config` 里；这个包用于覆盖 JSON 的序列化/反序列化选项。

```go
import (
	"encoding/json/v2"

	"github.com/shuiping233/ohmygochore/config"
	configjson "github.com/shuiping233/ohmygochore/config/json"
)

codec := configjson.New(
	configjson.WithIndent("  "),
	configjson.WithMarshalOptions(json.Deterministic(true)),
	configjson.WithUnmarshalOptions(json.RejectUnknownMembers(true)),
)
cfg, err := config.Open[Settings]("config.json", defaults,
	config.Options[Settings]{Codec: codec},
)
```

## API

```go
func New(opts ...Option) *Codec

func WithIndent(indent string) Option
func WithMarshalOptions(opts ...json.Options) Option
func WithUnmarshalOptions(opts ...json.Options) Option

func (c *Codec) Marshal(v any) ([]byte, error)
func (c *Codec) Unmarshal(data []byte, v any) error
```

- 默认 4 空格缩进。
- `WithMarshalOptions` / `WithUnmarshalOptions` 直接接收 `encoding/json/v2` 的 `json.Options`。
- 不使用 `encoding/json` v1。

## 注意

- `config` 默认 JSON 也使用 jsonv2，只是没有额外 options；这个包只在需要自定义时 import。
- jsonv2 默认忽略未知字段、拒绝重复 key、字段名大小写敏感；需要宽松/严格时用 options 显式调整。
- 保存时 `config` 会在末尾补一个换行。
