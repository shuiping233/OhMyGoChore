package debounce

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/shuiping233/ohmygochore/crash"
)

// Debouncer 把高频触发合并成一次执行：静默 Delay 之后跑一次回调，值是最后一次
// 触发传进来的。新触发会立刻 cancel 上一轮正在执行的回调（和 C# 的
// CancellationTokenSource 写法一致），所以回调里的耗时操作要把 ctx 传下去，
// 否则取消不掉——ctx 只是取消信号，不检查就等于没取消。
//
// 内部没有常驻 goroutine：Trigger 只记最新值、打断在跑的回调、重置一个
// time.AfterFunc 计时器，到点由计时器自己起 goroutine 执行回调。所以没有 Close，
// 不用的防抖器放着也不会泄漏。
//
// 创建一次、长期持有（和 ui.ListState 一样），不要在 View 里每帧创建，那样每帧
// 都会把计时器归零，回调永远不执行：
//
//	a.search = New(Options{Delay: 300 * time.Millisecond},
//		func(ctx context.Context, q string) error {
//			items, err := search(ctx, q)
//			if err != nil {
//				return err
//			}
//			a.demoMu.Lock()
//			a.items = items
//			a.demoMu.Unlock()
//			a.refresh()
//			return nil
//		})
//
// 回调不在主线程，改界面状态要走 a.demoMu + a.refresh()，或者整段包进
// a.Win.Update。
//
// 取消挡不住「旧结果晚到」：回调已经开始、或者请求根本不可取消时，它仍可能把
// 过期结果写进状态；而且被取消的回调没返回前，新回调可能已经在跑，两次回调会
// 重叠。回调里要自己比对（比如 q 是不是还是当前输入），共享状态也要按「可能有
// 多个回调同时写」来处理。
//
// 触发方式见 Trigger、Flush、Cancel。
type Debouncer[T any] struct {
	opts Options
	fn   func(context.Context, T) error
	base context.Context

	mu      sync.Mutex
	latest  T
	pending bool
	first   time.Time
	due     time.Time
	timer   *time.Timer
	run     context.CancelFunc
}

// Options 描述防抖行为。
type Options struct {
	// Delay 是最后一次触发之后的静默时长，静默满这么久才执行回调。
	Delay time.Duration
	// MaxDelay 是连续触发时的最长等待，避免用户一直输入导致回调永远不执行，
	// 0 表示不限制；小于 Delay 时按 Delay 算，和 mygo 的 FileWatchOptions 一致。
	MaxDelay time.Duration
	// OnError 收回调返回的 error（被取消 context.Canceled 除外）。
	// 不允许它阻塞，不允许它为 nil 时调用方只吞掉回调错误由 Debouncer 用。
	OnError func(error)
	// Wake 在 ChanDebouncer 往 Out 里放了新值之后调一次，界面用它请求重绘
	// （mygo 的 Window.Invalidate、App.refresh 都能跨 goroutine 调）。只有
	// ChanDebouncer 用；回调版不需要，回调自己就会去改状态。
	Wake func()
}

// normalizeDebounce 修正选项：Delay 不能为负；MaxDelay 比 Delay 还小就跟 Delay
// 一样（和 mygo 的 FileWatchOptions 一致）。
func normalizeDebounce(opts Options) Options {
	if opts.Delay < 0 {
		opts.Delay = 0
	}
	if opts.MaxDelay > 0 && opts.MaxDelay < opts.Delay {
		opts.MaxDelay = opts.Delay
	}
	return opts
}

// New 建一个不带外部生命周期的防抖器：没有 Close，调用方自己停止触发
// 就结束了。回调里有网络请求之类的活，用 NewWithContext 把生命周期绑到
// 窗口上。
func New[T any](opts Options, fn func(context.Context, T) error) *Debouncer[T] {
	return NewWithContext(context.Background(), opts, fn)
}

// NewWithContext 和 New 一样，只是多一个父 ctx：父 ctx 结束
// （比如窗口关闭）之后 Trigger 不再生效，待执行的值被丢掉，正在跑的回调收到取消。
func NewWithContext[T any](ctx context.Context, opts Options, fn func(context.Context, T) error) *Debouncer[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = normalizeDebounce(opts)
	return &Debouncer[T]{opts: opts, fn: fn, base: ctx}
}

// Trigger 记下最新的值，并把执行推迟到静默 Delay 之后；任何 goroutine 都能调，
// 不阻塞。同一个防抖器同一时刻只有一个待执行的值，后来的覆盖先前的。
func (d *Debouncer[T]) Trigger(v T) {
	d.mu.Lock()
	if d.stopped() {
		d.mu.Unlock()
		return
	}
	now := time.Now()
	d.latest = v
	if !d.pending {
		d.pending = true
		d.first = now
	}
	d.cancelRun()
	if d.opts.MaxDelay > 0 && now.Sub(d.first) >= d.opts.MaxDelay {
		d.due = now
		d.mu.Unlock()
		crash.Go("debounce.fire", d.fire)
		return
	}
	d.due = now.Add(d.opts.Delay)
	d.arm(d.opts.Delay)
	d.mu.Unlock()
}

// Flush 立刻执行待执行的值，不等 Delay，比如搜索框的回车。没有待执行的值时什么
// 都不做；执行之后新的触发照常重新计时。回调同样不在调用线程上跑。
func (d *Debouncer[T]) Flush() {
	d.mu.Lock()
	if !d.pending || d.stopped() {
		d.mu.Unlock()
		return
	}
	if d.timer != nil {
		d.timer.Stop()
	}
	d.due = time.Now()
	d.mu.Unlock()
	crash.Go("debounce.fire", d.fire)
}

// Cancel 丢掉待执行的值，并取消正在执行的回调，比如输入框被清空、切走了页面。
// 之后还能继续 Trigger。
func (d *Debouncer[T]) Cancel() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		d.timer.Stop()
	}
	d.pending = false
	d.cancelRun()
	var zero T
	d.latest = zero
}

func (d *Debouncer[T]) stopped() bool {
	return d.base.Err() != nil
}

func (d *Debouncer[T]) cancelRun() {
	if d.run != nil {
		d.run()
		d.run = nil
	}
}

func (d *Debouncer[T]) arm(delay time.Duration) {
	if d.timer == nil {
		d.timer = time.AfterFunc(delay, func() {
			crash.Go("debounce.fire", d.fire)
		})
		return
	}
	d.timer.Reset(delay)
}

func (d *Debouncer[T]) fire() {
	v, ctx, cancel, ok := d.take()
	if !ok {
		return
	}
	defer cancel()
	d.call(ctx, v)
}

// take 取走待执行的值并给它一个本轮 ctx。计时器到期和 Reset 之间有竞争的空档：
// 已经排上的 fire 可能在 Reset 之后才跑，所以这里用 due 再确认一次还没到点就
// 当作没发生，否则会提前执行。
func (d *Debouncer[T]) take() (T, context.Context, context.CancelFunc, bool) {
	var zero T
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.pending || time.Now().Before(d.due) || d.stopped() {
		return zero, nil, nil, false
	}
	v := d.latest
	d.pending = false
	ctx, cancel := context.WithCancel(d.base)
	d.run = cancel
	return v, ctx, cancel, true
}

func (d *Debouncer[T]) call(ctx context.Context, v T) {
	if err := d.fn(ctx, v); err != nil {
		d.report(err)
	}
}

func (d *Debouncer[T]) report(err error) {
	if err == nil || d.opts.OnError == nil || errors.Is(err, context.Canceled) {
		return
	}
	d.opts.OnError(err)
}
