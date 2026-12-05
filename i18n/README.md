# i18n

库内消息。`zh-Hans.json` / `en.json` 是源文件，通过 `go:embed` 打包；catalog 用 `NewLibraryCatalog` 创建，**不注册**到 mygo 的全局 catalog。

## 语言

- 源语言：`zh-Hans`
- 支持：`zh-Hans`、`en`
- 当前语言来自 `mygo/i18n.Locale()`，跟随 `mygo.App.SetLocale`；本包没有 `SetLanguage`。

## 键

| 键 | 用途 |
| --- | --- |
| `crashTitle` | 崩溃弹窗标题，参数 `app` |
| `crashMessage` | 崩溃弹窗正文 |
| `crashDetail` | 崩溃弹窗详情，参数 `version`、`reason`、`path` |
| `crashExit` | 退出按钮 |
| `crashUnknownReason` | 未知崩溃原因 |

## 覆盖

app 在自己的 catalog 里加 `ohmygochore.` 前缀的键即可覆盖：

```json
{
  "ohmygochore.crashExit": "关闭"
}
```

库的 catalog 是 `NewLibraryCatalog(..., "ohmygochore")`，不调用 `Register`；app 的语言列表仍由 app 自己的 catalog 决定。

## 新增语言

在 `i18n/` 加 `<tag>.json`，键与源语言一致；不需要注册。`crash` 的未知原因也会跟着走。

## API

```go
func T(key string) string
func TF(key string, args map[string]any) string

func CrashTitle(app string) string
func CrashMessage() string
func CrashDetail(version, reason, path string) string
func CrashExit() string
func CrashUnknownReason() string
```
