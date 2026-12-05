package i18n

import (
	"embed"

	mygoi18n "github.com/egoist/mygo/i18n"
)

//go:embed *.json
var files embed.FS

var catalog *mygoi18n.Catalog

func init() {
	var err error
	catalog, err = mygoi18n.NewLibraryCatalog(files, "zh-Hans", "ohmygochore")
	if err != nil {
		panic(err)
	}
}

// T returns the message of key in the app's language.
func T(key string) string {
	return catalog.Format(mygoi18n.Locale(), key, nil)
}

// TF returns the message of key with args in the app's language.
func TF(key string, args map[string]any) string {
	return catalog.Format(mygoi18n.Locale(), key, args)
}

// CrashTitle returns the crash dialog title for app.
func CrashTitle(app string) string {
	return TF("crashTitle", map[string]any{"app": app})
}

// CrashMessage returns the crash dialog body.
func CrashMessage() string {
	return T("crashMessage")
}

// CrashDetail returns the crash dialog detail for version, reason and path.
func CrashDetail(version, reason, path string) string {
	return TF("crashDetail", map[string]any{"version": version, "reason": reason, "path": path})
}

// CrashExit returns the crash dialog exit button label.
func CrashExit() string {
	return T("crashExit")
}

// CrashUnknownReason returns the fallback crash reason.
func CrashUnknownReason() string {
	return T("crashUnknownReason")
}
