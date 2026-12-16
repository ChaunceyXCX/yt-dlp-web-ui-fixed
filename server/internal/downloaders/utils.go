package downloaders

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
)

// scannerBufferSize raises the default 64KiB line limit of bufio.Scanner so
// that long yt-dlp error lines are not silently truncated.
const scannerBufferSize = 1024 * 1024

// allowedFlags is the whitelist of yt-dlp options that can be forwarded from
// the UI to the downloader process. Everything that allows arbitrary command
// execution (--exec, --downloader), arbitrary file writes (--print-to-file,
// --paths outside the download dir) or arbitrary config loading
// (--config-locations, --plugin-dirs) must stay out of this list.
var allowedFlags = map[string]bool{
	"-f":                               true, // format selection
	"--format":                         true,
	"-S":                               true,
	"--format-sort":                    true,
	"--format-sort-reset":              true,
	"--format-sort-force":              true,
	"--no-format-sort-force":           true,
	"--video-multistreams":             true,
	"--no-video-multistreams":          true,
	"--audio-multistreams":             true,
	"--no-audio-multistreams":          true,
	"--prefer-free-formats":            true,
	"--no-prefer-free-formats":         true,
	"--check-formats":                  true,
	"--check-all-formats":              true,
	"--no-check-formats":               true,
	"-F":                               true,
	"--list-formats":                   true,
	"--merge-output-format":            true,
	"-I":                               true, // video / playlist selection
	"--playlist-items":                 true,
	"--min-filesize":                   true,
	"--max-filesize":                   true,
	"--date":                           true,
	"--datebefore":                     true,
	"--dateafter":                      true,
	"--match-filters":                  true,
	"--no-match-filters":               true,
	"--break-match-filters":            true,
	"--no-break-match-filters":         true,
	"--yes-playlist":                   true,
	"--no-playlist":                    true,
	"--age-limit":                      true,
	"--max-downloads":                  true,
	"--playlist-random":                true,
	"-N":                               true, // download behaviour
	"--concurrent-fragments":           true,
	"-r":                               true,
	"--limit-rate":                     true,
	"--throttled-rate":                 true,
	"-R":                               true,
	"--retries":                        true,
	"--fragment-retries":               true,
	"--retry-sleep":                    true,
	"--sleep-interval":                 true,
	"--sleep-requests":                 true,
	"--min-sleep-interval":             true,
	"--max-sleep-interval":             true,
	"--skip-unavailable-fragments":     true,
	"--abort-on-unavailable-fragments": true,
	"--buffer-size":                    true,
	"--resize-buffer":                  true,
	"--no-resize-buffer":               true,
	"--http-chunk-size":                true,
	"--download-sections":              true,
	"--hls-use-mpegts":                 true,
	"--no-hls-use-mpegts":              true,
	"--no-part":                        true,
	"--no-mtime":                       true, // this is the UI default cli-args
	"--mtime":                          true,
	"--write-info-json":                true,
	"--no-write-info-json":             true,
	"--write-playlist-metafiles":       true,
	"--write-subs":                     true, // subs
	"--no-write-subs":                  true,
	"--write-auto-subs":                true,
	"--no-write-auto-subs":             true,
	"--list-subs":                      true,
	"--sub-format":                     true,
	"--sub-langs":                      true,
	"--convert-subs":                   true,
	"--write-thumbnail":                true, // thumbs
	"--write-all-thumbnails":           true,
	"--convert-thumbnails":             true,
	"--embed-subs":                     true,
	"--embed-thumbnail":                true,
	"--embed-metadata":                 true,
	"--embed-chapters":                 true,
	"--embed-info-json":                true,
	"--write-description":              true, // meta
	"--audio-format":                   true, // safe post processing
	"--audio-quality":                  true,
	"--remux-video":                    true,
	"--recode-video":                   true,
	"--split-chapters":                 true,
	"--no-split-chapters":              true,
	"--remove-chapters":                true,
	"--no-remove-chapters":             true,
	"--force-keyframes-at-cuts":        true,
	"--no-force-keyframes-at-cuts":     true,
	"--fixup":                          true,
	"--sponsorblock-mark":              true, // sponsorblock
	"--sponsorblock-remove":            true,
	"--sponsorblock-chapter-title":     true,
	"--no-sponsorblock":                true,
	"-v":                               true, // verbosity
	"--verbose":                        true,
	"--cookies":                        true, // authentication / networking
	"--proxy":                          true,
	"--impersonate":                    true,
	"--impersonate-client":             true,
	"--extractor-args":                 true,
	"--referer":                        true,
	"--user-agent":                     true,
	"--add-header":                     true,
	"--geo-bypass":                     true,
	"--no-geo-bypass":                  true,
	"--geo-bypass-country":             true,
	"--geo-bypass-ip-block":            true,
	"--xff":                            true,
	"--output-na-placeholder":          true,
	"-P":                               true, // validated against the download root
	"--paths":                          true,
}

