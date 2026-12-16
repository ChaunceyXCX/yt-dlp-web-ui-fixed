package downloaders

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/common"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
)

// Downloader names as they appear in a snapshot (downloader_name).
const (
	DownloaderNameGeneric   = "generic"
	DownloaderNameGalleryDl = "gallery-dl"
)

// GalleryDlDownloader runs gallery-dl for the urls yt-dlp cannot handle:
// Instagram profiles, image only posts and other gallery style sites.
//
// It implements the same Downloader contract as GenericDownloader, so the task
// shows up in the same list, uses the same cookies file and the same
// stop/snapshot/restore machinery.
type GalleryDlDownloader struct {
	Params []string

	progress internal.DownloadProgress
	output   internal.DownloadOutput

	proc *os.Process

	// mu guards the fields written by the stdout/stderr reader goroutines and
	// read by Status() from the RPC/polling goroutines
	mu        sync.Mutex
	lastError string
	files     int

	// embedded
	DownloaderBase
}

func NewGalleryDlDownload(url string, params []string) Downloader {
	g := &GalleryDlDownloader{}
	g.Id = uuid.NewString()
	g.URL = url
	g.Params = params
	g.Completed = false
	// seed the metadata: gallery-dl has no metadata endpoint, but the task must
	// still be listed with its url
	g.Metadata.URL = url
	g.Metadata.OriginalURL = url
	g.Metadata.CreatedAt = time.Now()

	return g
}

func (g *GalleryDlDownloader) setStatus(status int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.progress.Status = status
}

func (g *GalleryDlDownloader) setLastError(line string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if strings.Contains(line, "[error]") || !strings.Contains(g.lastError, "[error]") {
		g.lastError = line
	}
}

// AppendErrorNote adds a human readable note to the error shown in the UI.
func (g *GalleryDlDownloader) AppendErrorNote(note string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.lastError == "" {
		g.lastError = note
		return
	}

	g.lastError += " ｜ " + note
}

func (g *GalleryDlDownloader) LastError() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.lastError
}

func (g *GalleryDlDownloader) Files() int {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.files
}

// onStdoutLine handles one line of gallery-dl stdout.
//
// By default gallery-dl prints the path of every file it wrote, one per line,
// which is exactly what the task list needs (file counter + last saved path).
func (g *GalleryDlDownloader) onStdoutLine(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}

	info, err := os.Stat(line)
	if err != nil || info.IsDir() {
		// not a written file (progress/info line)
		slog.Debug("gallery-dl output", slog.String("id", g.GetId()), slog.String("line", line))
		return
	}

	g.mu.Lock()
	g.files++
	g.output.SavedFilePath = line
	files := g.files
	g.mu.Unlock()

	slog.Info("gallery-dl file downloaded",
		slog.String("id", g.GetId()),
		slog.String("url", g.URL),
		slog.String("path", line),
		slog.Int("files", files),
	)
}

