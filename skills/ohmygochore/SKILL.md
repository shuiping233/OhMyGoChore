---
name: ohmygochore
description: "OhMyGoChore 基础设施层：MyGo app 的 crash 兜底、goroutine 包装、崩溃报告、fatal runtime 输出和库内 i18n。Wrap panics and goroutines, write crash reports, install fatal output, and use library-owned translations in MyGo apps; keep UI and widgets out of this library."
---

# OhMyGoChore

`github.com/shuiping233/ohmygochore` 是 MyGo 应用的**进程/基础设施层**，提供崩溃兜底、fatal 输出、报告保留和库内 i18n。它不是 UI 库，也不提供控件。

## 先做选择

| 需要 | 使用 |
| --- | --- |
| panic 兜底、goroutine 包装、崩溃报告 | `github.com/shuiping233/ohmygochore/crash` |
| 崩溃弹窗文案、库内翻译 | `github.com/shuiping233/ohmygochore/i18n` |
| 组件日志、时间命名、轮转、清理 | `github.com/shuiping233/ohmygochore/logging` |
| 配置存储、格式注册、原子写、`OpenFirst` | `github.com/shuiping233/ohmygochore/config` |
| JSON/YAML/TOML 自定义 codec | `config/json`、`config/yaml`、`config/toml` |
| 测试用内存 backend | `config/configtest` |
| 高频触发合并、搜索/自动保存 | `github.com/shuiping233/ohmygochore/debounce` |
| 按钮、卡片、页面、布局、图标 | 原生 MyGo 控件、其他控件库或 `ohmygoui` |
| app 自己的弹窗、设置、业务逻辑 | app |

不要发明 `ohmygochore/ui`、`ohmygochore/widgets`、`ohmygochore/button` 之类的 API。它们不存在，也不应该存在。

## 安装

```sh
go get github.com/shuiping233/ohmygochore@latest
```

## 初始化

```go
func main() {
	defer crash.RecoverMain()

	crash.Init(crash.Config{
		Version:    constants.AppVersion,
		LogDir:     utils.UserLogsDirPath,
		RunOnMain:  mygo.RunOnMain,
		ShowDialog: showCrashDialog,
	})
	crash.InstallFatalOutput()
	crash.SetCleanup(logging.Close)
}
```

- `Init` 只保存配置。
- `InstallFatalOutput` 必须在 `Init` 之后；它安装 `debug.SetCrashOutput`、提升上次的 fatal 文件并清理旧报告。
- 测试只调 `Init`，不调 `InstallFatalOutput`。

配置默认值：`LogDir` → 临时目录，`RunOnMain` → 当前 goroutine，`ShowDialog` → stderr，`MaxReports` → 10。

## 弹窗和 i18n

弹窗留在 app：

```go
import (
	chorei18n "github.com/shuiping233/ohmygochore/i18n"
	appi18n "MyApp/src/i18n"
)

func showCrashDialog(reason, path string) {
	if !mygo.App.IsReady() {
		fmt.Fprintf(os.Stderr, "crash report: %s\n", path)
		return
	}
	_, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:    mygo.MessageError,
		Title:   chorei18n.CrashTitle(appi18n.AppTitle()),
		Message: chorei18n.CrashMessage(),
		Detail:  chorei18n.CrashDetail(constants.AppVersion, reason, path),
		Buttons: []string{chorei18n.CrashExit()},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "show crash dialog: %v\n", err)
	}
}
```

- 库的 `i18n` 跟随 `mygo/i18n.Locale()`，不要自己 `SetLanguage`。
- 覆盖文案：在 app catalog 里加 `ohmygochore.` 前缀，例如 `"ohmygochore.crashExit": "关闭"`。
- 不要在 app 里再维护一份 `crashTitle` / `crashMessage`。

## 日志

每个包声明局部 logger；全局函数只给 `main` / bootstrap：

```go
var log = logging.Component("config")

log.InfoFln("loaded config path=%q", path)
```

- `LogDir` 由上游传入。
- 文件名按 `FileNameLayout`（默认 `2006-01-02_15-04-05`）生成；`TimeLayout` 控制日志行时间格式。
- 写满后轮转/压缩，清理只处理能按 `FileNameLayout` 解析的文件，不碰目录里的其他文件。
- component 名稳定、小写、低基数；额外字段用 `log.With(...)`，不要拼进 message。
- 不要在业务包里直接调用全局 `logging.InfoFln`。

## 配置

```go
cfg, err := config.Open[Settings]("config.json", defaults, config.Options[Settings]{})
```

- 只 import `config` 时只有 JSON（`encoding/json/v2` 内建）。
- YAML/TOML 按需 blank import：
  ```go
  _ "github.com/shuiping233/ohmygochore/config/yaml"
  _ "github.com/shuiping233/ohmygochore/config/toml"
  ```
