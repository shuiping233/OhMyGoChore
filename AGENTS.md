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
- 测试只调用 `Init`，不调用 `InstallFatalOutput`，避免改动进程级 fatal 输出。
- 临时文件、日志、`fatal.tmp` 不提交。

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
