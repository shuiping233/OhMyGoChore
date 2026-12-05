package crash

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/shuiping233/ohmygochore/i18n"
)

const (
	defaultMaxReports = 10
	crashDirName      = "crash"
	reportPrefix      = "crash_"
	reportTimeLayout  = "2006-01-02_15-04-05"
	fatalTempName     = "fatal.tmp"

	reasonMaxRunes  = 240
	reasonHeadRunes = 160
	reasonTailRunes = 60
	cleanupTimeout  = 3 * time.Second
	dialogTimeout   = 5 * time.Minute
)

var (
	exitProcess = os.Exit
	now         = time.Now
)

func defaultLogDir() (string, error) {
	return os.TempDir(), nil
}

func defaultShowDialog(reason, reportPath string) {
	fmt.Fprintf(os.Stderr, "crash: %s\nreport: %s\n", reason, reportPath)
}

func reportDir() string {
	dir, err := logDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, crashDirName)
}

func handle(name string, v any, stack []byte, show, mainThread bool) {
	if !pending.CompareAndSwap(false, true) {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "crash handler failed: %v\n", r)
		}
		exitProcess(1)
	}()
	report(name, v, stack, show, mainThread)
}

func report(name string, v any, stack []byte, show, mainThread bool) {
	reason := reasonText(v)
	path, err := writeReport(name, reason, stack)
	if err != nil {
		fmt.Fprintf(os.Stderr, "write crash report: %v\n", err)
	}
	cleaned := runCleanup(mainThread)
	if cleaned && show && !quitting.Load() {
		showWithWatchdog(reason, path, mainThread)
	}
}

func runCleanup(mainThread bool) bool {
	cleanupMu.RLock()
	fn := cleanupFn
	cleanupMu.RUnlock()
	if fn == nil {
		return true
	}
	if mainThread {
		timer := time.AfterFunc(cleanupTimeout, func() { os.Exit(1) })
		defer timer.Stop()
		callCleanup(fn)
		return true
	}

	done := make(chan struct{})
	ran := false
	go func() {
		defer close(done)
		runOnMain(func() {
			ran = true
			callCleanup(fn)
		})
	}()
	select {
	case <-done:
		if !ran {
			fmt.Fprintln(os.Stderr, "crash cleanup skipped: main loop unavailable")
		}
		return ran
	case <-time.After(cleanupTimeout):
		fmt.Fprintln(os.Stderr, "crash cleanup timed out")
		return false
	}
}

func callCleanup(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "crash cleanup failed: %v\n", r)
		}
	}()
	fn()
}

func showWithWatchdog(reason, path string, mainThread bool) {
	if mainThread {
		showDialog(reason, path)
		return
	}
	timer := time.AfterFunc(dialogTimeout, func() { os.Exit(1) })
	defer timer.Stop()
	showDialog(reason, path)
}

func writeReport(name, reason string, stack []byte) (string, error) {
	dir := reportDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	at := now()
	base := reportPrefix + at.Format(reportTimeLayout)
	file, path, err := createReportFile(dir, base)
	if err != nil {
		return path, err
	}

	kind := "panic"
	if stack == nil {
		kind = "error"
	}
	_, writeErr := fmt.Fprintf(file, "\n[%s] %s %s version=%s\n%s\n", formatDateTime(at), kind, name, version, reason)
	if writeErr == nil && len(stack) > 0 {
		_, writeErr = fmt.Fprintf(file, "%s\n", stack)
	}
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if closeErr := file.Close(); writeErr == nil {
		writeErr = closeErr
	}
	return path, writeErr
}

func createReportFile(dir, base string) (*os.File, string, error) {
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		path := filepath.Join(dir, name+".log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return file, path, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, path, err
		}
	}
}

