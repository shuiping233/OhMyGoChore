package i18n

import (
	"testing"

	mygoi18n "github.com/egoist/mygo/i18n"
)

func TestCatalogMessages(t *testing.T) {
	if got := catalog.Namespace(); got != "ohmygochore" {
		t.Errorf("namespace = %q", got)
	}
	if got := catalog.Source(); got != "zh-Hans" {
		t.Errorf("source = %q", got)
	}
	if got := catalog.Format("zh-Hans", "crashTitle", map[string]any{"app": "Demo"}); got != "Demo 遇到问题" {
		t.Errorf("zh-Hans title = %q", got)
	}
	if got := catalog.Format("en", "crashTitle", map[string]any{"app": "Demo"}); got != "Demo ran into a problem" {
		t.Errorf("en title = %q", got)
	}
	if got := catalog.Format("en", "crashDetail", map[string]any{"version": "1.0.0", "reason": "boom", "path": "report.log"}); got != "Version: 1.0.0\nCause: boom\nReport: report.log" {
		t.Errorf("en detail = %q", got)
	}
}

func TestLocale(t *testing.T) {
	mygoi18n.SetLocaleFunc(func() string { return "en" })
	t.Cleanup(func() { mygoi18n.SetLocaleFunc(nil) })
	if got := CrashExit(); got != "Quit" {
		t.Errorf("CrashExit = %q", got)
	}
	if got := CrashUnknownReason(); got != "Unknown error" {
		t.Errorf("CrashUnknownReason = %q", got)
	}
}
