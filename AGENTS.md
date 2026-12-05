# ohmygochore

## 边界

- 只放跨 app 复用的进程/基础设施代码：崩溃兜底、日志、路径、更新等。
- 不 import app 代码，不 import UI 库，不访问网络。
- 控件、页面组合和业务组件不放这里。

## 约定

- 每个包维护自己的 README；改代码时同步更新。
- 单测最大耗时预算 4 秒；超过要报告原因和耗时。
- 不写裸 `go`，需要 goroutine 时由调用方用 `crash.Go` / `crash.GoWG`；crash 库自身和 `_test.go` 例外。
- 提交前运行 `gofmt`、`go vet ./...`、`go test ./...`。

## 文档

- [crash/README.md](crash/README.md)：崩溃边界、报告、fatal 输出和使用约定。
