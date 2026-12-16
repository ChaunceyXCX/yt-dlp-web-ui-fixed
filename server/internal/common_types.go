package internal

import (
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/common"
)

// Used to unmarshall yt-dlp progress
type ProgressTemplate struct {
	Percentage string  `json:"percentage"`
	Speed      float64 `json:"speed"`
	Size       string  `json:"size"`
	Eta        float64 `json:"eta"`
}

type PostprocessTemplate struct {
	FilePath string `json:"filepath"`
}

// Defines where and how the download needs to be saved
type DownloadOutput struct {
	Path          string
	Filename      string
	SavedFilePath string `json:"savedFilePath"`
}

// Progress for the Running call
type DownloadProgress struct {
	Status     int     `json:"process_status"`
	Percentage string  `json:"percentage"`
	Speed      float64 `json:"speed"`
	ETA        float64 `json:"eta"`
}

// struct representing the response sent to the client
// as JSON-RPC result field
type ProcessSnapshot struct {
	Id             string                  `json:"id"`
	Progress       DownloadProgress        `json:"progress"`
	Info           common.DownloadMetadata `json:"info"`
	Output         DownloadOutput          `json:"output"`
	Params         []string                `json:"params"`
	DownloaderName string                  `json:"downloader_name"`
	// URL is always populated, even when the metadata fetch failed: the UI must
	// be able to list (and retry) a task whose info is still empty
	URL string `json:"url"`
	// Error is the last relevant downloader error line, shown in the task list
	Error string `json:"error,omitempty"`
	// Files counts the files written by a downloader that produces many files
	// per task (gallery-dl)
	Files int `json:"files,omitempty"`
}

// struct representing the current status of the memoryDB
// used for serializaton/persistence reasons
type Session struct {
	Snapshots []ProcessSnapshot `json:"processes"`
}

// struct representing the intent to stop a specific process
type AbortRequest struct {
	Id string `json:"id"`
}

// struct representing the intent to start a download
type DownloadRequest struct {
	Id     string
	URL    string   `json:"url"`
	Path   string   `json:"path"`
	Rename string   `json:"rename"`
	Params []string `json:"params"`
	// Downloader selects the backend: "auto" (default), "yt-dlp" or "gallery-dl"
	Downloader string `json:"downloader,omitempty"`
}

// struct representing request of creating a netscape cookies file
type SetCookiesRequest struct {
	Cookies string `json:"cookies"`
	// absolute path of the stored cookies file, filled by the server
	Path string `json:"path,omitempty"`
}

// represents a user defined collection of yt-dlp arguments
type CustomTemplate struct {
	Id      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

const (
	StatusPending = iota
	StatusDownloading
	StatusCompleted
	StatusErrored
	StatusLiveStream
)
