package crash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shuiping233/ohmygochore/i18n"
)

func setupTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldExit, oldNow := exitProcess, now
	t.Cleanup(func() {
		exitProcess, now = oldExit, oldNow
		SetCleanup(nil)
		pending.Store(false)
		quitting.Store(false)
	})
	SetCleanup(nil)
	pending.Store(false)
	quitting.Store(false)
	now = func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.Local) }
	Init(Config{
		Version:   "test-version",
		LogDir:    func() (string, error) { return dir, nil },
		RunOnMain: func(fn func()) { fn() },
	})
	return dir
}

func TestGuardReportsAndExits(t *testing.T) {
	dir := setupTest(t)
	var (
		shown      bool
		cleaned    bool
		code       int
		reportPath string
	)
	showDialog = func(reason, path string) {
		shown = true
		reportPath = path
		if reason != "boom" {
			t.Errorf("reason = %q, want boom", reason)
		}
		if filepath.Dir(path) != filepath.Join(dir, crashDirName) ||
			!strings.HasPrefix(filepath.Base(path), reportPrefix) {
			t.Errorf("path = %q", path)
		}
	}
	exitProcess = func(v int) { code = v }
	SetCleanup(func() { cleaned = true })

	Guard("app.view", func() { panic("boom") })

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !cleaned {
		t.Error("cleanup was not called")
	}
	if !shown {
		t.Error("dialog was not shown")
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"panic", "app.view", "boom", "goroutine", "version=test-version"} {
		if !strings.Contains(text, want) {
			t.Errorf("crash log missing %q:\n%s", want, text)
		}
	}
}

func TestGuardQuietDoesNotShowDialog(t *testing.T) {
	setupTest(t)
	shown := false
	code := 0
	showDialog = func(reason, path string) { shown = true }
	exitProcess = func(v int) { code = v }

	GuardQuiet("window.closed", func() { panic("quiet") })

	if shown {
		t.Error("quiet guard showed a dialog")
	}
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}

func TestBeginQuitSuppressesDialog(t *testing.T) {
	setupTest(t)
	shown := false
	code := 0
	showDialog = func(reason, path string) { shown = true }
	exitProcess = func(v int) { code = v }
	BeginQuit()

	Guard("app.view", func() { panic("quitting") })

	if shown {
		t.Error("dialog shown while quitting")
	}
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}

func TestCancelQuitRestoresDialog(t *testing.T) {
	setupTest(t)
	shown := false
	showDialog = func(reason, path string) { shown = true }
	exitProcess = func(code int) {}
	BeginQuit()
	CancelQuit()

	Guard("app.view", func() { panic("resumed") })

	if !shown {
		t.Error("dialog was suppressed after the quit was canceled")
	}
}

func TestGoReportsPanic(t *testing.T) {
	setupTest(t)
	shown := make(chan struct{}, 1)
	exited := make(chan struct{}, 1)
	cleaned := make(chan struct{}, 1)
	showDialog = func(reason, path string) { shown <- struct{}{} }
	exitProcess = func(code int) { exited <- struct{}{} }
	SetCleanup(func() { cleaned <- struct{}{} })

	Go("worker.test", func() { panic("boom") })

	for _, ch := range []chan struct{}{shown, cleaned, exited} {
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("crash.Go did not report the panic")
		}
	}
}

func TestGoWGReportsPanic(t *testing.T) {
	setupTest(t)
	shown := make(chan struct{}, 1)
	exited := make(chan struct{}, 1)
	showDialog = func(reason, path string) { shown <- struct{}{} }
	exitProcess = func(code int) { exited <- struct{}{} }
	var wg sync.WaitGroup

	GoWG(&wg, "worker.test", func() { panic("boom") })

	for _, ch := range []chan struct{}{shown, exited} {
		select {
		case <-ch:
		case <-time.After(3 * time.Second):
			t.Fatal("crash.GoWG did not report the panic")
		}
	}
	wg.Wait()
}