- 没 import codec 就传了对应 `Format`，`Open` 返回 `codec not registered`；不要假设它会工作。
- `Options`：`Format`（零值 JSON）、`Codec`（覆盖 Format）、`Codecs`（多格式）、`Backend`（nil = OS）、`Normalize`。
- 候选文件用 `OpenFirst`；同 stem 多格式会返回 `MultipleFilesError`，不要 first-wins。
- 解码失败不会 fall through 到下一个候选；都不存在时写第一个 source。
- 自定义序列化用 `config/json`、`config/yaml`、`config/toml` 的 `New`，传给 `Options.Codec`。
- 测试用 `configtest.New()` 内存 backend，不碰磁盘。
- `Update` 是同步的；防抖由调用方用 `debounce` 包住，退出时 `Flush`。

## 防抖

```go
d := debounce.New(debounce.Options{Delay: 300 * time.Millisecond}, fn)
d.Trigger(value)
d.Flush()
d.Cancel()
```

- 回调版：值进来，后台跑一个可取消的回调；新触发会取消上一轮正在跑的回调，回调必须检查 `ctx`。
- Channel 版：`debounce.NewChan` 只过滤最新值，慢活由读 `Out` 的一方决定；`Out` 只保留最新值。
- 只有最新值有意义时用 channel 版；每个值都必须处理时不能用。
- 不要每帧创建；创建一次、长期持有。
- UI 用 `TryNext()`；后台消费者用 `Next()`/`range Out`；别在渲染主线程调 `Next()`。
- `Cancel` 丢掉待执行值并取消正在跑的回调；`Flush` 立刻执行待执行值。
- 配置/工作区自动保存可以用 `debounce.New` 包 `store.Update`，退出前 `Flush`。

## goroutine 和生命周期
```go
crash.Go("download.run", func() { ... })
crash.GoWG(&wg, "avatar.worker.download", func() { ... })

crash.Guard("app.view", func() { a.View(c) })
crash.GuardQuiet("window.closed", func() { a.Close() })
```

- 生产代码不要直接写 `go`；有 WaitGroup 用 `GoWG`。
- 标签用静态 `包.动作`，不要拼用户名、URL、任务 ID。
- 退出阶段：`BeginQuit` → `GuardQuiet`；`OnQuitCanceled` → `CancelQuit`。
- panic 一律 fatal：记录、清理、弹窗、exit 1；不要 recover 后继续跑。

## 报告和 fatal

- 报告：`<logs>/crash/crash_YYYY-MM-DD_HH-MM-SS.log`，每次新建。
- 保留：`MaxReports` 默认 10，按 mtime 保留最新。
- fatal runtime error：写到 `fatal.tmp`，下次启动提升为报告，不弹窗。
- `ReportError(name, err)` 用于启动失败等无法继续但不是 panic 的错误。

## 常见坑

1. 只调 `Init` 不调 `InstallFatalOutput`：fatal runtime error 没有记录。
2. 在 `Init` 之前调 `InstallFatalOutput`：写到默认临时目录。
3. app 自己再写一套 crash handler：双重 `pending`，弹窗/退出不可预测。
4. 在 crash 清理里关闭后台任务仍在用的资源：只同步保存状态和关日志。
5. 把 UI 控件或业务组件加进本库：边界会坏，应该进 app 或 `ohmygoui`。
6. 在库外硬编码崩溃文案：用 `ohmygochore/i18n`，语言切换自动跟随。
7. 用动态字符串当 goroutine 标签：崩溃日志无法定位。
8. 在业务包里直接调用全局 `logging.InfoFln`：应声明 `var log = logging.Component("pkg")`。
9. `FileNameLayout` 里带 `/`、`:` 等路径/非法字符：`Apply` 会报错并退回不写文件。
10. 用 YAML/TOML 但没 blank import codec：`Open` 会返回 `codec not registered`。
11. 同时放 `config.json` 和 `config.yaml`：`OpenFirst` 会报 `MultipleFilesError`，不要靠顺序猜。
12. TOML 里用 nil 指针/nil map 表达缺失：TOML 没有 null，改用零值 + `omitempty`。
13. 每帧 `debounce.New`：计时器每帧归零，回调永远不执行。
14. 回调里不检查 `ctx`：取消信号收到了也不生效。
15. 用 `ChanDebouncer` 处理“每个值都必须处理”的场景：被挤掉的值不会补发。
16. 在 UI 主线程调 `Next()`：会一直等；用 `TryNext()`。

## 参考

- [API 参考](references/api.md)
- [接入步骤](references/integration.md)
- [设计规则](https://github.com/shuiping233/OhMyGoChore/blob/main/DESIGN.md)
- [crash README](https://github.com/shuiping233/OhMyGoChore/blob/main/crash/README.md)
- [i18n README](https://github.com/shuiping233/OhMyGoChore/blob/main/i18n/README.md)
- [logging README](https://github.com/shuiping233/OhMyGoChore/blob/main/logging/README.md)
- [config README](https://github.com/shuiping233/OhMyGoChore/blob/main/config/README.md)
- [debounce README](https://github.com/shuiping233/OhMyGoChore/blob/main/debounce/README.md)
