# 接进 MyGo app

OhMyGoChore 负责进程级崩溃兜底，不负责窗口和控件。接入分六步。

## 1. 安装

```sh
go get github.com/shuiping233/ohmygochore@latest
```

## 2. 初始化

`main` 的第一行注册 `RecoverMain`，日志目录和配置就绪后调用 `Init`，再调用 `InstallFatalOutput`：

```go
func main() {
	defer crash.RecoverMain()

	// ... 解析配置、日志目录 ...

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

- `Init` 只保存配置；`InstallFatalOutput` 安装 `debug.SetCrashOutput`、提升上次的 `fatal.tmp` 并清理旧报告。
- `SetCleanup` 在 app 有更完整的清理函数后再替换一次。
- 不要在测试里调用 `InstallFatalOutput`。

`Config` 的默认值：

| 字段 | nil / 0 时 |
| --- | --- |
| `LogDir` | 系统临时目录 |
| `RunOnMain` | 当前 goroutine 执行清理 |
| `ShowDialog` | 写 stderr |
| `MaxReports` | 10 |

## 3. 弹窗和文案

弹窗留在 app，因为窗口和 i18n 是 app 的边界；文案从库里的 `i18n` 取：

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

库的 `i18n` 跟随 `mygo/i18n.Locale()`，不需要在语言切换时额外同步。

## 4. 覆盖文案

库的默认文案是 `zh-Hans` 和 `en`。如果 app 想改，在自有 catalog 里加 `ohmygochore.` 前缀：

```json
{
  "ohmygochore.crashExit": "关闭"
}
```

不要修改库里的 JSON；升级库会覆盖。也不需要在 app 里再维护一份 `crashTitle` / `crashMessage`。

## 5. 替换 goroutine 和生命周期回调

```go
// 后台任务
crash.Go("download.run", func() { ... })
crash.GoWG(&wg, "avatar.worker.download", func() { ... })

// UI / 窗口 / 应用生命周期
crash.Guard("app.view", func() { a.View(c) })
crash.GuardQuiet("window.closed", func() { a.Close() })
```

- 生产代码不要直接写 `go`；有 `sync.WaitGroup` 用 `GoWG`。
- 标签用静态 `包.动作`，不要拼用户名、URL、任务 ID。
- `OnBeforeQuit` / `OnWillQuit` 先 `BeginQuit`，再 `GuardQuiet`；`OnQuitCanceled` 接 `CancelQuit`。

## 6. 删除旧实现

接入后删掉 app 里自己的：

- panic recover / crash report 写入
- `fatal.tmp` 安装和提升
- 崩溃日志保留逻辑
- 崩溃相关的 i18n key（如果已经迁到 `ohmygochore.` 前缀的覆盖）

同一个进程只保留一套崩溃处理，避免双重弹窗或重复写报告。

## 7. 日志

```go
logging.Apply(logging.Options{
	Level:           "info",
	SaveLogFile:     true,
	LogDir:          logsDir,
	RotateSizeMB:    5,
	MaxTotalSizeMB:  50,
	MaxRotatedFiles: 10,
	Compress:        true,
})
defer logging.Close()
logging.Cleanup()
```

- 每个包声明局部 logger：`var log = logging.Component("pkg")`；全局函数只给 `main` / bootstrap。
- `LogDir` 由上游传入；文件名按 `FileNameLayout`（默认 `2006-01-02_15-04-05`）生成。
- `TimeLayout` 控制日志行时间格式；默认带本地时区 offset。
- 清理只处理能按 `FileNameLayout` 解析的文件，不碰目录里的其他文件。
- 额外字段用 `log.With(...)`，不要拼进 message 或 component 名。

## 8. 配置

```go
cfg, err := config.Open[Settings](path, defaults, config.Options[Settings]{})
```

- JSON 默认内建，使用 `encoding/json/v2`。
- YAML/TOML 需要 blank import 对应 codec：
  ```go
  _ "github.com/shuiping233/ohmygochore/config/yaml"
  _ "github.com/shuiping233/ohmygochore/config/toml"
  ```
- 候选文件用 `config.OpenFirst`；同 stem 多格式会返回 `MultipleFilesError`，不会 first-wins。
- 自定义序列化用 `config.Options.Codec` + `config/json`、`config/yaml`、`config/toml` 的 `New`。
- 测试用 `configtest.New()` 内存 backend，不落盘。
- `config.Update` 是同步的；高频写用 `debounce` 包住 `Update`，退出时 `Flush`。

## 9. 防抖

```go
d := debounce.New(debounce.Options{Delay: 300 * time.Millisecond},
	func(ctx context.Context, value string) error {
		return run(ctx, value)
	},
)
d.Trigger(value)
```

- 回调版负责执行和取消；新触发会取消正在跑的回调，回调必须检查 `ctx`。
- 只有最新值有意义、慢活由消费者决定时用 `NewChan`。
- 不要每帧创建防抖器；创建一次、长期持有。
- UI 里用 `TryNext()`，后台消费者用 `Next()`/`range Out`。
- 配置/工作区自动保存可以用 `debounce.New` 包 `store.Update`，退出前 `Flush`。

## 验证清单

1. 后台 goroutine 里 `panic("test")`：写报告、清理、弹窗、exit 1。
2. 正常退出：不弹崩溃窗。
3. 退出流程中 panic：写报告，不弹窗。
4. 第二次 panic：不重复写报告、不重复弹窗。
5. 连续启动多次：`<logs>/crash/` 只保留 `MaxReports` 个报告。
6. 模拟 fatal runtime error：下一次启动能看到提升后的报告，且不弹窗。
7. 切换语言后崩溃：弹窗文案跟随当前语言。
8. 日志目录只出现 `<time>.log` / `<time>.log.gz`，旧文件按数量和大小清理。
9. 每个包的日志行带正确的 `[LEVEL][component]`，没有直接调用全局 logger。

## 常见错误

- 只调 `Init` 不调 `InstallFatalOutput`：普通 panic 有报告，fatal runtime error 没有。
- 在 `Init` 之前调用 `InstallFatalOutput`：`LogDir` 还是默认临时目录。
- app 自己再写一套 crash handler：两套 `pending` 状态，弹窗/退出行为不可预测。
- 在 `crash` 路径里关闭仍被后台任务使用的资源：清理只做同步保存和日志关闭。
- 用动态字符串当 goroutine 标签：崩溃日志无法聚合定位。
- 在业务包里直接调用全局 `logging.InfoFln`：应声明局部 `logging.Component("pkg")`。
- `FileNameLayout` 里带 `/`、`:` 等路径/非法字符：`Apply` 会报错并退回不写文件。
