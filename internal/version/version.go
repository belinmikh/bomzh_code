// Package version holds the application version string.
package version

// Version is shown in the TUI header. It is a var so release builds can
// override it with -ldflags "-X bomzh-kod/internal/version.Version=...".
var Version = "0.5.0"
