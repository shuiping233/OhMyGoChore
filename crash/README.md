# crash

应用级崩溃兜底。它只处理从 `recover` 边界逃出来的 panic，不是进程退出钩子。

## 初始化

```go
defer crash.RecoverMain()

crash.Init(crash.Config{
	Version:    constants.AppVersion,
	LogDir:     utils.UserLogsDirPath,
	RunOnMain:  mygo.RunOnMain,
	ShowDialog: showCrashDialog,
})
crash.InstallFatalOutput()
```

`Init` 只保存配置；`InstallFatalOutput` 单独安装 `debug.SetCrashOutput`、提升上次的 fatal 文件并按 `MaxReports` 清理旧报告。测试只调用 `Init` 时不会改动进程级 fatal 输出。

`Config` 的默认值：

| 字段 | nil / 0 时 |
| --- | --- |
| `LogDir` | 系统临时目录 |
| `RunOnMain` | 当前 goroutine 执行清理 |
| `ShowDialog` | 写 stderr |
| `MaxReports` | 10 |

## 职责

- `RecoverMain()`：`main` 的最后一道 defer。
- `Guard(name, fn)`：包住 UI、窗口和应用生命周期回调；panic 后写报告、同步保存状态、弹窗、退出。
- `GuardQuiet(name, fn)`：同上，但退出阶段不弹窗。
- `Go(name, fn)`：生产 goroutine 的统一入口。
- `GoWG(wg, name, fn)`：需要 `sync.WaitGroup` 的 goroutine 入口。
- `BeginQuit()` / `CancelQuit()`：正常退出开始后抑制崩溃弹窗；退出被取消时恢复。
- `SetCleanup(fn)`：注入崩溃时的清理函数；主程序只同步保存状态并关闭日志，不关闭仍被后台任务使用的资源。
- `ReportError(name, err)`：无法继续启动但不是 panic 的错误，例如 `App.Run` 返回 error。

`name` 是崩溃日志里的操作标签，不是任务 key：例如 `engine.query`、`download.run`、`avatar.worker.download`。它用于定位哪个边界崩了，不参与去重、状态映射或恢复策略。标签必须是稳定、低基数、无用户数据的 `包.动作`。

## 崩溃报告

每次崩溃新建一个日志文件，不追加到同一个文件：

```text
<logs>/crash/crash_YYYY-MM-DD_HH-MM-SS.log
```

日志目录来自 `Config.LogDir`；目录不可用时退回系统临时目录。报告写完整 panic、stack、时间、组件名和 `version`，弹窗只显示截断后的原因、版本和报告路径。

崩溃日志的保留策略也在这里：`InstallFatalOutput` 启动时按修改时间保留最新的 `MaxReports` 个 `crash_*.log`，其余删除。

`InstallFatalOutput()` 把未处理 panic / fatal runtime 输出写到 `<logs>/crash/fatal.tmp`；正常退出不会产生内容，下一次启动会把非空文件提升为 `crash_<mtime>.log`。这类 fatal runtime error 无法 recover，也不弹窗。

崩溃原因里的“未知错误”来自 [i18n](../i18n/README.md) 的 `crashUnknownReason`，跟随当前语言。

## 边界

- 不是 `os.Exit`、`App.Exit`、`log.Fatal` 或 `runtime.Goexit` 的钩子。
- 任务管理器强杀、强制关机不会执行这里；正常关机走 mygo 的退出事件。
- 正常退出开始后只记录，不弹窗。
- 后台 goroutine 的 panic 是 fatal：记录、保存状态、弹窗、退出 1，不恢复后继续跑。
- worker panic 的清理会投递到主线程并有超时；主线程不可用时只写日志并退出。
- 未包住的 native 回调仍不在覆盖范围内。
- fatal runtime error 不能 recover；由 `InstallFatalOutput()` 记录到 `fatal.tmp`，下一次启动提升为崩溃日志，不弹窗。

## 使用约定

- 根 View 和所有注册到 mygo 的业务回调使用 `Guard`；退出阶段的回调使用 `GuardQuiet`。
- 生产代码不要直接写 `go`；用 `Go`，有 WaitGroup 用 `GoWG`。crash 库自身和 `_test.go` 例外。
- 绑定方法不需要额外包，mygo 已经在 IPC 边界恢复 panic 并返回 error。
- 新增 goroutine 的标签用静态 `包.动作`，不要拼用户名、URL、任务 ID 等动态值。
