# OhMyGoChore API 参考

模块：`github.com/shuiping233/ohmygochore`

## crash

### 配置

```go
type Config struct {
	Version    string
	LogDir     func() (string, error)
	RunOnMain  func(func())
	ShowDialog func(reason, reportPath string)
	MaxReports int
}
```

| 字段 | 用途 | nil / 0 |
| --- | --- | --- |
| `Version` | 写进崩溃报告 | 空字符串 |
| `LogDir` | 日志根目录 | 系统临时目录 |
| `RunOnMain` | 把清理投递到主线程 | 当前 goroutine |
| `ShowDialog` | 显示原因和报告路径 | 写 stderr |
| `MaxReports` | 启动时保留的报告数 | 10 |

### 初始化

```go
func Init(cfg Config)
func InstallFatalOutput()
func SetCleanup(fn func())
```

- `Init` 保存配置，可以重复调用；生产在启动时调用一次。
- `InstallFatalOutput` 必须在 `Init` 之后调用：提升上次的 `fatal.tmp`、清理旧报告、安装 `debug.SetCrashOutput`。
- `SetCleanup` 注入崩溃时的同步清理；可以替换。

### 边界

```go
func RecoverMain()
func Guard(name string, fn func())
func GuardQuiet(name string, fn func())
func Go(name string, fn func())
func GoWG(wg *sync.WaitGroup, name string, fn func())
func ReportError(name string, err error)
```

- `RecoverMain`：`main` 的最后一道 defer。
- `Guard`：UI、窗口、应用生命周期回调。
- `GuardQuiet`：退出阶段，不弹窗。
- `Go` / `GoWG`：生产 goroutine 的统一入口。
- `ReportError`：无法继续启动但不是 panic 的错误。
- `name` 是静态 `包.动作` 标签，例如 `download.run`。

### 退出状态

```go
func BeginQuit()
func CancelQuit()
```

正常退出开始后抑制弹窗；退出被取消时恢复。

### 行为

- 只处理第一个 panic：后续 panic 不重复写报告、不重复弹窗。
- 清理在主线程执行，超时 3 秒；主线程不可用时只写日志并退出。
- 弹窗有 5 分钟 watchdog；正常退出开始后不弹窗。
- 最终 `os.Exit(1)`。
- 报告：`<logs>/crash/crash_YYYY-MM-DD_HH-MM-SS.log`，每次新建，不追加。
- fatal runtime error：写到 `<logs>/crash/fatal.tmp`，下一次启动提升为报告，不弹窗。
- 保留：按 mtime 保留最新 `MaxReports` 个 `crash_*.log`。

## i18n

```go
func T(key string) string
func TF(key string, args map[string]any) string

func CrashTitle(app string) string
func CrashMessage() string
func CrashDetail(version, reason, path string) string
func CrashExit() string
func CrashUnknownReason() string
```

### 键

| 键 | 参数 | 用途 |
| --- | --- | --- |
| `crashTitle` | `app` | 崩溃弹窗标题 |
| `crashMessage` | — | 崩溃弹窗正文 |
| `crashDetail` | `version`、`reason`、`path` | 崩溃弹窗详情 |
| `crashExit` | — | 退出按钮 |
| `crashUnknownReason` | — | 未知崩溃原因 |

### 语言

- 源语言：`zh-Hans`
- 支持：`zh-Hans`、`en`
- 当前语言来自 `mygo/i18n.Locale()`，跟随 `mygo.App.SetLocale`；库内没有 `SetLanguage`。
- catalog 用 `NewLibraryCatalog(..., "ohmygochore")` 创建，**不注册**。
- app 覆盖：在自有 catalog 里加 `ohmygochore.<key>`：

```json
{
  "ohmygochore.crashExit": "关闭"
}
```

- 新增语言：在 `i18n/` 加 `<tag>.json`，键与源语言一致；不需要注册。

## logging

```go
type Options struct {
	Level           string
	SaveLogFile     bool
	LogDir          string
	RotateSizeMB    int
	MaxTotalSizeMB  int
	MaxRotatedFiles int
	Compress        bool
	FileNameLayout  string
	TimeLayout      string
}

func Apply(opts Options)
func SetLevel(level string)
func SetLogDir(dir string)
func Close()
func Cleanup()

func Component(name string) *Logger
type Logger
func (l *Logger) With(args ...any) *Logger
// Debug / Debugln / Debugf / DebugFln
// Info  / Infoln  / Infof  / InfoFln
// Warn  / Warnln  / Warnf  / WarnFln
// Error / Errorln / Errorf / ErrorFln
```

- `LogDir` 由上游传入。
- `FileNameLayout` 默认 `2006-01-02_15-04-05`；`TimeLayout` 默认 `2006-01-02 15:04:05 -07:00`。
- 每个文件 `<time>.log`；写满后轮转，`Compress` 时压成 `.log.gz`。
- 清理只处理能按 `FileNameLayout` 解析的文件，不碰目录里的其他文件。
- 每个包声明局部 logger：`var log = logging.Component("pkg")`；全局函数只给 `main` / bootstrap。
- 额外字段用 `log.With(...)`，不要拼进 message。

## config

### Format

```go
type Format uint8

const (
	FormatJSON Format = iota
	FormatYAML
	FormatTOML
)

func (f Format) String() string
func (f Format) Ext() string // .json / .yaml / .toml
```