// explicitlyDeniedFlags are rejected with a dedicated message so that the UI can
// explain why a well known (and dangerous) option is not accepted.
var explicitlyDeniedFlags = map[string]bool{
	"--exec":                 true,
	"--no-exec":              true,
	"--downloader":           true,
	"--external-downloader":  true,
	"--postprocessor-args":   true,
	"--print":                true,
	"--print-to-file":        true,
	"--config-locations":     true,
	"--plugin-dirs":          true,
	"--batch-file":           true,
	"--load-info-json":       true,
	"--update":               true,
	"-U":                     true,
	"--update-to":            true,
	"--netrc-cmd":            true,
	"--downloader-args":      true,
	"--extract-audio":        true,
	"--exec-before-download": true,
	"--write-pages":          true,
	"--download-archive":     true,
	"--dump-json":            true,
	"--dump-single-json":     true,
	"--flat-playlist":        true,
	"--simulate":             true,
	"--skip-download":        true,
	"--no-simulate":          true,
	"--ignore-config":        true,
	"--config-location":      true,
	"--js-runtimes":          true,
	"--remote-components":    true,
	"--progress-template":    true,
	"--newline":              true,
	"--no-colors":            true,
	"--quiet":                true,
	"-q":                     true,
	"--no-warnings":          true,
	"--ignore-errors":        true,
}

// shellishTokenRe matches fragments that only make sense in a shell context and
// have no business being forwarded verbatim to an exec'd process.
var shellishTokenRe = regexp.MustCompile(`(\$\{)|(\$\()|(\&\&)|(\|\|)|(;)|(` + "`" + `)`)

// quoteOnlyRe matches tokens that consist only of quote characters, e.g. `""`
// or `”`. They are leftovers of a CLI string whose quoted value was consumed
// elsewhere and must never reach yt-dlp: a bare `""` is a valid argv entry that
// yt-dlp interprets as an extra (invalid) URL.
var quoteOnlyRe = regexp.MustCompile(`^["']+$`)

// argsSanitizer validates user supplied yt-dlp arguments and returns the ones
// that are safe to forward to the downloader process.
func argsSanitizer(params []string) ([]string, error) {
	out := make([]string, 0, len(params))

	for _, p := range params {
		// drop shell fragments, empty and quote-only leftovers
		if p == "" || quoteOnlyRe.MatchString(p) || shellishTokenRe.MatchString(p) {
			continue
		}

		if !strings.HasPrefix(p, "-") || p == "-" {
			out = append(out, p)
			continue
		}

		flag := p
		if idx := strings.IndexByte(p, '='); idx > 0 {
			flag = p[:idx]
		}

		if explicitlyDeniedFlags[flag] {
			return nil, fmt.Errorf("param %s is not allowed", flag)
		}
		if !allowedFlags[flag] {
			return nil, fmt.Errorf("param %s not allowed", flag)
		}

		out = append(out, p)
	}

	return out, nil
}

// buildFilename makes sure that the output template always ends with a
// .%(ext)s placeholder. yt-dlp does not add the extension on its own when the
// template contains a file name.
func buildFilename(o *internal.DownloadOutput) {
	if o.Filename == "" {
		return
	}

	if !strings.HasSuffix(o.Filename, ".%(ext)s") {
		o.Filename += ".%(ext)s"
	}

	o.Filename = strings.ReplaceAll(o.Filename, ".%(ext)s.%(ext)s", ".%(ext)s")
}