// InstallFatalOutput 把未处理 panic / fatal runtime 输出写到 <logs>/crash/fatal.tmp。
// 它在 Init 之后调用，会先提升上次的 fatal 文件并清理旧报告；正常退出不会产生内容。
func InstallFatalOutput() {
	dir := reportDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "crash: create fatal dir: %v\n", err)
		return
	}
	promoteFatal(dir)
	result := cleanupReports()
	for _, err := range result.errs {
		fmt.Fprintf(os.Stderr, "crash: report cleanup: %v\n", err)
	}
	path := filepath.Join(dir, fatalTempName)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "crash: open fatal output: %v\n", err)
		return
	}
	setErr := debug.SetCrashOutput(file, debug.CrashOptions{})
	closeErr := file.Close()
	if setErr != nil {
		fmt.Fprintf(os.Stderr, "crash: install fatal output: %v\n", setErr)
		return
	}
	if closeErr != nil {
		fmt.Fprintf(os.Stderr, "crash: close fatal output: %v\n", closeErr)
	}
}

func promoteFatal(dir string) {
	path := filepath.Join(dir, fatalTempName)
	info, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "crash: stat fatal output: %v\n", err)
		}
		return
	}
	if info.Size() == 0 {
		if err := os.Remove(path); err != nil {
			fmt.Fprintf(os.Stderr, "crash: remove empty fatal output: %v\n", err)
		}
		return
	}
	base := reportPrefix + info.ModTime().Format(reportTimeLayout)
	target := uniqueReportPath(dir, base)
	if err := os.Rename(path, target); err != nil {
		fmt.Fprintf(os.Stderr, "crash: promote fatal output: %v\n", err)
	}
}

func uniqueReportPath(dir, base string) string {
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		path := filepath.Join(dir, name+".log")
		if _, err := os.Stat(path); err != nil {
			return path
		}
	}
}

type reportFile struct {
	path string
	name string
	mod  time.Time
}

type cleanupResult struct {
	removed []string
	errs    []error
}

func cleanupReports() cleanupResult {
	result := cleanupResult{}
	dir := reportDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			result.errs = append(result.errs, err)
		}
		return result
	}

	files := make([]reportFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, reportPrefix) || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			result.errs = append(result.errs, err)
			continue
		}
		files = append(files, reportFile{
			path: filepath.Join(dir, name),
			name: name,
			mod:  info.ModTime(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].mod.Equal(files[j].mod) {
			return files[i].name > files[j].name
		}
		return files[i].mod.After(files[j].mod)
	})
	if len(files) <= maxReports {
		return result
	}
	for _, file := range files[maxReports:] {
		if err := os.Remove(file.path); err != nil {
			result.errs = append(result.errs, err)
			continue
		}
		result.removed = append(result.removed, file.path)
	}
	return result
}

func reasonText(v any) string {
	text := ""
	func() {
		defer func() {
			if recover() != nil {
				text = fmt.Sprintf("%T", v)
			}
		}()
		switch value := v.(type) {
		case nil:
			text = i18n.CrashUnknownReason()
		case error:
			text = value.Error()
		case string:
			text = value
		default:
			text = fmt.Sprint(value)
		}
	}()
	return normalizeReason(text)
}

func normalizeReason(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\t", " ")
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return i18n.CrashUnknownReason()
	}
	runes := []rune(text)
	if len(runes) <= reasonMaxRunes {
		return text
	}
	return string(runes[:reasonHeadRunes]) + " … " + string(runes[len(runes)-reasonTailRunes:])
}

func formatDateTime(at time.Time) string {
	return at.Format("2006-01-02 15:04:05") + " " + formatUTCOffset(at)
}

func formatUTCOffset(at time.Time) string {
	_, offset := at.Zone()
	if offset == 0 {
		return "UTC"
	}
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	hours := offset / 3600
	minutes := (offset % 3600) / 60
	if minutes == 0 {
		return fmt.Sprintf("GMT%s%d", sign, hours)
	}
	return fmt.Sprintf("GMT%s%d:%02d", sign, hours, minutes)
}
