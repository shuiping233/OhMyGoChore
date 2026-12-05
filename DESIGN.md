# OhMyGoChore Design

OhMyGoChore 是 MyGo 应用的进程/基础设施层，不是 UI 库，也不是控件库。它只处理跨 app 一致的运行时行为：崩溃兜底、fatal 输出、报告生命周期和库内消息。

## 边界

- 只放跨 app 复用的基础设施：`crash`、`i18n`、`logging`，后续 `config`、`paths`、`update` 等。
- 不 import UI 库、控件库或 app 代码。
- 不保存业务状态，不访问网络。
- 崩溃策略是进程级的：panic = 记录 + 清理 + 弹窗 + exit 1；不做“恢复后继续跑”。
- 控件、页面、业务组件留在 app 或 UI 库。

## 包与依赖

| 包 | 内容 | 依赖 |
| --- | --- | --- |
| `crash` | guard、Go/GoWG、报告、fatal 输出、报告保留 | `i18n`、标准库 |
| `i18n` | 库内消息、命名空间、语言跟随 | `mygo/i18n` |
| `logging` | 组件日志、时间命名、轮转、压缩、清理 | `crash`、标准库 |

`crash` 不依赖 `mygo` 的 UI/App；`RunOnMain` 和 `ShowDialog` 由调用方注入。这样 crash 的核心不绑定具体窗口实现。

## 崩溃生命周期

```text
panic / ReportError
        │
        ▼
  只处理第一个（pending）
        │
        ▼
  写报告到 <logs>/crash/
        │
        ▼
  cleanup（3s 超时）
        │
        ▼
  ShowDialog（正常退出开始后抑制，5min watchdog）
        │
        ▼
  exit 1
```

- `Init` 只保存配置；生产在启动时调用一次，测试可以重复调用。
- `InstallFatalOutput` 必须在 `Init` 之后调用；它先提升上次的 `fatal.tmp`，再清理旧报告，最后安装 `debug.SetCrashOutput`。
- `RecoverMain` 是 `main` 的最后一道 defer。
- `Guard` / `GuardQuiet` / `Go` / `GoWG` 是 recover 边界；`GuardQuiet` 用于退出阶段。
- 只处理第一个 panic。后续 panic 不重复写报告、不重复弹窗。
- 后台 goroutine 的清理通过 `RunOnMain` 投递；主线程不可用时只写日志并退出。
- 正常退出开始后 `BeginQuit` 抑制弹窗；退出被取消时 `CancelQuit` 恢复。
- 报告每次新建文件，不追加：`<logs>/crash/crash_YYYY-MM-DD_HH-MM-SS.log`。
- fatal runtime error 无法 recover：`InstallFatalOutput` 写到 `fatal.tmp`，下一次启动提升为崩溃报告，不弹窗。
- 保留策略：`MaxReports` 默认 10，按修改时间保留最新的报告。

## 日志

- 每个包声明局部 logger：`var log = logging.Component("pkg")`；全局函数只给 `main` / bootstrap。
- 日志目录由上游传入；文件名按 `FileNameLayout`（默认 `2006-01-02_15-04-05`）生成，写满后轮转/压缩，清理只处理匹配 layout 的文件。
- `TimeLayout` 控制日志行时间格式，默认带本地时区 offset。
- 额外字段用 `With`，不要把用户名、URL、任务 ID 拼进 component 名。
- 日志只写本地磁盘和 stderr，不访问网络；崩溃报告由 `crash` 管理。

## i18n
- 源语言 `zh-Hans`，当前另附 `en`；文件在 `i18n/*.json`。
- catalog 用 `NewLibraryCatalog(files, "zh-Hans", "ohmygochore")` 创建，**不注册**。
- 当前语言来自 `mygo/i18n.Locale()`，跟随 `mygo.App.SetLocale`；库内没有 `SetLanguage`。
- app 覆盖：在自有 catalog 里加 `ohmygochore.<key>`，例如 `"ohmygochore.crashExit": "关闭"`。
- 新增语言：在 `i18n/` 加 `<tag>.json`，键与源语言一致。
- 用户可见文案一律走 catalog，不在代码里硬编码；`crash` 的未知原因也走 `i18n.CrashUnknownReason()`。

## API 约定

- `Config` 用 struct；nil 字段有明确默认值，见 `crash/README.md`。
- 导出 API 必须有 Go doc 注释；内部实现不写解释性注释，除非是代码无法表达的坑点或外置条件。
- 包级可变状态只用于进程级单例（crash handler）和配置；不做业务缓存。
- 不在库内启动业务 goroutine；`crash.Go` 是给调用方的包装，crash 自身的 cleanup/watchdog goroutine 例外。
- 除了 `logging` 自身，库包不打印业务日志；`config` 返回 error，崩溃路径可能早于日志系统，写 stderr。
- 不访问网络、不读写业务数据；崩溃报告是唯一写盘行为。

## AI 检查清单

1. 是否把 UI、控件或业务代码放进了库？
2. crash 是否只处理第一个 panic，并且最终 exit 1？
3. `InstallFatalOutput` 是否在 `Init` 之后调用？
4. 新文案是否进了 `i18n/*.json`，而不是硬编码？
5. app 覆盖是否用了 `ohmygochore.` 前缀？
6. 是否误在库内调用 `Register` 或 `SetLanguage`？
7. 新增 goroutine 是否用 `crash.Go` / `GoWG`？
8. 是否在 crash 路径里访问了可能不稳定的 UI 或网络状态？
