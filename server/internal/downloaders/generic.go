package downloaders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/common"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
)

const downloadTemplate = `download:
{
	"eta":%(progress.eta)s,
	"percentage":"%(progress._percent_str)s",
	"speed":%(progress.speed)s
}`

// filename not returning the correct extension after postprocess
const postprocessTemplate = `postprocess:
{
	"filepath":"%(info.filepath)s"
}
`

type GenericDownloader struct {
	Params []string

	AutoRemove bool

	progress internal.DownloadProgress
	output   internal.DownloadOutput

	proc *os.Process

	logConsumer LogConsumer

	// Auto is set when the task was created in "auto" mode: a failure that
	// means "yt-dlp cannot handle this url" may then be retried with gallery-dl
	Auto bool

	// mu guards lastError, which is written by the stderr reader goroutine and
	// read by Status() from the RPC/polling goroutines
	mu        sync.Mutex
	lastError string

	// embedded
	DownloaderBase
}

func NewGenericDownload(url string, params []string) Downloader {
	g := &GenericDownloader{
		logConsumer: NewJSONLogConsumer(),
	}
	// in base
	g.Id = uuid.NewString()
	g.URL = url
	g.Params = params
	g.Completed = false
	// seed the metadata so that a task whose metadata fetch fails (offline,
	// broken extractor, missing cookies) is still listed with its url
	g.Metadata.URL = url
	g.Metadata.OriginalURL = url
	g.Metadata.CreatedAt = time.Now()

	return g
}

// buildUserParams assembles the downloader specific part of the argv: the user
// supplied (already whitelisted) flags, plus the output template and the
// cookies file injected by the server.
//
// It never mutates g.Params: the injected flags must not be re-validated when a
// task is restored from a snapshot, and they must not leak into the UI.
func (g *GenericDownloader) buildUserParams(downloadRoot string, out internal.DownloadOutput) ([]string, error) {
	effectiveParams := slices.Clone(g.Params)

	// if user asked to manually override the output path...
	if slices.Contains(effectiveParams, "-P") || slices.Contains(effectiveParams, "--paths") {
		if err := ensurePathParamsInRoot(effectiveParams, downloadRoot); err != nil {
			return nil, err
		}
	} else {
		outputPath := filepath.Join(out.Path, out.Filename)

		if err := ensureSubPath(downloadRoot, outputPath); err != nil {
			return nil, err
		}

		effectiveParams = append(effectiveParams, "-o", outputPath)
	}

	// a cookies file stored through the UI is useless unless yt-dlp is told
	// about it: wire it in here so that every download of a protected site
	// (Instagram, private videos, ...) works out of the box
	if path, ok := storedCookiesFile(); ok && !hasCookiesParam(effectiveParams) {
		effectiveParams = append(effectiveParams, "--cookies", path)
	}

	return effectiveParams, nil
}

