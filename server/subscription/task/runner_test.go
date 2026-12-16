package task

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
)

func withLocalDB(t *testing.T, dir string) {
	t.Helper()

	cfg := config.Instance()
	previous := cfg.Paths
	t.Cleanup(func() { cfg.Paths = previous })

	cfg.Paths.LocalDatabasePath = dir
}

func TestSubscriptionArchivePathCreatesPerSubscriptionFile(t *testing.T) {
	dir := t.TempDir()
	withLocalDB(t, dir)

	path, err := subscriptionArchivePath("sub-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if path != filepath.Join(dir, "subscriptions", "sub-123.archive") {
		t.Fatalf("path = %q", path)
	}

	info, err := os.Stat(filepath.Join(dir, "subscriptions"))
	if err != nil || !info.IsDir() {
		t.Fatalf("the subscriptions directory was not created: %v", err)
	}

	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("directory permissions = %o, want 700", perm)
	}

	other, err := subscriptionArchivePath("sub-456")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if other == path {
		t.Fatal("each subscription must get its own archive")
	}
}

func TestSubscriptionArchivePathFallsBackToCwd(t *testing.T) {
	withLocalDB(t, "")

	path, err := subscriptionArchivePath("sub-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if filepath.Base(filepath.Dir(path)) != "subscriptions" {
		t.Fatalf("unexpected path %q", path)
	}

	os.RemoveAll(filepath.Dir(path))
}
