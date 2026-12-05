# OhMyGoChore docs

- [app-integration.md](app-integration.md)：接进 MyGo app 的步骤和检查清单。
- [../DESIGN.md](../DESIGN.md)：边界、崩溃生命周期、i18n 规则。
- [../AGENTS.md](../AGENTS.md)：开发、测试和版本规则。
- [../crash/README.md](../crash/README.md)：crash 包。
- [../i18n/README.md](../i18n/README.md)：i18n 包。
- [../logging/README.md](../logging/README.md)：logging 包。
- [../config/README.md](../config/README.md)：config 存储、格式和 `OpenFirst`。
- [../config/json/README.md](../config/json/README.md)、[../config/yaml/README.md](../config/yaml/README.md)、[../config/toml/README.md](../config/toml/README.md)：可选 codec。
- [../config/configtest/README.md](../config/configtest/README.md)：内存 backend。
- [../debounce/README.md](../debounce/README.md)：回调版和 channel 版防抖。

OhMyGoChore 是进程/基础设施层，不是 UI 库。控件和页面组合请用原生 MyGo 控件、其他控件库或 `ohmygoui`。
