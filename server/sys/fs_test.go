package sys

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
)

func withDownloadPath(t *testing.T, path string) {
	t.Helper()

	cfg := config.Instance()
	previous := cfg.Paths.DownloadPath
	t.Cleanup(func() { cfg.Paths.DownloadPath = previous })

	cfg.Paths.DownloadPath = path
}

func TestFreeSpaceReturnsAValue(t *testing.T) {
	dir := t.TempDir()
	withDownloadPath(t, dir)

	free, err := FreeSpace()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if free == 0 {
		t.Fatal("expected a non zero free space for a real directory")
	}
}

// regression: the statfs error used to be discarded, so a missing download path
// silently produced a bogus value (shown in the UI as an absurd free space)
func TestFreeSpaceReportsMissingPath(t *testing.T) {
	withDownloadPath(t, filepath.Join(os.TempDir(), "does-not-exist-ytdlp-webui"))

	if _, err := FreeSpace(); err == nil {
		t.Fatal("expected an error for a non existent download path")
	}
}
