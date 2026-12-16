package downloaders

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	igPostRe  = regexp.MustCompile(`(?:^|/)(?:p|tv|reel|reels)/[^/]+$`)
	igStoryRe = regexp.MustCompile(`^/stories/[^/]+(?:/\d+)?$`)
	igTagRe   = regexp.MustCompile(`^/explore/tags/[^/]+$`)
	igUserRe  = regexp.MustCompile(`^/[^/]{2,}$`)
)

// Downloader selection modes accepted by the API.
const (
	DownloaderAuto      = "auto"
	DownloaderYtDlp     = "yt-dlp"
	DownloaderGalleryDl = "gallery-dl"
)

// instagramUrlKind classifies an Instagram path against the extractors yt-dlp
// actually ships (checked against 2026.12.12):
//
//	InstagramIE       /[user]/(p|tv|reel|reels)/<id>   -> "post"
//	InstagramStoryIE  /stories/<user>[/<id>]          -> "story"
//	InstagramTagIE    /explore/tags/<tag>             -> "tag"
//	InstagramUserIE   /<user>          (_WORKING=False) -> "profile"
//	anything else                                     -> "unsupported"
func instagramURLKind(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	host := strings.ToLower(u.Hostname())
	if host != "instagram.com" && !strings.HasSuffix(host, ".instagram.com") {
		return ""
	}

	path := strings.TrimRight(u.Path, "/")

	switch {
	case igPostRe.MatchString(path) && !strings.Contains(path, "/audio/"):
		return "post"
	case igStoryRe.MatchString(path):
		return "story"
	case igTagRe.MatchString(path):
		return "tag"
	case igUserRe.MatchString(path):
		return "profile"
	default:
		return "unsupported"
	}
}

// PrefersGalleryDl reports whether a url is better served by gallery-dl than by
// yt-dlp: Instagram profiles (yt-dlp's extractor is broken upstream) and the
// url shapes yt-dlp rejects outright (/<user>/reels/, /accounts/..., /share/...).
func PrefersGalleryDl(rawURL string) bool {
	kind := instagramURLKind(rawURL)

	return kind == "profile" || kind == "unsupported"
}

// NewForRequest builds the downloader for a task.
//
// mode is one of "auto" (default), "yt-dlp" or "gallery-dl". In auto mode an
// Instagram profile or unsupported shape goes to gallery-dl and everything else
// to yt-dlp, with an automatic fallback to gallery-dl when yt-dlp gives up
// (see ShouldFallbackToGalleryDl).
func NewForRequest(rawURL string, params []string, mode string) Downloader {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case DownloaderGalleryDl, "gallerydl", "gallery":
		return NewGalleryDlDownload(rawURL, params)
	case DownloaderYtDlp, "ytdlp", "yt_dlp":
		return NewGenericDownload(rawURL, params)
	default:
		if PrefersGalleryDl(rawURL) {
			// the yt-dlp style arguments are translated inside the gallery-dl
			// downloader (--write-info-json -> --write-metadata, the output
			// template -> --filename, unknown options are dropped)
			return NewGalleryDlDownload(rawURL, params)
		}

		g := NewGenericDownload(rawURL, params).(*GenericDownloader)
		g.Auto = true

		return g
	}
}

// galleryDlFallbackPatterns are the yt-dlp failures that mean "this tool cannot
// handle this url", as opposed to a transient or configuration problem.
var galleryDlFallbackPatterns = []string{
	"Unsupported URL",
	"No video formats found",
	"Unable to extract data",
	"Instagram sent an empty media response",
}

// ShouldFallbackToGalleryDl reports whether a failed yt-dlp task should be
// retried with gallery-dl.
//
// A task that already wrote a file is never retried: the download partially
// succeeded and a second run would duplicate media.
func ShouldFallbackToGalleryDl(lastError, savedFilePath string) bool {
	if savedFilePath != "" {
		return false
	}

	for _, pattern := range galleryDlFallbackPatterns {
		if strings.Contains(lastError, pattern) {
			return true
		}
	}

	return false
}
