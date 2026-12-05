# ohmygochore

Boring infrastructure chores for mygo apps.

## 包

| 包 | 内容 |
| --- | --- |
| `crash` | panic 兜底、goroutine 包装、崩溃报告、fatal runtime 输出和报告保留 |

## 边界

- 只放跨 app 复用的进程/基础设施代码。
- 不 import app 代码，不 import UI 库，不访问网络。
- 控件、页面组合和业务组件不放这里。

## 测试

```sh
go test ./...
```

单测最大耗时预算 4 秒。
