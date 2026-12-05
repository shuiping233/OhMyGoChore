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
- `config` 至少覆盖：JSON 默认、缺失文件、解码错误、原子写、normalize、`OpenFirst` 同名冲突/解码不 fall through、内存 backend、自定义 codec。
- `debounce` 至少覆盖：合并到最新值、静默期、`MaxDelay`、`Flush`/`Cancel`、取消在跑回调、父 ctx、`OnError`、`Close`/`close(In)`/`ErrStopped`。
- 测试只调用 `Init`，不调用 `InstallFatalOutput`，避免改动进程级 fatal 输出。
- 临时文件、日志、`fatal.tmp` 不提交。

## 日志

- 每个包声明局部 logger：`var log = logging.Component("pkg")`；全局函数只给 `main` / bootstrap。
- component 名稳定、小写、低基数；不要拼用户名、URL、任务 ID。
- 额外字段用 `With`；日志级别全局生效，组件不自己设置级别。
- `LogDir` 由上游传入；文件名按 `FileNameLayout`（默认 `2006-01-02_15-04-05`）生成，清理只碰匹配 layout 的文件。
- 除了 `logging` 自身，库包不打印日志；`config` 返回 error，由调用方决定是否记录。

## 配置

- `config` 只做存储；schema、默认值、版本、只读和业务 normalize 留在 app。
- JSON 内建，必须用 `encoding/json/v2`；YAML 用 `go.yaml.in/yaml/v4`，TOML 用 `github.com/pelletier/go-toml/v2`。
- 新格式放 `config/<format>` 子包，`init` 里 `config.Register`；没 import 时必须返回带 import 路径的 `codec not registered` 错误。
- `Options` 的零值语义不要改：`Format` 零值 JSON，`Codec` nil 用注册表，`Backend` nil 用 OS，`Normalize` nil 不处理。
- `OpenFirst` 同目录同 stem 多后缀必须返回 `MultipleFilesError`；解码失败不能 fall through。
- 写盘必须原子；新增 backend 时保持 `Sync` + `Rename` 语义。
- TOML 没有 `null`；示例和文档不要用 nil 指针字段表达缺失。
- 测试用 `config/configtest` 的内存 backend；OS backend 只保留原子写/权限测试。

## 防抖

- `debounce` 放通用触发合并，不依赖 UI；不要在 `component` / `ohmygoui` 里再放一份。
- 回调版和 channel 版的语义不同：回调版负责执行和取消，channel 版只过滤最新值；文档必须写清楚。
- 新触发会取消正在跑的回调；回调必须检查 `ctx`，调用方要自己处理旧结果晚到/回调重叠。
- `ChanDebouncer` 只适用于“最新值有意义”的场景；每个值都必须处理时不能用。
- `crash.Go` 标签用 `debounce.fire` / `debounce.chan`，不要拼动态值。
- 测试用短真实延迟 + channel；不引入 fake clock，单测必须低于 4s。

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
