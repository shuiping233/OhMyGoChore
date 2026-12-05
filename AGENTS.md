# OhMyGoChore 开发规则

OhMyGoChore 是 MyGo 应用的共享基础设施层。它不是 UI 库；边界和设计见 [DESIGN.md](DESIGN.md)。

## 文档

- 每次修改代码、API 或行为，必须同步跟进相关 Markdown：
  - `README.md` / `DESIGN.md`
  - 对应包的 `README.md`
  - `docs/`
  - `skills/ohmygochore/SKILL.md` 和 `skills/ohmygochore/references/`
- 尤其是 skills：API、i18n 键或崩溃行为变化时，必须更新 `SKILL.md` 和 references，不能让 agent 继续按旧 API 生成代码。
- 文档写职责边界、约定、非显而易见的坑和决策；不写行号，不复制大段代码。
- 方向性变更先和开发者确认，再改文档和代码。

## 测试

- 每个包执行 `go test ./...`；单测最大耗时预算 4 秒，超过要报告原因和耗时。
- `crash` 至少覆盖：Guard 退出、GuardQuiet、BeginQuit/CancelQuit、Go/GoWG、只处理第一个 panic、报告文件、报告保留、fatal 提升。
- `logging` 至少覆盖：时间命名、轮转/压缩、替换 writer、并发轮转、按 layout 清理、日志行格式。
- 测试只调用 `Init`，不调用 `InstallFatalOutput`，避免改动进程级 fatal 输出。
- 临时文件、日志、`fatal.tmp` 不提交。

## 日志

- 每个包声明局部 logger：`var log = logging.Component("pkg")`；全局函数只给 `main` / bootstrap。
- component 名稳定、小写、低基数；不要拼用户名、URL、任务 ID。
- 额外字段用 `With`；日志级别全局生效，组件不自己设置级别。
- `LogDir` 由上游传入；文件名按 `FileNameLayout`（默认 `2006-01-02_15-04-05`）生成，清理只碰匹配 layout 的文件。
- 除了 `logging` 自身，库包不打印日志；`config` 返回 error，由调用方决定是否记录。

## i18n

- 源语言是 `zh-Hans`；新增文案同时补 `en`。
- 键用 camelCase；库的命名空间是 `ohmygochore`。
- 库 catalog 用 `NewLibraryCatalog` 创建，不调用 `Register`；app 用 `ohmygochore.<key>` 覆盖。
- 不要在代码里硬编码用户可见文案。

## 版本

- 用 tag 发版，不用 `v1/` 目录。
- 开发期 `v0.x`；API 稳定后发 `v1.0.0`。
- 破坏性变更优先用新的 module path `/v2` 或独立仓库，不同时维护两套。
- module path 必须保持全小写 `github.com/shuiping233/ohmygochore`。

## 提交

- 不提交生成物、临时文件、日志、崩溃报告或 `fatal.tmp`。
- `gofmt`、`go vet ./...`、`go test ./...` 通过后再提交。
