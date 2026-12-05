package debounce

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

type runLog struct {
	mu   sync.Mutex
	vals []int
}

func (l *runLog) f(_ context.Context, v int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.vals = append(l.vals, v)
	return nil
}

func (l *runLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.vals)
}

func (l *runLog) snapshot() []int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]int(nil), l.vals...)
}

// 静默期内多次触发只执行一次，且执行的是最新值。
func TestDebouncerCoalescesToLatest(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 30 * time.Millisecond}, log.f)

	for i := 1; i <= 5; i++ {
		d.Trigger(i)
	}
	waitFor(t, time.Second, func() bool { return log.count() > 0 })
	time.Sleep(80 * time.Millisecond)

	if got := log.snapshot(); len(got) != 1 || got[0] != 5 {
		t.Fatalf("应该只执行一次且值为 5，实际执行了 %v", got)
	}
}

// Delay 没到不执行。
func TestDebouncerWaitsForQuiet(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 80 * time.Millisecond}, log.f)

	d.Trigger(1)
	time.Sleep(30 * time.Millisecond)
	if log.count() != 0 {
		t.Fatal("静默期没满就执行了")
	}

	waitFor(t, time.Second, func() bool { return log.count() == 1 })
}

// Delay 为 0 时也走计时器，不阻塞调用方。
func TestDebouncerZeroDelay(t *testing.T) {
	var log runLog
	d := New(Options{}, log.f)

	d.Trigger(1)
	waitFor(t, time.Second, func() bool { return log.count() == 1 })
}

// Flush 不等 Delay 立刻执行，之后不会因为原来的计时器再执行一次。
func TestDebouncerFlushRunsNow(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 5 * time.Second}, log.f)

	d.Trigger(7)
	d.Flush()
	waitFor(t, time.Second, func() bool { return log.count() > 0 })
	time.Sleep(50 * time.Millisecond)

	if got := log.snapshot(); len(got) != 1 || got[0] != 7 {
		t.Fatalf("Flush 应该只执行一次且值为 7，实际执行了 %v", got)
	}
}

// 没有待执行的值时 Flush 什么都不做。
func TestDebouncerFlushWithoutPending(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 10 * time.Millisecond}, log.f)

	d.Flush()
	time.Sleep(50 * time.Millisecond)
	if log.count() != 0 {
		t.Fatal("没有待执行的值却执行了")
	}
}

// Cancel 丢掉待执行的值，但防抖器不作废，之后还能触发。
func TestDebouncerCancelDropsPending(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 30 * time.Millisecond}, log.f)

	d.Trigger(1)
	d.Cancel()
	time.Sleep(80 * time.Millisecond)
	if log.count() != 0 {
		t.Fatal("Cancel 之后仍然执行了")
	}

	d.Trigger(2)
	waitFor(t, time.Second, func() bool { return log.count() == 1 })
	if got := log.snapshot(); got[0] != 2 {
		t.Fatalf("Cancel 之后的新触发应该执行值 2，实际 %v", got)
	}
}

// 一直连续触发时，MaxDelay 是最长等待，不会永远不执行。
func TestDebouncerMaxDelay(t *testing.T) {
	var mu sync.Mutex
	runs, firstRun := 0, time.Duration(0)
	start := time.Now()
	d := New(Options{
		Delay:    100 * time.Millisecond,
		MaxDelay: 120 * time.Millisecond,
	}, func(context.Context, int) error {
		mu.Lock()
		defer mu.Unlock()
		runs++
		if runs == 1 {
			firstRun = time.Since(start)
		}
		return nil
	})

	for time.Since(start) < 300*time.Millisecond {
		d.Trigger(1)
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if runs == 0 {
		t.Fatal("连续触发 300ms 一次都没执行")
	}
	if firstRun > 200*time.Millisecond {
		t.Fatalf("MaxDelay 120ms 生效时首次执行应在 200ms 内，实际 %v", firstRun)
	}
	if runs > 6 {
		t.Fatalf("连续触发 300ms 执行了 %d 次，MaxDelay 没兜住", runs)
	}
}

// MaxDelay 小于 Delay 时按 Delay 算。
func TestDebouncerMaxDelayFloor(t *testing.T) {
	d := New(Options{Delay: 100 * time.Millisecond, MaxDelay: 10 * time.Millisecond}, func(context.Context, int) error {
		return nil
	})
	if d.opts.MaxDelay != 100*time.Millisecond {
		t.Fatalf("MaxDelay 应该抬到 Delay，实际 %v", d.opts.MaxDelay)
	}
}

// 新触发立刻取消正在执行的回调，回调通过 ctx 收到取消。
func TestDebouncerCancelsRunningCallback(t *testing.T) {
	firstStarted := make(chan struct{})
	firstCanceled := make(chan struct{})
	secondRun := make(chan int, 1)

	d := New(Options{Delay: 10 * time.Millisecond}, func(ctx context.Context, v int) error {
		if v == 1 {
			close(firstStarted)
			<-ctx.Done()
			close(firstCanceled)
			return ctx.Err()
		}
		secondRun <- v
		return nil
	})

	d.Trigger(1)
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("第一次回调没有执行")
	}

	d.Trigger(2)
	select {
	case <-firstCanceled:
	case <-time.After(time.Second):
		t.Fatal("新触发没有取消正在执行的回调")
	}
	select {
	case v := <-secondRun:
		if v != 2 {
			t.Fatalf("第二次回调的值应该为 2，实际 %d", v)
		}
	case <-time.After(time.Second):
		t.Fatal("第二次回调没有执行")
	}
}