func TestOnlyFirstPanicIsHandled(t *testing.T) {
	setupTest(t)
	shown := 0
	exited := 0
	showDialog = func(reason, path string) { shown++ }
	exitProcess = func(code int) { exited++ }

	Guard("first", func() { panic("one") })
	Guard("second", func() { panic("two") })

	if shown != 1 {
		t.Errorf("dialog shown %d times, want 1", shown)
	}
	if exited != 1 {
		t.Errorf("exit called %d times, want 1", exited)
	}
}

func TestReportError(t *testing.T) {
	setupTest(t)
	reason := ""
	reportPath := ""
	code := 0
	showDialog = func(value, path string) {
		reason = value
		reportPath = path
	}
	exitProcess = func(v int) { code = v }

	ReportError("app.run", errors.New("startup failed"))

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if reason != "startup failed" {
		t.Errorf("reason = %q", reason)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"error", "app.run", "startup failed"} {
		if !strings.Contains(text, want) {
			t.Errorf("crash log missing %q:\n%s", want, text)
		}
	}
}

func TestReportsUseSeparateFiles(t *testing.T) {
	setupTest(t)
	first, err := writeReport("first", "one", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := writeReport("second", "two", nil)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("reports share a file: %q", first)
	}
}

func TestNormalizeReason(t *testing.T) {
	if got := normalizeReason("  boom\n\tsecond  "); got != "boom second" {
		t.Errorf("normalizeReason = %q", got)
	}
	if got := normalizeReason(strings.Repeat("错", 300)); len([]rune(got)) > reasonMaxRunes || !strings.Contains(got, " … ") {
		t.Errorf("long reason not clipped: %q", got)
	}
	if got := reasonText(errors.New("boom")); got != "boom" {
		t.Errorf("reasonText = %q", got)
	}
	if got := reasonText(nil); got != i18n.CrashUnknownReason() {
		t.Errorf("reasonText(nil) = %q", got)
	}
}

func TestCleanupReportsKeepsNewest(t *testing.T) {
	dir := setupTest(t)
	crashDir := filepath.Join(dir, crashDirName)
	if err := os.MkdirAll(crashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	base := time.Now()
	for i := 0; i < defaultMaxReports+2; i++ {
		path := filepath.Join(crashDir, fmt.Sprintf("%s20260101-0000%d.log", reportPrefix, i))
		if err := os.WriteFile(path, []byte("crash"), 0o644); err != nil {
			t.Fatal(err)
		}
		mod := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(crashDir, fatalTempName), []byte("fatal"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(crashDir, "other.log"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := cleanupReports()
	if len(result.errs) > 0 {
		t.Fatalf("cleanup errors = %v", result.errs)
	}
	if len(result.removed) != 2 {
		t.Fatalf("removed = %v, want 2 files", result.removed)
	}
	entries, err := os.ReadDir(crashDir)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if entry.Name() == "other.log" || entry.Name() == fatalTempName {
			continue
		}
		count++
	}
	if count != defaultMaxReports {
		t.Fatalf("crash logs = %d, want %d", count, defaultMaxReports)
	}
}

func TestPromoteFatal(t *testing.T) {
	dir := setupTest(t)
	crashDir := filepath.Join(dir, crashDirName)
	if err := os.MkdirAll(crashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(crashDir, fatalTempName)
	if err := os.WriteFile(temp, []byte("fatal"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 15, 12, 0, 0, 0, time.Local)
	if err := os.Chtimes(temp, at, at); err != nil {
		t.Fatal(err)
	}

	promoteFatal(crashDir)

	if _, err := os.Stat(temp); !os.IsNotExist(err) {
		t.Fatalf("fatal temp still exists: %v", err)
	}
	path := filepath.Join(crashDir, reportPrefix+at.Format(reportTimeLayout)+".log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fatal" {
		t.Fatalf("promoted data = %q", data)
	}
}