### Options

```go
type Options[T any] struct {
	Format    Format
	Codec     Codec
	Codecs    map[Format]Codec
	Backend   Backend
	Normalize func(*T)
}
```

- `Format` 零值是 JSON。
- `Codec` 覆盖 `Format` 的 codec。
- `Codecs` 按格式覆盖，`OpenFirst` 多格式时用。
- `Backend` nil 用 OS backend；`configtest.Memory` 用于测试。
- `Normalize` 在加载后和每次 update 后调用。

### API

```go
func New[T any](path string, defaults T, opts Options[T]) (*File[T], error)
func Open[T any](path string, defaults T, opts Options[T]) (*File[T], error)
func OpenFirst[T any](sources []Source, defaults T, opts Options[T]) (*File[T], error)

func (f *File[T]) Path() string
func (f *File[T]) Format() Format
func (f *File[T]) Get() T
func (f *File[T]) Update(fn func(*T)) error

type Source struct {
	Path   string
	Format Format
}

type MultipleFilesError struct {
	Sources []Source
}

type Backend interface {
	ReadFile(name string) ([]byte, error)
	Stat(name string) (fs.FileInfo, error)
	WriteFileAtomic(name string, data []byte, perm fs.FileMode) error
}

func Register(format Format, codec Codec)

var (
	ErrUnknownFormat
	ErrCodecNotRegistered
	ErrDuplicateSource
)
```

- `New` 不读文件；`path == ""` 只存内存。
- `Open` 缺失文件用默认值；解码失败返回 `*Error`。
- `Update` 同步：内存 → marshal → 原子写；写失败内存仍更新。
- `Get` 返回浅拷贝。
- `OpenFirst` 同目录同 stem 多格式返回 `MultipleFilesError`；解码失败不 fall through；都不存在时写 `sources[0]`。

### Codec 子包

```go
// JSON（自定义；默认 JSON 内建）
configjson.New(configjson.WithIndent("  "),
	configjson.WithMarshalOptions(...),
	configjson.WithUnmarshalOptions(...),
)

// YAML（blank import 已注册默认）
_ "github.com/shuiping233/ohmygochore/config/yaml"
configyaml.New(configyaml.WithIndent(2),
	configyaml.WithLoadOptions(...),
	configyaml.WithDumpOptions(...),
)

// TOML（blank import 已注册默认）
_ "github.com/shuiping233/ohmygochore/config/toml"
configtoml.New(configtoml.WithMarshal(...), configtoml.WithUnmarshal(...))
```

### configtest

```go
mem := configtest.New()
mem.Seed("config.json", []byte(`{"name":"demo"}`))
cfg, err := config.Open[Settings]("config.json", defaults,
	config.Options[Settings]{Backend: mem},
)
files := mem.Files()
```

- `Memory` 实现 `config.Backend`，不碰磁盘。
- `Stat` 支持 `OpenFirst` 的存在性/同名冲突检测。
- 原子写本身由 OS backend 测试覆盖。

## debounce

### Options

```go
type Options struct {
	Delay    time.Duration
	MaxDelay time.Duration
	OnError  func(error)
	Wake     func()
}
```

- `Delay`：最后一次触发后的静默时长。
- `MaxDelay`：连续触发的最长等待；0 不限制，小于 `Delay` 按 `Delay` 算。
- `OnError`：回调返回的 error（`context.Canceled` 除外）；不能阻塞。
- `Wake`：`ChanDebouncer` 出新值后调一次；UI 用它 invalidate，非 UI 可忽略。

### 回调版

```go
func New[T any](opts Options, fn func(context.Context, T) error) *Debouncer[T]
func NewWithContext[T any](ctx context.Context, opts Options, fn func(context.Context, T) error) *Debouncer[T]

func (d *Debouncer[T]) Trigger(v T)
func (d *Debouncer[T]) Flush()
func (d *Debouncer[T]) Cancel()
```

- 静默 `Delay` 后执行一次，值是最后一次 `Trigger`。
- 新触发会取消上一轮正在跑的回调；回调必须检查 `ctx`。
- 取消挡不住旧结果晚到/回调重叠；调用方自己比对。
- 没有常驻 goroutine、没有 `Close`；不要每帧创建。

### Channel 版

```go
func NewChan[T any](ctx context.Context, opts Options) *ChanDebouncer[T]

type ChanDebouncer[T any] struct {
	In  chan<- T
	Out <-chan T
}

func (d *ChanDebouncer[T]) Trigger(v T)
func (d *ChanDebouncer[T]) Next() (T, error)
func (d *ChanDebouncer[T]) TryNext() (T, bool)
func (d *ChanDebouncer[T]) Stopped() bool
func (d *ChanDebouncer[T]) Close()

var ErrStopped = errors.New("debounce: stopped")
```

- `Out` 只保留最新值；没人读时新值挤掉旧值。
- 只有最新值有意义时用；每个值都必须处理时不能用。
- 生命周期：`Close()`、父 ctx、`close(In)`；停后 `Out` 关闭。
- `close(In)` 送待发值；`Close()` 丢待发值。
- 停下后不要再往 `In` 发；`Trigger` 停下后丢值。
- UI 每帧 `TryNext()`；后台消费者 `Next()`/`range Out`；别在主线程 `Next()`。
