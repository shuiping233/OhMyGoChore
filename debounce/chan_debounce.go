package debounce

import (
	"context"
	"errors"
	"time"

	"github.com/shuiping233/ohmygochore/crash"
)

// ChanDebouncer 是防抖的 channel 版：值从 In 进，抖动被滤掉，Out 上只会收到
// 「停手 Delay 之后剩下的最后一个值」。
//
// 和回调版 Debouncer 的分工：回调版是「值进来，帮我在后台跑一个能取消的慢活」；
// ChanDebouncer 自己不做慢活，只管过滤，慢活谁来做、要不要取消由读 Out 的一方
// 决定。所以它没有回调、没有 panic 处理、也不用去打断谁，代码比回调版短一半。
//
// 上游不用锁。把状态留在自己这边（界面就是主线程），每帧干这两件事就完了：
//
//	d.Trigger(w.size)                       // 值进来
//	if v, ok := d.TryNext(); ok { use(v) }  // 值出去
//
// 也可以两边都走裸 channel、自己 select，好处是能和别的 channel、ctx、超时一起等。
// 发送方（另一个 goroutine）：
//
//	for _, v := range values {
//		select {
//		case d.In <- v:
//		case <-ctx.Done():
//			return
//		}
//	}
//	close(d.In) // 喂完了：待发的值会立刻送出来，然后 Out 关闭
//
// 接收方：
//
//	for v := range d.Out {
//		use(v)
//	}
//
// 内部也没有锁：In/Out 之外的状态（待发的值、计时器）只属于内部那一个 goroutine。
// 对比回调版，就是「那把 mutex 换成了一个 goroutine 的所有权」。
//
// Out 里只留最新值：没人读的时候新值会挤掉旧值，所以读到的永远是最新的那个，但
// 被挤掉的值就再也看不到了。值只有最新一个有意义时正合适（搜索词、拖拽预览、
// 窗口尺寸、resize 重算布局）；每个值都必须处理时（每笔订单、每次保存）不能用它。
//
// 生命周期三种停法：Close()（最省事）、父 ctx 断掉、上游 close(In)（这个会把待发
// 的值立刻送出来）。停下来之后 Out 关闭，Next 返回 ErrStopped，TryNext 返回 false
// 且 Stopped 变 true，上游 range Out 会自然结束。别在停下来之后还往 In 里发
// （没人接了，会一直等下去）。
type ChanDebouncer[T any] struct {
	// In 是塞值的入口，send-only。也可以用 Trigger() 来发送值；自己 select 塞的时候才直接发它
	// （满了会等内部取走一会儿，停下来之后发会一直等）。
	In chan<- T

	// Out 吐出防抖后的最新值，只读，由内部关闭，别自己关。
	Out <-chan T

	in   chan T
	done chan struct{}
	stop context.CancelFunc
}

// ErrStopped 表示防抖器已经停下来了（Close、close(In) 或者父 ctx 断了），
// Next 之后不会再有值。
var ErrStopped = errors.New("debounce: stopped")

// NewChan 建一个 channel 版防抖器。生命周期跟着 ctx，也可以自己
// Close()。opts 里的 OnError 用不上（这里没有回调），忽略；Wake 用来在有新值
// 之后叫醒界面重绘。
func NewChan[T any](ctx context.Context, opts Options) *ChanDebouncer[T] {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = normalizeDebounce(opts)
	in := make(chan T, 1)
	out := make(chan T, 1)
	done := make(chan struct{})
	ctx, stop := context.WithCancel(ctx)
	d := &ChanDebouncer[T]{In: in, Out: out, in: in, done: done, stop: stop}
	crash.Go("debounce.chan", func() {
		d.run(ctx, out, done, opts)
	})
	return d
}

// Trigger 塞一个值，坚决不等，也不会丢：In 里要是压着一个还没被内部取走的旧值，
// 就把它挤掉换成新的（对防抖来说那个旧值本来就要被新值盖掉）。停下来之后再调它
// 不会卡住（值丢掉）。
//
// 想自己 select 塞（比如和别的 channel 一起等）就直接往 In 里发；In 是裸 channel，
// 满了会等，停下来之后发会一直等，用它就得自己看住这两种情况。
//
// close(In) 之后再用 Trigger / 往 In 里发都会 panic（send on closed channel），
// 两种写法别混着用。
func (d *ChanDebouncer[T]) Trigger(v T) {
	select {
	case <-d.in: // 腾位置：那个没被取走的旧值本来就要被新值盖掉
	default:
	}
	select {
	case d.in <- v:
	case <-d.done: // 停了就丢掉，免得一直等
	}
}

// Next 阻塞等下一个防抖后的值，省得自己 select Out，简单的后台消费用这个就够。
// 防抖器停下来时返回 ErrStopped，之后不会再有值。
//
// 别在渲染/主线程上调用它：它会一直等，界面就卡住了。
func (d *ChanDebouncer[T]) Next() (T, error) {
	v, ok := <-d.Out
	if !ok {
		var zero T
		return zero, ErrStopped
	}
	return v, nil
}

// TryNext 非阻塞捞一下有没有新值，界面每帧用这个。和 Next 的区别就是它不等。
//
// ok=false 有两种可能：这帧还没值，或者已经停了；要区分就看 Stopped()。
func (d *ChanDebouncer[T]) TryNext() (v T, ok bool) {
	select {
	case v, ok = <-d.Out:
		return v, ok
	default:
	}
	return v, ok
}

// Stopped 报告防抖器是不是已经停了（Close、close(In) 或者父 ctx 断了）。
func (d *ChanDebouncer[T]) Stopped() bool {
	select {
	case <-d.done:
		return true
	default:
		return false
	}
}

// Close 停掉防抖器：内部 goroutine 退出、Out 关闭，待发的值丢掉（想让它送出来就
// 先 close(In)）。Close 之后别再往 In 里发，会一直等。可以重复调。
func (d *ChanDebouncer[T]) Close() { d.stop() }

// run 是内部唯一那个 goroutine，待发的值、这一串触发的起点、计时器都只属于它，
// 所以整个防抖器一把锁都不需要。
func (d *ChanDebouncer[T]) run(ctx context.Context, out chan T, done chan struct{}, opts Options) {
	defer close(out)
	defer close(done)

	var (
		latest  T
		pending bool
		first   time.Time
		due     time.Time
	)
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}

	for {
		select {
		case <-ctx.Done():
			return

		case v, ok := <-d.in:
			if !ok {
				if pending {
					pushLatest(out, latest)
				}
				return
			}
			latest, pending = v, true
			now := time.Now()
			if first.IsZero() {
				first = now
			}
			due = now.Add(opts.Delay)
			if opts.MaxDelay > 0 {
				if limit := first.Add(opts.MaxDelay); limit.Before(due) {
					due = limit
				}
			}
			arm(timer, time.Until(due))

		case fired := <-timer.C:
			if fired.Before(due) {
				arm(timer, time.Until(due))
				continue
			}
			if pending {
				pending, first = false, time.Time{}
				pushLatest(out, latest)
				if opts.Wake != nil {
					opts.Wake()
				}
			}
		}
	}
}

// pushLatest 把最新值交给上游。先掏掉还没人读走的旧值，这样上游读到的永远是最新
// 的那个；掏完再塞，塞这一步就不会阻塞（要么有空位，要么正好有 goroutine 在等）。
func pushLatest[T any](out chan T, v T) {
	select {
	case <-out:
	default:
	}
	out <- v
}

// arm 重新给计时器上弦。先 Stop 再排空，免得残留的到点值被当成一次新的到点。
func arm(timer *time.Timer, d time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(d)
}
