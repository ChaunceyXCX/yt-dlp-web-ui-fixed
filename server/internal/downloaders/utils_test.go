package downloaders

import (
	"strings"
	"testing"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
)

func TestArgsSanitizerDropsQuoteOnlyTokens(t *testing.T) {
	// regression: a `-o "template"` argument used to leak the two quote
	// characters as a standalone token, which yt-dlp interpreted as an extra
	// (invalid) URL and turned the whole download into a failure.
	params := []string{"--no-mtime", `""`, `''`, "-f", "bv"}

	got, err := argsSanitizer(params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"--no-mtime", "-f", "bv"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestArgsSanitizerDropsShellFragments(t *testing.T) {
	params := []string{"${EVIL}", "a && b", "`id`", "ok", "value"}

	got, err := argsSanitizer(params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 2 || got[0] != "ok" || got[1] != "value" {
		t.Fatalf("unexpected result: %v", got)
	}
}

func TestArgsSanitizerAllowsWhitelistedFlags(t *testing.T) {
	params := []string{
		"--no-mtime",
		"--write-info-json",
		"--write-thumbnail",
		"--convert-thumbnails", "png",
		"--cookies=/config/cookies.txt",
		"-f", "bv*+ba",
	}

	if _, err := argsSanitizer(params); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestArgsSanitizerRejectsUnknownFlags(t *testing.T) {
	// --exec would allow arbitrary command execution on the host
	if _, err := argsSanitizer([]string{"--exec", "rm -rf /"}); err == nil {
		t.Fatal("expected --exec to be rejected")
	}

	if _, err := argsSanitizer([]string{"--totally-made-up"}); err == nil {
		t.Fatal("expected unknown flag to be rejected")
	}
}

func TestBuildFilenameAddsExtension(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"%(title)s.%(ext)s", "%(title)s.%(ext)s"},
		{"%(uploader)s/%(id)s", "%(uploader)s/%(id)s.%(ext)s"},
		{"%(title)s.%(ext)s.%(ext)s", "%(title)s.%(ext)s"},
		{"", ""},
	}

	for _, tt := range tests {
		out := internal.DownloadOutput{Filename: tt.in}
		buildFilename(&out)
		if out.Filename != tt.want {
			t.Errorf("buildFilename(%q) = %q, want %q", tt.in, out.Filename, tt.want)
		}
	}
}

func TestEnsureSubPath(t *testing.T) {
	root := "/downloads"

	ok := []string{"/downloads", "/downloads/a/b.mp4"}
	for _, p := range ok {
		if err := ensureSubPath(root, p); err != nil {
			t.Errorf("ensureSubPath(%q) should be allowed: %v", p, err)
		}
	}

	bad := []string{"/etc/passwd", "/downloads/../etc/passwd", "/downloads/../"}
	for _, p := range bad {
		if err := ensureSubPath(root, p); err == nil {
			t.Errorf("ensureSubPath(%q) should be rejected", p)
		}
	}
}

func TestEnsurePathParamsInRoot(t *testing.T) {
	root := "/downloads"

	if err := ensurePathParamsInRoot([]string{"-P", "/downloads/sub"}, root); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := ensurePathParamsInRoot([]string{"--paths=sub/%(uploader)s"}, root); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := ensurePathParamsInRoot([]string{"-P", "/etc"}, root); err == nil {
		t.Fatal("expected path outside the download root to be rejected")
	}

	if err := ensurePathParamsInRoot([]string{"-P", "../../etc"}, root); err == nil {
		t.Fatal("expected relative traversal to be rejected")
	}
}

func TestHasCookiesParam(t *testing.T) {
	if !hasCookiesParam([]string{"--cookies", "/a"}) {
		t.Fatal("expected --cookies to be detected")
	}

	if !hasCookiesParam([]string{"--cookies=/a"}) {
		t.Fatal("expected --cookies= to be detected")
	}

	if hasCookiesParam([]string{"--no-mtime"}) {
		t.Fatal("unexpected detection")
	}
}

// produceLogs must hand out stable copies of the scanned line: bufio.Scanner
// reuses its buffer, so passing scanner.Bytes() directly corrupted previously
// queued entries (the garbled log lines reported in the issue).
func TestProduceLogsCopiesLines(t *testing.T) {
	const lines = 200

	var sb strings.Builder
	for i := 0; i < lines; i++ {
		sb.WriteString(strings.Repeat("x", 64))
		sb.WriteString("\n")
	}

	logs := make(chan []byte, 1)

	done := make(chan error, 1)
	go func() {
		done <- produceLogs(strings.NewReader(sb.String()), logs)
	}()

	for i := 0; i < lines; i++ {
		entry := <-logs

		if len(entry) != 64 {
			t.Fatalf("line %d: got %d bytes, want 64", i, len(entry))
		}
		for _, b := range entry {
			if b != 'x' {
				t.Fatalf("line %d: corrupted content %q", i, string(entry))
			}
		}
	}

	if err := <-done; err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// regression: the injected -o / --cookies flags must not be written back into
// g.Params, otherwise a task restored from a snapshot fails validation with
// "param -o not allowed".
func TestBuildUserParamsDoesNotMutateParams(t *testing.T) {
	g := NewGenericDownload("https://example.com/v", []string{"--no-mtime"}).(*GenericDownloader)

	got, err := g.buildUserParams("/downloads", internal.DownloadOutput{Path: "/downloads", Filename: "%(title)s.%(ext)s"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Join(g.Params, "|") != "--no-mtime" {
		t.Fatalf("g.Params was mutated: %v", g.Params)
	}

	if !strings.Contains(strings.Join(got, "|"), "-o|/downloads/%(title)s.%(ext)s") {
		t.Fatalf("expected -o to be injected, got %v", got)
	}

	// the stored params (what the snapshot keeps) stay valid and free of the
	// server injected flags, so a restored task does not hit "-o not allowed"
	for _, p := range g.Params {
		if p == "-o" || p == "--cookies" {
			t.Fatalf("g.Params leaked an injected flag: %v", g.Params)
		}
	}

	if _, err := argsSanitizer(g.Params); err != nil {
		t.Fatalf("stored params must stay valid: %v", err)
	}
}

func TestBuildUserParamsRejectsEscape(t *testing.T) {
	g := NewGenericDownload("https://example.com/v", nil).(*GenericDownloader)

	if _, err := g.buildUserParams("/downloads", internal.DownloadOutput{Path: "/downloads", Filename: "../../etc/passwd"}); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
}
