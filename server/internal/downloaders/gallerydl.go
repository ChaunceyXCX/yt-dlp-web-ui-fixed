package downloaders

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

	// ArchivePath, when set, is passed as --download-archive: gallery-dl then
	// records the ids it downloaded and skips them on the next run. This is
	// what makes a subscription incremental.
	ArchivePath string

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

// templateFor returns the output template to apply: the one from the UI, or the
// yt-dlp default so that both downloaders lay files out the same way.
//
// The template is normalised with buildFilename first: yt-dlp appends
// ".%(ext)s" when the template has no extension placeholder, and gallery-dl
// must do the same or the two produce differently named files.
func templateFor(filename string) string {
	filename = strings.TrimSpace(filename)

	if filename == "" {
		filename = "%(title)s.%(ext)s"
	} else {
		out := internal.DownloadOutput{Filename: filename}
		buildFilename(&out)
		filename = out.Filename
	}

	return translateOutputTemplate(filename)
}

// writeGalleryDlConfig writes the temporary config that pins gallery-dl's
// output layout to the yt-dlp one.
func writeGalleryDlConfig(baseDir, template string) (path string, cleanup func(), err error) {
	dirPart, filePart := splitTemplate(template)

	directory := []string{}
	if dirPart != "" {
		directory = strings.Split(dirPart, "/")
	}

	conf := map[string]any{
		"base-directory": baseDir,
		"extractor": map[string]any{
			"directory": directory,
			"filename":  filePart,
		},
	}

	data, err := json.Marshal(conf)
	if err != nil {
		return "", func() {}, fmt.Errorf("cannot build the gallery-dl config: %w", err)
	}

	f, err := os.CreateTemp("", "ytdlp-webui-gdl-*.json")
	if err != nil {
		return "", func() {}, fmt.Errorf("cannot create the gallery-dl config: %w", err)
	}

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", func() {}, fmt.Errorf("cannot write the gallery-dl config: %w", err)
	}

	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", func() {}, err
	}

	return f.Name(), func() { os.Remove(f.Name()) }, nil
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

	// the UI stores yt-dlp style arguments: translate the ones with a
	// gallery-dl counterpart, drop the rest (rejecting the whole task because
	// of --no-mtime would make every default template unusable)
	sanitized, dropped, err := galleryDlPrepareArgs(g.Params)
	if err != nil {
		g.setStatus(internal.StatusErrored)
		g.setLastError(err.Error())
		return err
	}
	g.Params = sanitized

	if len(dropped) > 0 {
		slog.Info("gallery-dl dropped arguments without an equivalent",
			slog.String("id", g.GetId()),
			slog.Any("args", dropped),
		)
	}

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

	// the output layout must match yt-dlp exactly: `-o <dest>/<template>`.
	// gallery-dl would prepend its extractor directory ("instagram/<user>/"),
	// so the layout is pinned through a temporary config file:
	//   base-directory = <dest>          (same as yt-dlp's -o root part)
	//   extractor.directory  = [dirPart] (the template's directory part)
	//   extractor.filename   = filePart  (the template's file part)
	confPath, cleanupConf, err := writeGalleryDlConfig(dest, templateFor(g.output.Filename))
	if err != nil {
		g.setStatus(internal.StatusErrored)
		g.setLastError(err.Error())
		return err
	}
	defer cleanupConf()

	args := []string{g.URL, "-c", confPath}

	if g.ArchivePath != "" {
		args = append(args, "--download-archive", g.ArchivePath)
	}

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

// ytDlpFieldRe matches yt-dlp output-template fields, e.g. %(uploader|PostUrl)s
var ytDlpFieldRe = regexp.MustCompile(`%\(([^)]+)\)s`)

// ytDlpToGalleryDlFields maps yt-dlp output-template field names to the
// gallery-dl fields that carry the same data. Several gallery-dl candidates
// are listed because an extractor may not provide the first one.
var ytDlpToGalleryDlFields = map[string][]string{
	"uploader":    {"username"},
	"uploader_id": {"username"},
	"channel":     {"username"},
	"PostUrl":     {"username"},
	"id":          {"post_shortcode"},
	"uid":         {"post_id"},
	"fulltitle":   {"title", "description"},
	"title":       {"title", "description"},
	"ext":         {"extension"},
	"epoch":       {"date"},
	"upload_date": {"date"},
}

// translateOutputTemplate converts a yt-dlp output template
// ("%(uploader|PostUrl)s/%(id)s-%(fulltitle,title)s.%(ext)s") into a gallery-dl
// format string ("{username}/{post_shortcode}-{title|description}.{extension}").
//
// Alternative fields (yt-dlp separates them with ',' or '|') become gallery-dl
// alternatives: {a|b} picks the first non empty field.
func translateOutputTemplate(tpl string) string {
	return ytDlpFieldRe.ReplaceAllStringFunc(tpl, func(m string) string {
		inner := ytDlpFieldRe.FindStringSubmatch(m)[1]

		seen := map[string]bool{}
		var candidates []string

		// yt-dlp separates alternatives with a comma; some users copy the
		// pipe style too, accept both
		for _, alt := range strings.FieldsFunc(inner, func(r rune) bool {
			return r == ',' || r == '|'
		}) {
			alt = strings.TrimSpace(strings.Split(alt, ".")[0])

			for _, mapped := range ytDlpToGalleryDlFields[alt] {
				if !seen[mapped] {
					seen[mapped] = true
					candidates = append(candidates, mapped)
				}
			}
		}

		if len(candidates) == 0 {
			// no gallery-dl counterpart for any alternative
			return ""
		}

		return "{" + strings.Join(candidates, "|") + "}"
	})
}