func (g *GenericDownloader) Start() error {
	g.SetPending(true)

	// a task must never be left dangling in the pending state, no matter which
	// validation step bails out early
	var started bool
	defer func() {
		if !started {
			g.SetPending(false)
		}
	}()

	sanitizedParams, err := argsSanitizer(g.Params)
	if err != nil {
		g.progress.Status = internal.StatusErrored
		g.setLastError(err.Error())
		return err
	}

	g.Params = sanitizedParams

	out := internal.DownloadOutput{
		Path:     config.Instance().Paths.DownloadPath,
		Filename: "%(title)s.%(ext)s",
	}

	if g.output.Path != "" {
		out.Path = g.output.Path
	}

	if g.output.Filename != "" {
		out.Filename = g.output.Filename
	}

	// normalise the template that is actually used by yt-dlp, not the
	// (possibly empty) copy kept for the snapshot
	buildFilename(&out)
	g.output.Filename = out.Filename

	downloadRoot := config.Instance().Paths.DownloadPath

	if err := ensureSubPath(downloadRoot, out.Path); err != nil {
		g.progress.Status = internal.StatusErrored
		g.setLastError(err.Error())
		return err
	}

	templateReplacer := strings.NewReplacer("\n", "", "\t", "", " ", "")

	baseParams := []string{
		strings.Split(g.URL, "?list")[0], //XXX: force no playlist
		"--newline",
		"--no-colors",
		"--no-playlist",
		"--progress-template",
		templateReplacer.Replace(downloadTemplate),
		"--progress-template",
		templateReplacer.Replace(postprocessTemplate),
		"--js-runtimes",
		config.Instance().Paths.JSRuntimePath,
		"--remote-components",
		"ejs:github",
	}

	effectiveParams, err := g.buildUserParams(downloadRoot, out)
	if err != nil {
		g.progress.Status = internal.StatusErrored
		g.setLastError(err.Error())
		return err
	}

	params := append(baseParams, effectiveParams...)
	params = append(params, "--no-exec")

	slog.Info("requesting download", slog.String("url", g.URL), slog.Any("params", params))

	ctx, cancel := context.WithCancel(context.Background())

	cmd := exec.CommandContext(ctx, config.Instance().Paths.DownloaderPath, params...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		g.progress.Status = internal.StatusErrored
		g.setLastError(fmt.Sprintf("failed to get a stdout pipe: %v", err))
		return fmt.Errorf("failed to get a stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		g.progress.Status = internal.StatusErrored
		g.setLastError(fmt.Sprintf("failed to get a stderr pipe: %v", err))
		return fmt.Errorf("failed to get a stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		g.progress.Status = internal.StatusErrored
		g.setLastError(fmt.Sprintf("failed to start yt-dlp (%s): %v", config.Instance().Paths.DownloaderPath, err))
		return fmt.Errorf("failed to start yt-dlp process: %w", err)
	}

	g.proc = cmd.Process

	stop := func() {
		stdout.Close()
		g.Complete()
		g.progress.Status = internal.StatusCompleted
		cancel()
	}
	defer stop()

	logs := make(chan []byte, 2)
	go produceLogs(stdout, logs)
	go consumeLogs(ctx, logs, g.logConsumer, g)

	go func() {
		err := printProcessErrors(stderr, g.Id, g.URL, DownloaderNameGeneric, g.setLastError)
		if err != nil {
			stop()
		}
	}()

	started = true
	g.SetPending(false)

	return cmd.Wait()
}

func (g *GenericDownloader) Stop() error {
	defer func() {
		g.progress.Status = internal.StatusCompleted
		g.Complete()
	}()
	// yt-dlp uses multiple child process the parent process
	// has been spawned with setPgid = true. To properly kill
	// all subprocesses a SIGTERM need to be sent to the correct
	// process group
	if g.proc == nil {
		return errors.New("*os.Process not set")
	}

	pgid, err := syscall.Getpgid(g.proc.Pid)
	if err != nil {
		return err
	}
	if err := syscall.Kill(-pgid, syscall.SIGTERM); err != nil {
		return err
	}

	return nil
}

// setLastError keeps the most relevant yt-dlp error line for the UI: an
// explicit "ERROR:" line wins over the trailing warnings.
func (g *GenericDownloader) setLastError(line string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if strings.Contains(line, "ERROR:") || !strings.Contains(g.lastError, "ERROR:") {
		g.lastError = line
	}
}

func (g *GenericDownloader) LastError() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.lastError
}

// AppendErrorNote adds a human readable note to the error shown in the UI.
func (g *GenericDownloader) AppendErrorNote(note string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.lastError == "" {
		g.lastError = note
		return
	}

	g.lastError += " ｜ " + note
}

// SavedFilePath returns the path written by the postprocessor, if any.
func (g *GenericDownloader) SavedFilePath() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.output.SavedFilePath
}

func (g *GenericDownloader) Status() internal.ProcessSnapshot {
	g.mu.Lock()
	lastError := g.lastError
	g.mu.Unlock()

	info := g.Metadata
	if info.URL == "" {
		info.URL = g.URL
	}

	return internal.ProcessSnapshot{
		Id:             g.Id,
		Info:           info,
		Progress:       g.progress,
		Output:         g.output,
		Params:         g.Params,
		DownloaderName: "generic",
		URL:            g.URL,
		Error:          lastError,
	}
}

func (g *GenericDownloader) UpdateSavedFilePath(p string) { g.output.SavedFilePath = p }

func (g *GenericDownloader) SetOutput(o internal.DownloadOutput)     { g.output = o }
func (g *GenericDownloader) SetProgress(p internal.DownloadProgress) { g.progress = p }

func (g *GenericDownloader) SetMetadata(fetcher func(url string) (*common.DownloadMetadata, error)) {
	g.FetchMetadata(func(url string) (*common.DownloadMetadata, error) {
		meta, err := fetcher(url)
		if err != nil {
			// surface the metadata failure in the task list, it is the most
			// common reason for a task that never starts
			g.setLastError(err.Error())
		}
		return meta, err
	})
}

func (g *GenericDownloader) SetPending(p bool) {
	g.Pending = p
}

func (g *GenericDownloader) GetId() string  { return g.Id }
func (g *GenericDownloader) GetUrl() string { return g.URL }

func (g *GenericDownloader) RestoreFromSnapshot(snap *internal.ProcessSnapshot) error {
	if snap == nil {
		return errors.New("cannot restore nil snapshot")
	}

	s := *snap

	g.Id = s.Id
	g.URL = s.URL
	if g.URL == "" {
		g.URL = s.Info.URL
	}
	g.Metadata = s.Info
	g.progress = s.Progress
	g.output = s.Output
	g.Params = s.Params

	return nil
}

func (g *GenericDownloader) IsCompleted() bool { return g.Completed }
