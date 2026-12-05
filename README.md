# OhMyGoChore

MyGo 应用的轻量基础设施层：崩溃兜底、fatal runtime 输出、崩溃报告保留和库内 i18n。

模块：`github.com/shuiping233/ohmygochore`

OhMyGoChore **不是 UI 库**，也不是控件库。它只放每个 MyGo app 都需要、但不属于界面或业务的进程级基础设施。

## 包

| 包 | 内容 |
| --- | --- |
| `crash` | panic 兜底、goroutine 包装、崩溃报告、fatal runtime 输出和报告保留 |
| `i18n` | 库内消息，命名空间 `ohmygochore`，语言跟随 mygo |

## 使用

```sh
go get github.com/shuiping233/ohmygochore@latest
```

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

`ShowDialog` 是 app 自己的 mygo 弹窗；文案直接用 `github.com/shuiping233/ohmygochore/i18n`：

```go
Title:   chorei18n.CrashTitle(i18n.AppTitle()),
Message: chorei18n.CrashMessage(),
Detail:  chorei18n.CrashDetail(constants.AppVersion, reason, path),
Buttons: []string{chorei18n.CrashExit()},
```

`i18n` 的语言来自 `mygo/i18n.Locale()`，跟随 `mygo.App.SetLocale`；库不注册 catalog，也不需要 app 再同步语言。

## Agent Skills

把 OhMyGoChore 指南安装到编码 agent：

```sh
npx skills add shuiping233/ohmygochore
```

非交互安装：

```sh
npx skills add shuiping233/ohmygochore --skill ohmygochore -y
```

Skill 覆盖初始化、弹窗、i18n 覆盖、goroutine 边界和常见坑。正文为中文；`description` 保留英文关键词，方便检索。

## 链接

- [DESIGN.md](DESIGN.md)：边界、崩溃生命周期和 i18n 规则。
- [AGENTS.md](AGENTS.md)：开发、测试和版本规则。
- [docs/app-integration.md](docs/app-integration.md)：接进 app 的步骤和检查清单。
- [skills/ohmygochore/SKILL.md](skills/ohmygochore/SKILL.md)：Agent Skill。
