package debounce

import (
	"context"
	"errors"
	"testing"
	"time"
)

// recvChan 等一个值；超时或者通道已关闭都返回 ok=false。
func recvChan[T any](t *testing.T, ch <-chan T, timeout time.Duration) (T, bool) {
	t.Helper()
	var zero T
	select {
	case v, ok := <-ch:
		return v, ok
	case <-time.After(timeout):
		return zero, false
	}
}

// chanEmpty 非阻塞看一眼有没有值（有的话会吃掉它，只在测试里用）。
func chanEmpty[T any](ch <-chan T) bool {
	select {
	case <-ch:
		return false
	default:
		return true
	}
}

// 连续塞值只出最后一个。
func TestChanDebounceCoalesces(t *testing.T) {
	d := NewChan[int](t.Context(), Options{Delay: 30 * time.Millisecond})
	for i := 1; i <= 5; i++ {
		d.Trigger(i)
	}

	v, ok := recvChan(t, d.Out, time.Second)
	if !ok || v != 5 {
		t.Fatalf("连续塞 1..5 应该只出最后一个 5，实际 ok=%v v=%d", ok, v)
	}
	if !chanEmpty(d.Out) {
		t.Fatal("应该只有一次出值")
	}
}

// 静默期没满不出值。
func TestChanDebounceWaitsForQuiet(t *testing.T) {
	d := NewChan[int](t.Context(), Options{Delay: 100 * time.Millisecond})
	d.Trigger(1)

	time.Sleep(30 * time.Millisecond)
	if !chanEmpty(d.Out) {
		t.Fatal("静默期没满就出值了")
	}

	v, ok := recvChan(t, d.Out, time.Second)
	if !ok || v != 1 {
		t.Fatalf("静默满之后应该出 1，实际 ok=%v v=%d", ok, v)
	}
}

// Delay 为 0 时立刻出值。
func TestChanDebounceZeroDelay(t *testing.T) {
	d := NewChan[int](t.Context(), Options{})
	d.Trigger(7)
	v, ok := recvChan(t, d.Out, time.Second)
	if !ok || v != 7 {
		t.Fatalf("0 延迟应该马上出 7，实际 ok=%v v=%d", ok, v)
	}
}

// 上游没读的时候只留最新值：旧值被新值挤掉，读到的永远是最新的。
func TestChanDebounceKeepsLatestUnread(t *testing.T) {
	d := NewChan[string](t.Context(), Options{Delay: 10 * time.Millisecond})

	d.Trigger("旧")
	time.Sleep(80 * time.Millisecond)
	d.Trigger("新")
	time.Sleep(80 * time.Millisecond)

	v, ok := recvChan(t, d.Out, time.Second)
	if !ok || v != "新" {
		t.Fatalf("没被读走的旧值应该被挤掉，实际 ok=%v v=%q", ok, v)
	}
	if !chanEmpty(d.Out) {
		t.Fatal("旧值不该还留着")
	}
}

// 一直塞不停时靠 MaxDelay 兜底出值。
func TestChanDebounceMaxDelay(t *testing.T) {
	d := NewChan[int](t.Context(), Options{
		Delay:    100 * time.Millisecond,
		MaxDelay: 150 * time.Millisecond,
	})

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				d.Trigger(1)
			}
		}
	}()

	v, ok := recvChan(t, d.Out, 2*time.Second)
	if !ok || v != 1 {
		t.Fatalf("静默期永远不满时应该靠 MaxDelay 出值，实际 ok=%v v=%d", ok, v)
	}
}

// close(In) 表示没有更多值了：待发的值立刻送出，然后 Out 关闭。
func TestChanDebounceCloseInFlushes(t *testing.T) {
	d := NewChan[string](t.Context(), Options{Delay: time.Hour})
	d.In <- "最后一个"
	close(d.In)

	v, ok := recvChan(t, d.Out, time.Second)
	if !ok || v != "最后一个" {
		t.Fatalf("关掉 In 应该把待发的值送出来，实际 ok=%v v=%q", ok, v)
	}

	select {
	case v, ok := <-d.Out:
		if ok {
			t.Fatalf("送完待发的值之后 Out 应该关闭，实际还读到 %q", v)
		}
	case <-time.After(time.Second):
		t.Fatal("Out 应该被关闭")
	}
}

// ctx 一断：内部 goroutine 退出，Out 关闭，待发的值丢掉。
func TestChanDebounceContextStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	d := NewChan[int](ctx, Options{Delay: time.Hour})
	d.Trigger(1)
	cancel()

	select {
	case v, ok := <-d.Out:
		if ok {
			t.Fatalf("取消之后不该再出值，读到 %d", v)
		}
	case <-time.After(time.Second):
		t.Fatal("取消之后 Out 应该被关闭")
	}
}

