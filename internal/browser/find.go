package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

// FindChromium looks for Chromium or Chrome in the usual places. It returns "" if there is none.
func FindChromium() string {
	// Debian's package. The program in /usr/bin is a script around it.
	const debian = "/usr/lib/chromium/chromium-headless-shell"
	if _, err := os.Stat(debian); err == nil {
		return debian
	}
	for _, name := range []string{"chromium-headless-shell", "chrome-headless-shell", "chromium", "chromium-browser", "google-chrome-stable", "google-chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	home, _ := os.UserHomeDir()
	for _, pattern := range []string{
		filepath.Join(home, "Library/Caches/ms-playwright/chromium_headless_shell-*/*/*headless*shell"),
		filepath.Join(home, ".cache/ms-playwright/chromium_headless_shell-*/*/*headless*shell"),
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	} {
		if found, _ := filepath.Glob(pattern); len(found) > 0 {
			return slices.Max(found)
		}
	}
	return ""
}
