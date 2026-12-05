# logging

按组件打标签的日志：stderr + 可选的、按时间命名的轮转文件。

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

## 每个包用局部 logger

```go
var log = logging.Component("config")

log.InfoFln("loaded config path=%q", path)
```

- 不要到处直接调 `logging.InfoFln`；全局函数只给 `main` / bootstrap 用。
- component 名用稳定、小写、低基数的名字（`config`、`engine`、`download`），不要拼用户名、URL、任务 ID。
- 额外字段用 `log.With("repo", fullName)`，不要拼进 message。
- 日志级别全局生效，组件不自己设置级别。
- 库包自己不打印日志；`config` 这类包返回 error，由调用方决定是否记日志。

## 配置

| 字段 | 说明 |
| --- | --- |
| `Level` | `debug` / `info` / `warn` / `error`，默认 `info` |
| `SaveLogFile` | 是否写文件；false 时只写 stderr |
| `LogDir` | 日志目录，由上游传入 |
| `FileNameLayout` | 文件名时间 layout，默认 `2006-01-02_15-04-05` |
| `TimeLayout` | 日志行时间 layout，默认 `2006-01-02 15:04:05 -07:00` |
| `RotateSizeMB` | 单文件轮转阈值；0 = 5MB |
| `MaxTotalSizeMB` | 旧日志总大小上限；0 = 50MB |
| `MaxRotatedFiles` | 保留的旧日志数量；0 = 10 |
| `Compress` | 轮转后是否 gzip |

`FileNameLayout` 和 `TimeLayout` 都是 Go 的 `time.Format` layout，不是 `yyyy-MM-dd` 模板。默认文件名布局对应 `yyyy-mm-dd_hh-MM-ss`，使用 24 小时制。

## 文件命名和清理

- 每个文件以 `<time>.log` 命名；同一时间戳冲突时追加 `_1`、`_2`。
- 写满 `RotateSizeMB` 后关闭当前文件；`Compress` 时压成 `<time>.log.gz`，再开一个新的时间文件。
- 清理只处理能被 `FileNameLayout` 解析的文件名，不会碰目录里的其他文件。
- 活动文件不参与 `MaxTotalSizeMB` / `MaxRotatedFiles` 的计算。
- `FileNameLayout` 必须生成合法文件名；包含路径分隔符、Windows 非法字符或以空格/点结尾时，`Apply` 写 stderr 并退回不写文件。

## 日志行格式

```text
[2026-12-05 23:34:14 +08:00][INFO][component] message key=value
```

- 默认时间格式带本地时区 offset；`TimeLayout` 可覆盖。
- message 不主动换行；`*Fln` 会保留一个换行。
- 字符串含空格、制表、换行或引号时用 `%q` 输出。

## 边界

- 只写本地磁盘和 stderr，不访问网络。
- 不负责崩溃报告；崩溃报告由 `ohmygochore/crash` 管理。
- 不读配置；日志级别、目录、轮转参数都由上游传入。