// ensureSubPath verifies that p resolves inside root, protecting against path
// traversal through a user supplied output template.
func ensureSubPath(root, p string) error {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return fmt.Errorf("%s: %w", ErrIsNotSubPath, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%s (got %q)", ErrIsNotSubPath, rel)
	}
	return nil
}

// newScanner returns a bufio.Scanner with a line buffer big enough for the
// long, unwrapped lines that yt-dlp and its error reports produce.
func newScanner(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 64*1024), scannerBufferSize)
	return s
}

// produceLogs forwards yt-dlp stdout lines to the log consumer.
//
// The line is copied before being handed over: bufio.Scanner reuses its buffer
// between iterations, so passing scanner.Bytes() directly made the consumer
// read data that was already overwritten by the next line (manifesting as
// interleaved/garbled log entries).
func produceLogs(r io.Reader, logs chan<- []byte) error {
	scanner := newScanner(r)

	for scanner.Scan() {
		line := scanner.Bytes()
		buf := make([]byte, len(line))
		copy(buf, line)

		logs <- buf
	}

	return scanner.Err()
}

func consumeLogs(ctx context.Context, logs <-chan []byte, c LogConsumer, d Downloader) {
	for {
		select {
		case <-ctx.Done():
			slog.Info("detaching from yt-dlp log buffer",
				slog.String("url", d.GetUrl()),
				slog.String("id", c.GetName()),
			)
			return
		case entry := <-logs:
			c.ParseLogEntry(entry, d)
		}
	}
}

// printYtDlpErrors drains yt-dlp stderr and logs it.
func printYtDlpErrors(stdout io.Reader, shortId, url string, onLine func(string)) error {
	return printProcessErrors(stdout, shortId, url, DownloaderNameGeneric, onLine)
}

// printProcessErrors drains a downloader stderr stream and logs it.
//
// Repeated identical lines are logged once and then summarised, so a single
// recurring failure does not flood the journal with thousands of entries.
func printProcessErrors(stdout io.Reader, shortId, url, name string, onLine func(string)) error {
	scanner := newScanner(stdout)

	var (
		lastLine string
		repeated int
	)

	for scanner.Scan() {
		line := scanner.Text()

		if line == lastLine {
			repeated++
			continue
		}

		if repeated > 0 {
			slog.Warn("previous downloader error repeated",
				slog.String("downloader", name),
				slog.String("id", shortId),
				slog.String("url", url),
				slog.Int("count", repeated),
			)
			repeated = 0
		}

		lastLine = line

		if onLine != nil {
			onLine(line)
		}

		slog.Error("downloader process error",
			slog.String("downloader", name),
			slog.String("id", shortId),
			slog.String("url", url),
			slog.String("err", line),
		)
	}

	if repeated > 0 {
		slog.Warn("previous downloader error repeated",
			slog.String("downloader", name),
			slog.String("id", shortId),
			slog.String("url", url),
			slog.Int("count", repeated),
		)
	}

	return scanner.Err()
}

// ensurePathParamsInRoot validates the value of the output path flags, which
// take a directory (or a directory template) that must stay inside the
// configured download directory.
func ensurePathParamsInRoot(params []string, root string) error {
	for i, p := range params {
		var value string

		switch {
		case p == "-P" || p == "--paths":
			if i+1 >= len(params) {
				return fmt.Errorf("%s requires a value", p)
			}
			value = params[i+1]
		case strings.HasPrefix(p, "--paths="):
			value = strings.TrimPrefix(p, "--paths=")
		default:
			continue
		}

		// a template such as "subdir/%(uploader)s" cannot be resolved, so
		// validate only its static leading part
		staticPart := value[:strings.IndexByte(value+"%", '%')]
		if staticPart == "" {
			staticPart = "."
		}

		if strings.HasPrefix(staticPart, "/") {
			if err := ensureSubPath(root, staticPart); err != nil {
				return err
			}
			continue
		}

		if err := ensureSubPath(root, filepath.Join(root, staticPart)); err != nil {
			return err
		}
	}

	return nil
}
