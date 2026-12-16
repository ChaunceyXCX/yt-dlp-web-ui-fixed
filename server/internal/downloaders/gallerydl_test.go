package downloaders

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
)

// withGalleryDlEnv points the downloader at a stub binary and an isolated
// download/database directory.
func withGalleryDlEnv(t *testing.T, stub string) (downloadRoot string) {
	t.Helper()

	cfg := config.Instance()
	previous := cfg.Paths
	previousGallery := cfg.GalleryDl
	t.Cleanup(func() {
		cfg.Paths = previous
		cfg.GalleryDl = previousGallery
	})

	downloadRoot = t.TempDir()
	cfg.Paths = config.PathsConfig{
		DownloadPath:      downloadRoot,
		LocalDatabasePath: t.TempDir(), // no cookies file in there
		GalleryDlPath:     stub,
	}
	cfg.GalleryDl = config.GalleryDlConfig{SleepRequest: "1-2"}

	return downloadRoot
}

func writeStub(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "gallery-dl")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("cannot write the stub: %v", err)
	}

	return path
}

func TestGalleryDlArgsSanitizer(t *testing.T) {
	got, err := galleryDlArgsSanitizer([]string{"--range", "1-10", "--write-metadata", "--sleep-request=3"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "--range|1-10|--write-metadata|--sleep-request=3"
	if strings.Join(got, "|") != want {
		t.Fatalf("got %v, want %s", got, want)
	}

	denied := [][]string{
		{"--exec", "rm -rf /"},
		{"--postprocessor", "exec"},
		{"-o", "postprocessor=exec"},
		{"--dest", "/etc"},
		{"--archive", "/tmp/archive.txt"},
		{"--totally-unknown"},
		{"stray-positional"},
		{"--range"},
	}

	for _, params := range denied {
		if _, err := galleryDlArgsSanitizer(params); err == nil {
			t.Errorf("%v should be rejected", params)
		}
	}
}

func TestGalleryDlDownloaderRunsStub(t *testing.T) {
	stub := writeStub(t, `
dest=""
prev=""
for a in "$@"; do
  if [ "$prev" = "--dest" ]; then dest="$a"; fi
  prev="$a"
done
printf '%s\n' "$@" > "$(dirname "$0")/args.txt"
mkdir -p "$dest"
echo one > "$dest/one.jpg"
echo two > "$dest/two.jpg"
echo "$dest/one.jpg"
echo "$dest/two.jpg"
exit 0
`)

	root := withGalleryDlEnv(t, stub)

	d := NewGalleryDlDownload("https://www.instagram.com/hannazuki22/", nil).(*GalleryDlDownloader)
	d.SetOutput(internal.DownloadOutput{Path: root})

	if err := d.Start(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if d.Files() != 2 {
		t.Fatalf("files = %d, want 2", d.Files())
	}

	snap := d.Status()
	if snap.DownloaderName != DownloaderNameGalleryDl {
		t.Fatalf("downloader_name = %q", snap.DownloaderName)
	}
	if snap.Progress.Status != internal.StatusCompleted {
		t.Fatalf("status = %d, want completed", snap.Progress.Status)
	}
	if !strings.HasSuffix(snap.Output.SavedFilePath, "two.jpg") {
		t.Fatalf("savedFilePath = %q", snap.Output.SavedFilePath)
	}
	if snap.URL != "https://www.instagram.com/hannazuki22/" {
		t.Fatalf("url = %q", snap.URL)
	}

	// the destination and the rate limit default must reach the binary
	args, err := os.ReadFile(filepath.Join(filepath.Dir(stub), "args.txt"))
	if err != nil {
		t.Fatalf("cannot read the captured args: %v", err)
	}
	if !strings.Contains(string(args), "--dest\n"+root) {
		t.Fatalf("--dest not passed correctly:\n%s", args)
	}
	if !strings.Contains(string(args), "--sleep-request\n1-2") {
		t.Fatalf("--sleep-request default not applied:\n%s", args)
	}
	if !strings.Contains(string(args), "https://www.instagram.com/hannazuki22/") {
		t.Fatalf("url not passed:\n%s", args)
	}
}

func TestGalleryDlDownloaderReportsError(t *testing.T) {
	stub := writeStub(t, `
echo "[instagram][error] HTTP redirect to login page (https://www.instagram.com/accounts/login/)" >&2
exit 1
`)

	withGalleryDlEnv(t, stub)

	d := NewGalleryDlDownload("https://www.instagram.com/hannazuki22/", nil).(*GalleryDlDownloader)

	err := d.Start()
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(d.LastError(), "redirect to login page") {
		t.Fatalf("last error = %q", d.LastError())
	}

	if d.Status().Progress.Status != internal.StatusErrored {
		t.Fatalf("status = %d, want errored", d.Status().Progress.Status)
	}
}

func TestGalleryDlRejectsPathEscapeAndBadArgs(t *testing.T) {
	stub := writeStub(t, "exit 0\n")
	root := withGalleryDlEnv(t, stub)

	d := NewGalleryDlDownload("https://example.com/x", nil).(*GalleryDlDownloader)
	d.SetOutput(internal.DownloadOutput{Path: filepath.Join(root, "..", "..", "etc")})

	if err := d.Start(); err == nil {
		t.Fatal("expected the path escape to be rejected")
	}

	bad := NewGalleryDlDownload("https://example.com/x", []string{"--exec", "rm -rf /"}).(*GalleryDlDownloader)
	if err := bad.Start(); err == nil {
		t.Fatal("expected --exec to be rejected")
	}

	missing := NewGalleryDlDownload("https://example.com/x", nil).(*GalleryDlDownloader)
	config.Instance().Paths.GalleryDlPath = filepath.Join(t.TempDir(), "does-not-exist")
	if err := missing.Start(); err == nil {
		t.Fatal("expected a missing binary to be reported")
	}
	if !strings.Contains(missing.LastError(), "failed to start gallery-dl") {
		t.Fatalf("last error = %q", missing.LastError())
	}
}

func TestPrefersGalleryDl(t *testing.T) {
	cases := map[string]bool{
		"https://www.instagram.com/hannazuki22/":       true,
		"https://instagram.com/hannazuki22":            true,
		"https://www.instagram.com/hannazuki22/reels/": true,
		"https://www.instagram.com/accounts/login/":    true,
		"https://www.instagram.com/p/DT54Z_AiRBu/":     false,
		"https://www.instagram.com/reel/Dg05QRLTfgp/":  false,
		"https://www.instagram.com/stories/someone/":   false,
		"https://www.instagram.com/explore/tags/cats/": false,
		"https://www.youtube.com/watch?v=abc":          false,
		"not a url":                                    false,
	}

	for url, want := range cases {
		if got := PrefersGalleryDl(url); got != want {
			t.Errorf("PrefersGalleryDl(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestNewForRequest(t *testing.T) {
	auto := NewForRequest("https://www.youtube.com/watch?v=abc", nil, "")
	g, ok := auto.(*GenericDownloader)
	if !ok || !g.Auto {
		t.Fatalf("auto mode on a normal url must return an auto generic downloader, got %T", auto)
	}

	// yt-dlp arguments must not be forwarded to gallery-dl by an automatic route
	profile := NewForRequest(
		"https://www.instagram.com/hannazuki22/",
		[]string{"--no-mtime", "--write-thumbnail"},
		"auto",
	)
	gd, ok := profile.(*GalleryDlDownloader)
	if !ok {
		t.Fatalf("an Instagram profile must go to gallery-dl, got %T", profile)
	}
	if len(gd.Params) != 0 {
		t.Fatalf("auto routing must drop the yt-dlp arguments, got %v", gd.Params)
	}

	forced := NewForRequest("https://www.instagram.com/hannazuki22/", nil, "yt-dlp")
	if _, ok := forced.(*GenericDownloader); !ok {
		t.Fatalf("explicit yt-dlp must be honoured, got %T", forced)
	}

	gallery := NewForRequest("https://www.youtube.com/watch?v=abc", nil, "gallery-dl")
	if _, ok := gallery.(*GalleryDlDownloader); !ok {
		t.Fatalf("explicit gallery-dl must be honoured, got %T", gallery)
	}
}

func TestShouldFallbackToGalleryDl(t *testing.T) {
	if !ShouldFallbackToGalleryDl("ERROR: Unsupported URL: https://www.instagram.com/x/reels/", "") {
		t.Fatal("Unsupported URL must trigger the fallback")
	}
	if !ShouldFallbackToGalleryDl("ERROR: [Instagram] DT3VqbHCdAr: No video formats found!", "") {
		t.Fatal("No video formats found must trigger the fallback")
	}
	if !ShouldFallbackToGalleryDl("ERROR: [instagram:user] x: Unable to extract data", "") {
		t.Fatal("Unable to extract data must trigger the fallback")
	}

	// a task that already wrote a file must never be retried
	if ShouldFallbackToGalleryDl("ERROR: Unsupported URL", "/downloads/video.mp4") {
		t.Fatal("a task with a saved file must not be retried")
	}

	if ShouldFallbackToGalleryDl("ERROR: HTTP Error 429: Too Many Requests", "") {
		t.Fatal("a rate limit must not trigger the fallback")
	}
}

func TestGenericAutoFlagAndNote(t *testing.T) {
	g := NewGenericDownload("https://example.com/v", nil).(*GenericDownloader)

	g.setLastError("ERROR: Unsupported URL")
	g.AppendErrorNote("已自动改用 gallery-dl 重新排队")

	if !strings.Contains(g.LastError(), "gallery-dl") {
		t.Fatalf("note not appended: %q", g.LastError())
	}

	if g.SavedFilePath() != "" {
		t.Fatalf("unexpected saved file path: %q", g.SavedFilePath())
	}
}

// every early failure must leave a readable message in the task list, otherwise
// the UI can only show a generic "check the logs" sentence
func TestGalleryDlFailureAlwaysHasAMessage(t *testing.T) {
	stub := writeStub(t, "exit 0\n")
	root := withGalleryDlEnv(t, stub)

	cases := []struct {
		name   string
		params []string
		path   string
	}{
		{name: "rejected arguments", params: []string{"--no-mtime"}},
		{name: "path escape", path: filepath.Join(root, "..", "..", "etc")},
	}

	for _, tc := range cases {
		d := NewGalleryDlDownload("https://www.instagram.com/hannazuki22/", tc.params).(*GalleryDlDownloader)
		if tc.path != "" {
			d.SetOutput(internal.DownloadOutput{Path: tc.path})
		}

		if err := d.Start(); err == nil {
			t.Fatalf("%s: expected an error", tc.name)
		}

		if strings.TrimSpace(d.LastError()) == "" {
			t.Fatalf("%s: the failure must be reported in LastError()", tc.name)
		}

		if d.Status().Error == "" {
			t.Fatalf("%s: the snapshot must carry the error", tc.name)
		}
	}
}

func TestGenericFailureAlwaysHasAMessage(t *testing.T) {
	cfg := config.Instance()
	previous := cfg.Paths
	t.Cleanup(func() { cfg.Paths = previous })
	cfg.Paths = config.PathsConfig{DownloadPath: t.TempDir(), DownloaderPath: "/bin/echo"}

	d := NewGenericDownload("https://example.com/v", []string{"--exec", "rm -rf /"}).(*GenericDownloader)

	if err := d.Start(); err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(d.LastError(), "not allowed") {
		t.Fatalf("last error = %q", d.LastError())
	}

	if d.Status().Error == "" {
		t.Fatal("the snapshot must carry the error")
	}
}
