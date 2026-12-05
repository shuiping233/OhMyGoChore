package crash

import (
	"runtime/debug"
	"sync"
	"sync/atomic"
)

// Config 配置崩溃处理。Init 之后调用 InstallFatalOutput。
type Config struct {
	// Version 写入崩溃报告，便于定位版本。
	Version string
	// LogDir 返回日志根目录；nil 时使用系统临时目录。
	LogDir func() (string, error)
	// RunOnMain 把崩溃清理投递到主线程；nil 时在当前 goroutine 执行。
	RunOnMain func(func())
	// ShowDialog 显示崩溃原因和报告路径；nil 时写 stderr。
	ShowDialog func(reason, reportPath string)
	// MaxReports 启动时保留的崩溃报告数量；0 表示 10。
	MaxReports int
}

var (
	pending  atomic.Bool
	quitting atomic.Bool

	cleanupMu sync.RWMutex
	cleanupFn func()

	version    string
	logDir     = defaultLogDir
	runOnMain  = inline
	showDialog = defaultShowDialog
	maxReports = defaultMaxReports
)

func inline(fn func()) { fn() }

// Init 保存配置。它不安装 fatal 输出，避免测试改动进程级状态。
func Init(cfg Config) {
	version = cfg.Version
	logDir = cfg.LogDir
	if logDir == nil {
		logDir = defaultLogDir
	}
	runOnMain = cfg.RunOnMain
	if runOnMain == nil {
		runOnMain = inline
	}
	showDialog = cfg.ShowDialog
	if showDialog == nil {
		showDialog = defaultShowDialog
	}
	maxReports = cfg.MaxReports
	if maxReports <= 0 {
		maxReports = defaultMaxReports
	}
}

// SetCleanup sets the function that runs before the process exits on a crash.
func SetCleanup(fn func()) {
	cleanupMu.Lock()
	cleanupFn = fn
	cleanupMu.Unlock()
}

// BeginQuit suppresses the crash dialog once a normal quit starts.
func BeginQuit() {
	quitting.Store(true)
}

// CancelQuit restores the crash dialog when a quit is canceled.
func CancelQuit() {
	quitting.Store(false)
}

// RecoverMain handles a panic in main. Defer it at the start of main.
func RecoverMain() {
	if pending.Load() {
		return
	}
	if v := recover(); v != nil {
		handle("main", v, debug.Stack(), true, true)
	}
}

// Guard runs fn and handles a panic in it as fatal.
func Guard(name string, fn func()) {
	guard(name, fn, true, true)
}

// GuardQuiet is Guard without the crash dialog, for quit callbacks.
func GuardQuiet(name string, fn func()) {
	guard(name, fn, false, true)
}

// Go runs fn in a new goroutine and handles a panic in it as fatal.
func Go(name string, fn func()) {
	go guard(name, fn, true, false)
}

// GoWG runs fn in a new goroutine tracked by wg and handles a panic as fatal.
func GoWG(wg *sync.WaitGroup, name string, fn func()) {
	wg.Go(func() {
		guard(name, fn, true, false)
	})
}

func guard(name string, fn func(), show, mainThread bool) {
	if pending.Load() {
		return
	}
	defer func() {
		if v := recover(); v != nil {
			handle(name, v, debug.Stack(), show, mainThread)
		}
	}()
	fn()
}

// ReportError handles a non-panic error that prevents the app from continuing.
func ReportError(name string, err error) {
	if err == nil {
		return
	}
	handle(name, err, nil, true, true)
}
