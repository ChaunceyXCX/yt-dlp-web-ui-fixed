package downloaders

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
)

// CookiesFileName is the name of the Netscape formatted cookies file uploaded
// through the UI.
const CookiesFileName = "cookies.txt"

// CookiesFilePath returns the absolute path of the cookies file.
//
// It is stored next to the local database so that it ends up in the persisted
// volume (usually /config) instead of the container writable layer: cookies are
// credentials and must survive a container restart.
func CookiesFilePath() string {
	dir := config.Instance().Paths.LocalDatabasePath
	if dir == "" {
		if wd, err := os.Getwd(); err == nil {
			dir = wd
		} else {
			dir = "."
		}
	}

	path := filepath.Join(dir, CookiesFileName)
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}

	return path
}

// storedCookiesFile reports whether a non empty cookies file exists.
func storedCookiesFile() (string, bool) {
	path := CookiesFilePath()

	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return "", false
	}

	return path, true
}

// hasCookiesParam reports whether the user already selected a cookies file
// through the CLI arguments, in which case the stored one is not injected.
func hasCookiesParam(params []string) bool {
	for _, p := range params {
		if p == "--cookies" || strings.HasPrefix(p, "--cookies=") {
			return true
		}
	}

	return false
}
