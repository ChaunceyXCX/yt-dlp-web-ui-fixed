package filebrowser

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveInRoot(t *testing.T) {
	ok := map[string]string{
		"":                          "/data/downloads", // empty = the root itself
		"instagram":                 "/data/downloads/instagram",
		"sub/dir":                   "/data/downloads/sub/dir",
		"/data/downloads/instagram": "/data/downloads/instagram", // absolute, under the root
		"/data/downloads":           "/data/downloads",
		"./instagram":               "/data/downloads/instagram",
	}

	for sub, want := range ok {
		got, err := resolveInRoot("/data/downloads", sub)
		if err != nil {
			t.Errorf("resolveInRoot(%q) unexpected error: %v", sub, err)
			continue
		}
		if got != want {
			t.Errorf("resolveInRoot(%q) = %q, want %q", sub, got, want)
		}
	}

	bad := []string{
		"../../etc",                  // relative traversal
		"/etc/passwd",                // absolute outside the root
		"/data/downloads/../secrets", // traversal after joining
		"/data/downloads-evil/file",  // sibling directory (used to pass the old substring check!)
	}

	for _, sub := range bad {
		if got, err := resolveInRoot("/data/downloads", sub); err == nil {
			t.Errorf("resolveInRoot(%q) = %q, want an error", sub, got)
		}
	}
}

// the doubled path from the bug report is contained inside the root (it can
// only yield a "no such file" error, never an escape): the real fix is that the
// frontend no longer produces it. The correct form keeps working.
func TestResolveInRootHandlesDoubledPathSafely(t *testing.T) {
	root := "/tmp/docs-home/ytdlp-webui/downloads"

	// contained: resolves to a (non existing) path inside the root
	got, err := resolveInRoot(root, root+"/docs-home/ytdlp-webui/downloads/instagram")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(got, root+"/") {
		t.Fatalf("resolved %q escapes the root", got)
	}

	// the correct absolute form of the same folder keeps working
	got, err = resolveInRoot(root, root+"/instagram")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := filepath.Join(root, "instagram"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveInRootUnconfigured(t *testing.T) {
	if _, err := resolveInRoot("", "instagram"); err == nil {
		t.Fatal("an unconfigured download path must be rejected")
	}
}