// 出值之后叫醒一次界面。
func TestChanDebounceWake(t *testing.T) {
	woke := make(chan struct{}, 1)
	d := NewChan[int](t.Context(), Options{
		Delay: 5 * time.Millisecond,
		Wake: func() {
			select {
			case woke <- struct{}{}:
			default:
			}
		},
	})
	d.Trigger(1)

	select {
	case <-woke:
	case <-time.After(time.Second):
		t.Fatal("出值之后应该叫醒一次")
	}
}

// 上游那句「非阻塞读一次」就是界面里每帧的用法。
func TestChanDebounceNonBlockingRead(t *testing.T) {
	d := NewChan[int](t.Context(), Options{Delay: 10 * time.Millisecond})

	select {
	case <-d.Out:
		t.Fatal("还没触发就读到值了")
	default:
	}

	d.Trigger(3)
	waitFor(t, time.Second, func() bool {
		select {
		case v := <-d.Out:
			return v == 3
		default:
			return false
		}
	})
}

// Next 是给后台消费者用的阻塞读法。
func TestChanDebounceNext(t *testing.T) {
	d := NewChan[int](t.Context(), Options{Delay: 10 * time.Millisecond})
	d.Trigger(9)

	v, err := d.Next()
	if err != nil || v != 9 {
		t.Fatalf("Next 应该等到 9，实际 v=%d err=%v", v, err)
	}
}

// Close 之后 Out 关闭，Next 返回 ErrStopped；待发的值丢掉；重复 Close 不炸。
func TestChanDebounceClose(t *testing.T) {
	d := NewChan[int](context.Background(), Options{Delay: time.Hour})
	d.Trigger(1)
	d.Close()

	if _, err := d.Next(); !errors.Is(err, ErrStopped) {
		t.Fatalf("Close 之后 Next 应该返回 ErrStopped，实际 %v", err)
	}
	d.Close()
}

// close(In) 之后：待发的值先送出来，然后 Next 返回 ErrStopped。
func TestChanDebounceNextAfterCloseIn(t *testing.T) {
	d := NewChan[string](context.Background(), Options{Delay: time.Hour})
	d.In <- "末"
	close(d.In)

	v, err := d.Next()
	if err != nil || v != "末" {
		t.Fatalf("close(In) 应该先把待发的值送出来，实际 v=%q err=%v", v, err)
	}
	if _, err := d.Next(); !errors.Is(err, ErrStopped) {
		t.Fatalf("送完之后 Next 应该返回 ErrStopped，实际 %v", err)
	}
}

// 父 ctx 断了，Next 也能醒过来（返回 ErrStopped）。
func TestChanDebounceNextStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	d := NewChan[int](ctx, Options{Delay: time.Hour})
	cancel()

	if _, err := d.Next(); !errors.Is(err, ErrStopped) {
		t.Fatalf("父 ctx 断了 Next 应该返回 ErrStopped，实际 %v", err)
	}
}

// TryNext 不等：没值就是 false。
func TestChanDebounceTryNext(t *testing.T) {
	d := NewChan[int](t.Context(), Options{Delay: 10 * time.Millisecond})
	if _, ok := d.TryNext(); ok {
		t.Fatal("还没触发就不该有值")
	}

	d.Trigger(4)
	waitFor(t, time.Second, func() bool {
		v, ok := d.TryNext()
		return ok && v == 4
	})
}

// Stopped 用来区分「这帧还没值」和「已经停了」。
func TestChanDebounceStopped(t *testing.T) {
	d := NewChan[int](context.Background(), Options{Delay: time.Hour})
	if d.Stopped() {
		t.Fatal("刚建的防抖器不该是停的")
	}

	d.Close()
	waitFor(t, time.Second, d.Stopped)
	if _, ok := d.TryNext(); ok {
		t.Fatal("停了之后不该还有值")
	}
}

// Trigger 连打不阻塞，也不丢最新的值。
func TestChanDebounceTriggerNeverLosesLatest(t *testing.T) {
	d := NewChan[int](t.Context(), Options{Delay: 20 * time.Millisecond})

	start := time.Now()
	for i := 1; i <= 1000; i++ {
		d.Trigger(i)
	}
	if spent := time.Since(start); spent > 200*time.Millisecond {
		t.Fatalf("连打 1000 次 Trigger 不该阻塞：花了 %s", spent)
	}

	v, err := d.Next()
	if err != nil || v != 1000 {
		t.Fatalf("连打之后应该拿到最后一个 1000，实际 v=%d err=%v", v, err)
	}
}

// 停下来之后 Trigger 直接丢掉，不会一直卡着。
func TestChanDebounceTriggerAfterClose(t *testing.T) {
	d := NewChan[int](context.Background(), Options{Delay: time.Hour})
	d.Close()
	waitFor(t, time.Second, d.Stopped)

	done := make(chan struct{})
	go func() {
		defer close(done)
		d.Trigger(1)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("停了之后的 Trigger 不该卡住")
	}
}
