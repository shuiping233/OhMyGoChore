# debounce

把高频触发合并成一次执行。两套语义：

| 类型 | 用途 |
| --- | --- |
| `Debouncer[T]` | 值进来，在后台跑一个**可取消**的回调 |
| `ChanDebouncer[T]` | 只做过滤，把最新值送到 channel，慢活由读 `Out` 的一方决定 |

两套都只依赖 `crash`、`context` 和标准库，不依赖 UI。UI 和非 UI 都能用。

## 回调版

```go
d := debounce.New(
	debounce.Options{Delay: 300 * time.Millisecond},
	func(ctx context.Context, query string) error {
		items, err := search(ctx, query)
		if err != nil {
			return err
		}
		// 不在主线程；改 UI 状态要加锁 + invalidate
		return nil
	},
)

d.Trigger("go")
d.Flush()   // 回车：立刻执行待执行值
d.Cancel()  // 清空/切页：丢掉待执行值并取消正在跑的回调
```

需要跟窗口/页面生命周期绑定时用 `NewWithContext`：

```go
d := debounce.NewWithContext(ctx, opts, fn)
```

行为：

- 静默 `Delay` 之后执行一次，值是最后一次 `Trigger` 的。
- 新触发会取消上一轮**正在执行**的回调；回调必须把 `ctx` 传下去，否则取消只是形式。
- 取消挡不住“旧结果晚到”：回调可能重叠，共享状态要自己比对（例如 query 是否仍是当前输入）。
- 内部没有常驻 goroutine；`Trigger` 只是重置 `time.AfterFunc`，没有 `Close`，不用的防抖器不会泄漏。
- 回调不在主线程；改 UI 要走主线程/锁 + invalidate。
- 不要每帧 `New`；创建一次、长期持有，和 `ui.ListState` 一样。

## Channel 版

```go
d := debounce.NewChan[string](ctx, debounce.Options{
	Delay: 300 * time.Millisecond,
	Wake:  window.Invalidate,
})

d.Trigger(input) // 任意 goroutine，不阻塞
if v, ok := d.TryNext(); ok { use(v) } // UI 每帧
```

后台消费者：

```go
for v := range d.Out {
	use(v)
}
```

行为：

- `Out` 只保留最新值；没人读时新值会挤掉旧值，被挤掉的值不会补发。
- 只有最新值有意义时用它（搜索词、拖拽预览、窗口尺寸）；每个值都必须处理时不能用。
- 内部没有锁；待发值、计时器只属于内部 goroutine。
- 生命周期：`Close()`、父 ctx 断掉、上游 `close(In)`。停后 `Out` 关闭。
- `close(In)` 会把待发值立刻送出；`Close()` 丢掉待发值。
- 停下后不要再往 `In` 发；`Trigger` 在停下后会丢值，不会卡住。

## Options

```go
type Options struct {
	Delay    time.Duration
	MaxDelay time.Duration
	OnError  func(error)
	Wake     func()
}
```

| 字段 | 说明 |
| --- | --- |
| `Delay` | 最后一次触发后的静默时长 |
| `MaxDelay` | 连续触发时的最长等待；0 不限制，小于 `Delay` 按 `Delay` 算 |
| `OnError` | 回调返回的 error（`context.Canceled` 除外）；不能阻塞 |
| `Wake` | `ChanDebouncer` 出新值后调一次；UI 用它请求重绘，非 UI 可忽略 |

## 和 config 的组合

`config.Update` 是同步的；高频写由调用方包一层防抖：

```go
save := debounce.New(
	debounce.Options{Delay: 500 * time.Millisecond},
	func(ctx context.Context, s Settings) error {
		return store.Update(func(dst *Settings) { *dst = s })
	},
)

// 变更时
save.Trigger(latest)

// 退出前
save.Flush()
```

`Trigger` 传 app 手里的最新快照，不要在回调里再 `store.Get()`；`Get` 是上次落盘的值。

## 常见坑

1. 每帧 `New`：计时器每帧归零，回调永远不执行。
2. 回调里不检查 `ctx`：取消信号收到了也不生效。
3. 以为取消能撤回旧结果：回调可能已经跑完或根本不可取消，要自己比对。
4. 用 `ChanDebouncer` 处理“每个值都必须处理”的场景：被挤掉的值不会补发。
5. 在渲染主线程调 `Next()`：会一直等，界面卡住；UI 用 `TryNext()`。
6. 停下后继续往 `In` 发：会一直等；用 `Trigger` 或先检查 `Stopped()`。
7. 把 `Wake` 当业务回调：它只是“有新值了”的通知，不携带值。