func (g *GalleryDlDownloader) Start() error {
	g.SetPending(true)

	var started bool
	defer func() {
		if !started {
			g.SetPending(false)
		}
	}()

	sanitized, err := galleryDlArgsSanitizer(g.Params)
	if err != nil {
		g.setStatus(internal.StatusErrored)
		g.setLastError(err.Error())
		return err
	}
	g.Params = sanitized

	root := config.Instance().Paths.DownloadPath
	if root == "" {
		root = "."
	}

	out := internal.DownloadOutput{Path: root}
	if g.output.Path != "" {
		out.Path = g.output.Path
	}

	dest, err := filepath.Abs(out.Path)
	if err != nil {
		g.setStatus(internal.StatusErrored)
		g.setLastError(fmt.Sprintf("invalid destination %q: %v", out.Path, err))
		return fmt.Errorf("invalid destination %q: %w", out.Path, err)
	}

	if err := ensureSubPath(root, dest); err != nil {
		g.setStatus(internal.StatusErrored)
		g.setLastError(err.Error())
		return err
	}

	bin := config.Instance().Paths.GalleryDlPath
	if bin == "" {
		bin = "gallery-dl"
	}

	args := []string{g.URL, "--dest", dest}

	// same cookies file as yt-dlp: the UI stores one file for both
	if path, ok := storedCookiesFile(); ok && !hasCookiesParam(sanitized) {
		args = append(args, "--cookies", path)
	}

	// be polite by default: Instagram rate limits aggressively
	if sleep := strings.TrimSpace(config.Instance().GalleryDl.SleepRequest); sleep != "" && !hasFlag(sanitized, "--sleep-request") {
		args = append(args, "--sleep-request", sleep)
	}

	args = append(args, sanitized...)

	slog.Info("requesting gallery-dl download", slog.String("url", g.URL), slog.Any("params", args))

	ctx, cancel := context.WithCancel(context.Background())

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		g.setStatus(internal.StatusErrored)
		g.setLastError(fmt.Sprintf("failed to get a stdout pipe: %v", err))
		return fmt.Errorf("failed to get a stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		g.setStatus(internal.StatusErrored)
		g.setLastError(fmt.Sprintf("failed to get a stderr pipe: %v", err))
		return fmt.Errorf("failed to get a stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		g.setStatus(internal.StatusErrored)
		g.setLastError(fmt.Sprintf("failed to start gallery-dl (%s): %v", bin, err))
		return fmt.Errorf("failed to start gallery-dl (%s): %w", bin, err)
	}

	g.proc = cmd.Process

	stop := func() {
		stdout.Close()
		g.Complete()
		cancel()
	}
	defer stop()

	// cmd.Wait closes the pipes, so every reader must be drained before it is
	// called: otherwise the last lines (and the files they announce) are lost
	stdoutDone := make(chan struct{})
	go func() {
		defer close(stdoutDone)

		scanner := newScanner(stdout)
		for scanner.Scan() {
			g.onStdoutLine(scanner.Text())
		}
	}()

	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)

		_ = printProcessErrors(stderr, g.Id, g.URL, DownloaderNameGalleryDl, g.setLastError)
	}()

	started = true
	g.SetPending(false)
	g.setStatus(internal.StatusDownloading)

	// per StdoutPipe's contract: all reads must complete before Wait closes the
	// pipes, otherwise the trailing lines (and the files they announce) are lost
	<-stdoutDone
	<-stderrDone

	waitErr := cmd.Wait()
	if waitErr != nil {
		g.setStatus(internal.StatusErrored)
		if g.LastError() == "" {
			g.setLastError(fmt.Sprintf(
				"gallery-dl exited with %v and produced no output; check the binary (%s), the cookies file and the url",
				waitErr, bin,
			))
		}
		return fmt.Errorf("gallery-dl exited with error: %w", waitErr)
	}

	g.setStatus(internal.StatusCompleted)

	return nil
}

func (g *GalleryDlDownloader) Stop() error {
	defer func() {
		g.setStatus(internal.StatusCompleted)
		g.Complete()
	}()

	if g.proc == nil {
		return fmt.Errorf("*os.Process not set")
	}

	pgid, err := syscall.Getpgid(g.proc.Pid)
	if err != nil {
		return err
	}

	return syscall.Kill(-pgid, syscall.SIGTERM)
}

func (g *GalleryDlDownloader) Status() internal.ProcessSnapshot {
	g.mu.Lock()
	lastError := g.lastError
	files := g.files
	progress := g.progress
	output := g.output
	g.mu.Unlock()

	info := g.Metadata
	if info.URL == "" {
		info.URL = g.URL
	}

	return internal.ProcessSnapshot{
		Id:             g.Id,
		Info:           info,
		Progress:       progress,
		Output:         output,
		Params:         g.Params,
		DownloaderName: DownloaderNameGalleryDl,
		URL:            g.URL,
		Error:          lastError,
		Files:          files,
	}
}

func (g *GalleryDlDownloader) UpdateSavedFilePath(p string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.output.SavedFilePath = p
}

func (g *GalleryDlDownloader) SetOutput(o internal.DownloadOutput) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.output = o
}

func (g *GalleryDlDownloader) SetProgress(p internal.DownloadProgress) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.progress = p
}

