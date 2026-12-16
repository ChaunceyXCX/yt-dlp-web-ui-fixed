package downloaders

import (
	"encoding/json"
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

	// the stub writes its "downloads" here and prints their paths on stdout,
	// which is what the real gallery-dl does
	stubOut := t.TempDir()
	t.Setenv("STUB_OUT", stubOut)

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
printf '%s\n' "$@" > "$(dirname "$0")/args.txt"
prev=""
for a in "$@"; do
  if [ "$prev" = "-c" ]; then cp "$a" "$(dirname "$0")/config.json"; fi
  prev="$a"
done
mkdir -p "$STUB_OUT"
echo one > "$STUB_OUT/one.jpg"
echo two > "$STUB_OUT/two.jpg"
echo "$STUB_OUT/one.jpg"
echo "$STUB_OUT/two.jpg"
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

	// the layout is pinned through a config file (no --dest), and the rate
	// limit default must reach the binary
	args, err := os.ReadFile(filepath.Join(filepath.Dir(stub), "args.txt"))
	if err != nil {
		t.Fatalf("cannot read the captured args: %v", err)
	}
	if !strings.Contains(string(args), "--sleep-request\n1-2") {
		t.Fatalf("--sleep-request default not applied:\n%s", args)
	}
	if !strings.Contains(string(args), "https://www.instagram.com/hannazuki22/") {
		t.Fatalf("url not passed:\n%s", args)
	}

	conf := readGalleryDlConfig(t, filepath.Join(filepath.Dir(stub), "config.json"))

	if conf.BaseDirectory != root {
		t.Fatalf("base-directory = %q, want %q", conf.BaseDirectory, root)
	}
	if got := strings.Join(conf.Directory, "/"); got != "" {
		t.Fatalf("directory = %q, want none (default template has no subdir)", got)
	}
	if conf.Filename != "{title|description}.{extension}" {
		t.Fatalf("filename = %q", conf.Filename)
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

	// --exec has no gallery-dl counterpart: the translator drops it (flag and
	// value), so it can never reach the binary
	bad := NewGalleryDlDownload("https://example.com/x", []string{"--exec", "rm -rf /"}).(*GalleryDlDownloader)
	if err := bad.Start(); err != nil {
		t.Fatalf("unknown options must be dropped, not rejected: %v", err)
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

	// yt-dlp arguments survive the automatic route: the downloader translates
	// them (--write-info-json -> --write-metadata, unknown ones are dropped)
	profile := NewForRequest(
		"https://www.instagram.com/hannazuki22/",
		[]string{"--no-mtime", "--write-thumbnail"},
		"auto",
	)
	if _, ok := profile.(*GalleryDlDownloader); !ok {
		t.Fatalf("an Instagram profile must go to gallery-dl, got %T", profile)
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

func TestTranslateOutputTemplate(t *testing.T) {
	// the default template from the UI must map to gallery-dl fields
	got := translateOutputTemplate("%(uploader|PostUrl)s/%(id)s-%(fulltitle,title)s.%(ext)s")
	// "fulltitle,title" becomes a gallery-dl alternative: an Instagram post has
	// no title, only a description (the caption)
	want := "{username}/{post_shortcode}-{title|description}.{extension}"

	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	if translateOutputTemplate("%(totally_unknown)s") != "" {
		t.Fatal("unmapped field groups must be dropped")
	}

	// yt-dlp format specs (".30s") are not supported and stay verbatim
	if got := translateOutputTemplate("%(epoch)s-%(title).30s"); got != "{date}-%(title).30s" {
		t.Fatalf("got %q", got)
	}

	if got := translateOutputTemplate("%(id)s.%(ext)s"); got != "{post_shortcode}.{extension}" {
		t.Fatalf("got %q", got)
	}
}

func TestTranslateYtDlpArgs(t *testing.T) {
	// the default template arguments
	out, dropped := translateYtDlpArgs([]string{
		"--no-mtime", "--write-info-json", "--write-thumbnail",
		"--convert-thumbnails", "png",
	})

	if strings.Join(out, "|") != "--write-metadata" {
		t.Fatalf("out = %v", out)
	}
	if len(dropped) != 4 { // --no-mtime --write-thumbnail --convert-thumbnails png
		t.Fatalf("dropped = %v", dropped)
	}
}

func TestTranslateYtDlpArgsKeepsSharedOptions(t *testing.T) {
	out, _ := translateYtDlpArgs([]string{"--sleep-request", "8", "--proxy", "http://p:1", "--range", "1-10", "--write-metadata"})

	if strings.Join(out, "|") != "--sleep-request|8|--proxy|http://p:1|--range|1-10|--write-metadata" {
		t.Fatalf("out = %v", out)
	}
}

func TestTranslateYtDlpArgsDropsUnknownWithValue(t *testing.T) {
	out, dropped := translateYtDlpArgs([]string{"-f", "bv+ba", "--totally-unknown", "--no-mtime"})

	if len(out) != 0 {
		t.Fatalf("out = %v", out)
	}
	if strings.Join(dropped, "|") != "-f|bv+ba|--totally-unknown|--no-mtime" {
		t.Fatalf("dropped = %v", dropped)
	}
}

// the whole prepare pipeline must accept the default template arguments that
// used to fail the gallery-dl whitelist ("param --no-mtime not allowed")
func TestGalleryDlPrepareArgsAcceptsDefaultTemplate(t *testing.T) {
	out, dropped, err := galleryDlPrepareArgs([]string{
		"--no-mtime", "--write-info-json", "--write-thumbnail",
		"--convert-thumbnails", "png",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(out, "|") != "--write-metadata" {
		t.Fatalf("out = %v", out)
	}
	if len(dropped) == 0 {
		t.Fatal("expected dropped arguments to be reported")
	}
}

func TestGalleryDlPrepareArgsDropsDangerous(t *testing.T) {
	// --exec has no gallery-dl counterpart and is dropped together with its
	// value: it can never reach the binary
	out, dropped, err := galleryDlPrepareArgs([]string{"--exec", "rm -rf /"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("out = %v", out)
	}
	if strings.Join(dropped, "|") != "--exec|rm -rf /" {
		t.Fatalf("dropped = %v", dropped)
	}
}

func TestGalleryDlDownloaderAppliesFilenameTemplate(t *testing.T) {
	stub := writeStub(t, `
printf '%s\n' "$@" > "$(dirname "$0")/args.txt"
prev=""
for a in "$@"; do
  if [ "$prev" = "-c" ]; then cp "$a" "$(dirname "$0")/config.json"; fi
  prev="$a"
done
exit 0
`)
	root := withGalleryDlEnv(t, stub)

	d := NewGalleryDlDownload("https://www.instagram.com/hannazuki22/", []string{"--no-mtime", "--write-info-json"}).(*GalleryDlDownloader)
	d.SetOutput(internal.DownloadOutput{
		Path:     root,
		Filename: "%(uploader|PostUrl)s/%(id)s-%(fulltitle,title)s.%(ext)s",
	})

	if err := d.Start(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	args, err := os.ReadFile(filepath.Join(filepath.Dir(stub), "args.txt"))
	if err != nil {
		t.Fatalf("cannot read captured args: %v", err)
	}
	// --no-mtime is dropped, --write-info-json becomes --write-metadata
	if strings.Contains(string(args), "--no-mtime") || !strings.Contains(string(args), "--write-metadata") {
		t.Fatalf("argument translation missing, args:\n%s", args)
	}

	conf := readGalleryDlConfig(t, filepath.Join(filepath.Dir(stub), "config.json"))

	// the template's directory part becomes extractor.directory, the file part
	// becomes extractor.filename: same layout as yt-dlp's -o
	if got := strings.Join(conf.Directory, "/"); got != "{username}" {
		t.Fatalf("directory = %q, want {username}", got)
	}
	if conf.Filename != "{post_shortcode}-{title|description}.{extension}" {
		t.Fatalf("filename = %q", conf.Filename)
	}
	if conf.BaseDirectory != root {
		t.Fatalf("base-directory = %q, want %q", conf.BaseDirectory, root)
	}
}

// helpers to read the config generated for gallery-dl
type galleryDlConfig struct {
	BaseDirectory string   `json:"base-directory"`
	Directory     []string `json:"directory"`
	Filename      string   `json:"filename"`
	Extractor     struct {
		Directory []string `json:"directory"`
		Filename  string   `json:"filename"`
	} `json:"extractor"`
}

func configPathFromArgs(t *testing.T, args string) string {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(args), "\n")
	for i, l := range lines {
		if l == "-c" && i+1 < len(lines) {
			return lines[i+1]
		}
	}

	t.Fatalf("no -c config in the arguments:\n%s", args)
	return ""
}

func readGalleryDlConfig(t *testing.T, path string) galleryDlConfig {
	t.Helper()

	var conf galleryDlConfig
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read the generated config %q: %v", path, err)
	}
	if err := json.Unmarshal(raw, &conf); err != nil {
		t.Fatalf("cannot parse the generated config: %v", err)
	}

	if len(conf.Extractor.Directory) > 0 {
		conf.Directory = conf.Extractor.Directory
	}
	if conf.Extractor.Filename != "" {
		conf.Filename = conf.Extractor.Filename
	}

	return conf
}