// 父 ctx 结束后不再触发，待执行的值丢掉。
func TestDebouncerWithContextStops(t *testing.T) {
	var log runLog
	ctx, cancel := context.WithCancel(context.Background())
	d := NewWithContext(ctx, Options{Delay: 20 * time.Millisecond}, log.f)

	d.Trigger(1)
	cancel()
	time.Sleep(100 * time.Millisecond)
	if log.count() != 0 {
		t.Fatal("父 ctx 结束后仍然执行了")
	}

	d.Trigger(2)
	time.Sleep(100 * time.Millisecond)
	if log.count() != 0 {
		t.Fatal("父 ctx 结束后还能触发")
	}
}

// 父 ctx 结束会取消正在执行的回调。
func TestDebouncerWithContextCancelsInFlight(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	d := NewWithContext(ctx, Options{Delay: 10 * time.Millisecond}, func(c context.Context, _ int) error {
		close(started)
		<-c.Done()
		close(canceled)
		return c.Err()
	})

	d.Trigger(1)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("回调没有执行")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("父 ctx 结束没有取消正在执行的回调")
	}
}

// 回调返回的错误交给 OnError。
func TestDebouncerReportsError(t *testing.T) {
	boom := errors.New("boom")
	errs := make(chan error, 1)
	d := New(Options{
		Delay:   10 * time.Millisecond,
		OnError: func(err error) { errs <- err },
	}, func(context.Context, int) error { return boom })

	d.Trigger(1)
	select {
	case err := <-errs:
		if !errors.Is(err, boom) {
			t.Fatalf("OnError 收到的错误不对：%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("OnError 没有收到错误")
	}
}

// 被取消不算错误，不进 OnError。
func TestDebouncerIgnoresCanceledError(t *testing.T) {
	errs := make(chan error, 1)
	d := New(Options{
		Delay:   10 * time.Millisecond,
		OnError: func(err error) { errs <- err },
	}, func(context.Context, int) error { return context.Canceled })

	d.Trigger(1)
	select {
	case err := <-errs:
		t.Fatalf("取消不该进 OnError：%v", err)
	case <-time.After(80 * time.Millisecond):
	}
}

// 任意 goroutine 并发触发，-race 下不报竞争，且仍有执行。
func TestDebouncerConcurrentTriggers(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 20 * time.Millisecond}, log.f)

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range 50 {
				d.Trigger(g*100 + i)
			}
		}(g)
	}
	wg.Wait()

	waitFor(t, 2*time.Second, func() bool { return log.count() > 0 })
}

// 触发、取消、立刻执行混在一起也不死锁、不竞争。
func TestDebouncerConcurrentMix(t *testing.T) {
	var log runLog
	d := New(Options{Delay: 5 * time.Millisecond}, log.f)

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range 30 {
				switch (g + i) % 3 {
				case 0:
					d.Trigger(i)
				case 1:
					d.Flush()
				default:
					d.Cancel()
				}
			}
		}(g)
	}
	wg.Wait()

	d.Trigger(99)
	waitFor(t, 2*time.Second, func() bool { return log.count() > 0 })
}

// 单线程连打触发：模拟"每帧触发一次"这种高频场景。
func BenchmarkDebouncerTrigger(b *testing.B) {
	d := New(Options{Delay: time.Hour}, func(context.Context, int) error { return nil })
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		d.Trigger(i)
	}
}

// 两个 goroutine 抢同一把锁时的成本。
func BenchmarkDebouncerTriggerContended(b *testing.B) {
	d := New(Options{Delay: time.Hour}, func(context.Context, int) error { return nil })
	var wg sync.WaitGroup
	b.ReportAllocs()
	for range 2 {
		wg.Go(func() {
			for i := 0; i < b.N/2; i++ {
				d.Trigger(i)
			}
		})
	}
	wg.Wait()
}