// splitTemplate separates the directory part of a translated template from the
// file name part: "a/b/c.{extension}" -> ("a/b", "c.{extension}").
func splitTemplate(tpl string) (dir, file string) {
	tpl = strings.TrimPrefix(strings.ReplaceAll(tpl, "\\", "/"), "/")
	if idx := strings.LastIndex(tpl, "/"); idx >= 0 {
		return tpl[:idx], tpl[idx+1:]
	}

	return "", tpl
}

// ytDlpValueFlags lists yt-dlp options that consume a separate value argument;
// needed so dropping an unknown option also drops its value.
var ytDlpValueFlags = map[string]bool{
	"-f": true, "--format": true, "-S": true, "--format-sort": true,
	"-N": true, "--concurrent-fragments": true, "-r": true, "--limit-rate": true,
	"-R": true, "--retries": true, "--fragment-retries": true, "--retry-sleep": true,
	"--http-chunk-size": true, "--buffer-size": true, "--download-sections": true,
	"--sub-langs": true, "--sub-format": true, "--convert-subs": true,
	"--convert-thumbnails": true, "--recode-video": true, "--remux-video": true,
	"--merge-output-format": true, "--audio-format": true, "--audio-quality": true,
	"--fixup": true, "--split-chapters": true, "--remove-chapters": true,
	"--age-limit": true, "--max-downloads": true, "--min-filesize": true,
	"--max-filesize": true, "--date": true, "--datebefore": true, "--dateafter": true,
	"--match-filters": true, "--break-match-filters": true, "--playlist-items": true,
	"--sleep-interval": true, "--min-sleep-interval": true, "--max-sleep-interval": true,
	"--sleep-requests": true, "--throttled-rate": true, "--xff": true,
	"--geo-bypass-country": true, "--geo-bypass-ip-block": true,
}

// translateYtDlpArgs converts the yt-dlp style arguments saved in the UI into
// gallery-dl arguments.
//
// Mapping table:
//
//	--write-info-json -> --write-metadata
//	--no-mtime, --write-thumbnail, --convert-thumbnails <x>, --embed-*,
//	--recode-video, ...  -> dropped (no gallery-dl equivalent / default already)
//	-f <format>, --format <format>, ... -> dropped (gallery-dl picks media itself)
//	--range, --filter, --sleep-request, --proxy, --cookies, --user-agent, ... -> kept
//	unknown options -> dropped (flag and its value)
//
// Passing through everything unknown would make the gallery-dl whitelist reject
// the whole task, so anything without a gallery-dl counterpart is ignored and
// reported by the caller instead.
func translateYtDlpArgs(params []string) (out []string, dropped []string) {
	out = make([]string, 0, len(params))
	dropped = make([]string, 0)

	for i := 0; i < len(params); i++ {
		p := params[i]

		if p == "" || quoteOnlyRe.MatchString(p) {
			continue
		}

		flag := p
		if idx := strings.IndexByte(p, '='); idx > 0 {
			flag = p[:idx]
		}

		switch flag {
		case "--write-info-json", "--write-playlist-metafiles":
			out = append(out, "--write-metadata")
			continue
		case "--no-mtime", "--mtime", "--write-thumbnail", "--write-all-thumbnails",
			"--embed-thumbnail", "--embed-subs", "--embed-metadata", "--embed-chapters",
			"--embed-info-json", "--write-description", "--no-part", "--no-colors",
			"--newline", "--no-playlist", "--yes-playlist", "--no-warnings":
			dropped = append(dropped, p)
			continue
		case "--convert-thumbnails", "--recode-video", "--remux-video",
			"--merge-output-format", "--audio-format", "--audio-quality", "--fixup",
			"--split-chapters", "--remove-chapters", "--download-sections":
			// option + its value
			if i+1 < len(params) && !strings.HasPrefix(params[i+1], "-") {
				dropped = append(dropped, p, params[i+1])
				i++
			} else {
				dropped = append(dropped, p)
			}
			continue
		}

		// gallery-dl knows this option: keep it (with its value when the
		// whitelist says it takes one)
		if galleryDlValueFlags[flag] {
			out = append(out, p)
			if !strings.Contains(p, "=") && i+1 < len(params) && !strings.HasPrefix(params[i+1], "-") {
				out = append(out, params[i+1])
				i++
			}
			continue
		}
		if galleryDlBoolFlags[flag] {
			out = append(out, p)
			continue
		}

		// unknown yt-dlp option: drop it together with a (probable) value
		dropped = append(dropped, p)
		if i+1 < len(params) && !strings.HasPrefix(params[i+1], "-") {
			// ambiguous: only consume the next token for known value flags
			if ytDlpValueFlags[flag] {
				dropped = append(dropped, params[i+1])
				i++
			}
		}
	}

	return out, dropped
}

// galleryDlPrepareArgs is the single entry point used by the downloader: it
// translates yt-dlp style arguments, then runs the gallery-dl whitelist as a
// final safety net.
func galleryDlPrepareArgs(params []string) (out []string, dropped []string, err error) {
	translated, dropped := translateYtDlpArgs(params)

	out, err = galleryDlArgsSanitizer(translated)
	return out, dropped, err
}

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