func (g *GalleryDlDownloader) SetMetadata(fetcher func(url string) (*common.DownloadMetadata, error)) {
	// gallery-dl has no metadata endpoint: the url seeded at creation time is
	// enough, and calling the yt-dlp fetcher would only add a failing request
}

func (g *GalleryDlDownloader) SetPending(p bool) { g.DownloaderBase.SetPending(p) }

func (g *GalleryDlDownloader) RestoreFromSnapshot(snap *internal.ProcessSnapshot) error {
	if snap == nil {
		return fmt.Errorf("cannot restore nil snapshot")
	}

	s := *snap

	g.Id = s.Id
	g.URL = s.URL
	if g.URL == "" {
		g.URL = s.Info.URL
	}
	g.Metadata = s.Info
	g.Params = s.Params

	g.mu.Lock()
	g.progress = s.Progress
	g.output = s.Output
	g.files = s.Files
	g.lastError = s.Error
	g.mu.Unlock()

	return nil
}

func (g *GalleryDlDownloader) IsCompleted() bool { return g.Completed }

func (g *GalleryDlDownloader) GetId() string  { return g.Id }
func (g *GalleryDlDownloader) GetUrl() string { return g.URL }

// hasFlag reports whether a flag is already present in the argument list.
func hasFlag(params []string, flag string) bool {
	for _, p := range params {
		if p == flag || strings.HasPrefix(p, flag+"=") {
			return true
		}
	}

	return false
}

// gallery-dl option whitelist.
//
// Everything that can run commands (--exec, --postprocessor, -o/--option which
// can set a postprocessor) or write outside the download directory
// (--archive, --config) stays out.
var (
	galleryDlValueFlags = map[string]bool{
		"--range":         true,
		"--filter":        true,
		"--include":       true,
		"--exclude":       true,
		"--sleep-request": true,
		"--proxy":         true,
		"--user-agent":    true,
		"--referer":       true,
		"--retries":       true,
		"--timeout":       true,
		"--cookies":       true,
		"--filename":      true,
	}

	galleryDlBoolFlags = map[string]bool{
		"--write-metadata":  true,
		"--write-info-json": true,
		"--videos":          true,
		"--no-videos":       true,
		"--images":          true,
		"--no-images":       true,
		"--captions":        true,
		"--no-captions":     true,
		"--skip":            true,
	}

	galleryDlDeniedFlags = map[string]bool{
		"--exec":          true,
		"--postprocessor": true,
		"-o":              true,
		"--option":        true,
		"--config":        true,
		"--config-file":   true,
		"--archive":       true,
		"-d":              true,
		"--dest":          true,
		"--directory":     true,
		"-D":              true,
		"--download":      true,
	}
)

// galleryDlArgsSanitizer validates user supplied gallery-dl options.
func galleryDlArgsSanitizer(params []string) ([]string, error) {
	out := make([]string, 0, len(params))

	for i := 0; i < len(params); i++ {
		p := params[i]

		if p == "" || quoteOnlyRe.MatchString(p) || shellishTokenRe.MatchString(p) {
			continue
		}

		if !strings.HasPrefix(p, "-") {
			return nil, fmt.Errorf("unexpected argument %q: gallery-dl options must start with '-'", p)
		}

		flag := p
		inlineValue := false
		if idx := strings.IndexByte(p, '='); idx > 0 {
			flag = p[:idx]
			inlineValue = true
		}

		if galleryDlDeniedFlags[flag] {
			return nil, fmt.Errorf("param %s is not allowed", flag)
		}

		switch {
		case galleryDlValueFlags[flag]:
			if inlineValue {
				out = append(out, p)
				continue
			}
			if i+1 >= len(params) {
				return nil, fmt.Errorf("%s requires a value", flag)
			}
			out = append(out, p, params[i+1])
			i++
		case galleryDlBoolFlags[flag]:
			if inlineValue {
				return nil, fmt.Errorf("%s does not take a value", flag)
			}
			out = append(out, p)
		default:
			return nil, fmt.Errorf("param %s not allowed", flag)
		}
	}

	return out, nil
}
