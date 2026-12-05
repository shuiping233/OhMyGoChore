# 接入步骤

## 1. 安装

```sh
go get github.com/shuiping233/ohmygochore@latest
```

## 2. 初始化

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

顺序必须是：`Init` → `InstallFatalOutput` → `SetCleanup`。`RecoverMain` 的 defer 放最前面。

## 3. 弹窗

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

## 4. 替换 goroutine 和生命周期回调

```go
crash.Go("download.run", func() { ... })
crash.GoWG(&wg, "avatar.worker.download", func() { ... })

crash.Guard("app.view", func() { a.View(c) })
crash.GuardQuiet("window.closed", func() { a.Close() })
```

- 生产代码不要直接写 `go`。
- 标签用静态 `包.动作`。
- 退出阶段：`BeginQuit` → `GuardQuiet`；`OnQuitCanceled` → `CancelQuit`。

## 5. 日志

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

- 每个包 `var log = logging.Component("pkg")`；全局函数只给 `main` / bootstrap。
- `FileNameLayout` 默认 `2006-01-02_15-04-05`；`TimeLayout` 控制行时间格式。
- 清理只处理能按 layout 解析的文件，不碰目录里的其他文件。

## 6. 配置

```go
cfg, err := config.Open[Settings](path, defaults, config.Options[Settings]{})
```

- JSON 默认内建（`encoding/json/v2`）；YAML/TOML 需要 blank import 对应 codec。
- 候选文件用 `OpenFirst`；同 stem 多格式返回 `MultipleFilesError`，解码失败不 fall through。
- 自定义序列化用 `config/json`、`config/yaml`、`config/toml` 的 `New`，传给 `Options.Codec`。
- 测试用 `configtest.New()` 内存 backend。
- `Update` 同步；高频写用 `debounce` 包住，退出 `Flush`。

## 7. 防抖

```go
d := debounce.New(debounce.Options{Delay: 300 * time.Millisecond}, fn)
d.Trigger(value)
d.Flush()
```

- 回调版：值进来，后台跑可取消回调；新触发取消上一轮，回调检查 `ctx`。
- `debounce.NewChan`：只过滤最新值，慢活由 `Out` 的消费者决定。
- 不要每帧创建；UI 用 `TryNext()`，后台用 `Next()`/`range Out`。
- 配置/工作区自动保存用 `debounce.New` 包 `store.Update`，退出 `Flush`。

## 8. 删除旧实现

删掉 app 自己的：

- panic recover / crash report
- `fatal.tmp` 安装和提升
- 崩溃日志保留
- 重复的崩溃 i18n key（改用 `ohmygochore.` 前缀覆盖）

## 9. 验证
1. 后台 goroutine `panic("test")`：写报告、清理、弹窗、exit 1。
2. 正常退出：不弹崩溃窗。
3. 退出流程中 panic：写报告，不弹窗。
4. 第二次 panic：不重复写报告、不重复弹窗。
5. 多次启动：`<logs>/crash/` 只保留 `MaxReports` 个报告。
6. fatal runtime error：下次启动看到提升后的报告，不弹窗。
7. 切换语言后崩溃：弹窗文案跟随当前语言。

## 检查清单

- [ ] `Init` 在 `InstallFatalOutput` 之前
- [ ] `RecoverMain` 是 `main` 的第一个 defer
- [ ] `SetCleanup` 只同步保存状态和关日志
- [ ] 没有裸 `go`
- [ ] 没有第二套 crash handler
- [ ] 崩溃文案来自 `ohmygochore/i18n`
- [ ] 覆盖文案用 `ohmygochore.` 前缀
- [ ] 报告目录不可用时能退回临时目录
