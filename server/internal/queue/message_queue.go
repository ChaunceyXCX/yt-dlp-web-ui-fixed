package queue

import (
	"context"
	"errors"
	"log/slog"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/downloaders"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/metadata"
)

// DownloadStore is the subset of the kv store the queue needs to register a
// task it creates itself (automatic fallback), without importing kv (which
// imports this package).
type DownloadStore interface {
	Set(d downloaders.Downloader) string
}

type MessageQueue struct {
	concurrency   int
	downloadQueue chan downloaders.Downloader
	metadataQueue chan downloaders.Downloader
	store         DownloadStore
	ctx           context.Context
	cancel        context.CancelFunc
}

// SetStore registers the task store so that tasks created by the queue itself
// (fallback) show up in the task list.
func (m *MessageQueue) SetStore(s DownloadStore) { m.store = s }

func NewMessageQueue() (*MessageQueue, error) {
	qs := config.Instance().Server.QueueSize
	if qs <= 0 {
		return nil, errors.New("invalid queue size")
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &MessageQueue{
		concurrency:   qs,
		downloadQueue: make(chan downloaders.Downloader, qs*2),
		metadataQueue: make(chan downloaders.Downloader, qs*4),
		ctx:           ctx,
		cancel:        cancel,
	}, nil
}

// Publish download job
func (m *MessageQueue) Publish(d downloaders.Downloader) {
	d.SetPending(true)

	select {
	case m.downloadQueue <- d:
		slog.Info("published download", slog.String("id", d.GetId()))
	case <-m.ctx.Done():
		slog.Warn("queue stopped, dropping download", slog.String("id", d.GetId()))
	}
}

// Workers: download + metadata
func (m *MessageQueue) SetupConsumers() {
	// N parallel workers for downloadQueue
	for i := 1; i < m.concurrency+1; i++ {
		go m.downloadWorker(i)
	}

	// 1 serial worker for metadata
	go m.metadataWorker()
}

// Worker dei download
func (m *MessageQueue) downloadWorker(workerId int) {
	slog.Info("download worker spawned", slog.Int("worker", workerId))

	for {
		select {
		case <-m.ctx.Done():
			return
		case p := <-m.downloadQueue:
			if p == nil {
				continue
			}
			if p.IsCompleted() {
				continue
			}

			slog.Info("download worker starting download",
				slog.Int("worker", workerId),
				slog.String("id", p.GetId()),
			)

			m.metadataQueue <- p
			slog.Info("queued for metadata", slog.String("id", p.GetId()))

			// a rejected argument set (or a missing binary) must surface as a
			// failed task instead of leaving it pending forever
			if err := p.Start(); err != nil {
				slog.Error("download failed",
					slog.String("id", p.GetId()),
					slog.String("url", p.GetUrl()),
					slog.String("err", err.Error()),
				)

				p.SetPending(false)
				p.SetProgress(internal.DownloadProgress{Status: internal.StatusErrored})

				m.tryGalleryDlFallback(p)
			}
		}
	}
}

// tryGalleryDlFallback re-queues a failed yt-dlp task with gallery-dl when the
// failure means "yt-dlp cannot handle this url" (Instagram profile, image only
// post, unsupported url shape) and nothing was downloaded.
func (m *MessageQueue) tryGalleryDlFallback(p downloaders.Downloader) {
	g, ok := p.(*downloaders.GenericDownloader)
	if !ok || !g.Auto {
		return
	}

	if !downloaders.ShouldFallbackToGalleryDl(g.LastError(), g.SavedFilePath()) {
		return
	}

	if m.store == nil {
		slog.Warn("gallery-dl fallback skipped: no task store registered")
		return
	}

	g.AppendErrorNote("已自动改用 gallery-dl 重新排队")

	// yt-dlp arguments are meaningless for gallery-dl: start from its defaults
	next := downloaders.NewGalleryDlDownload(g.GetUrl(), nil)

	if id := m.store.Set(next); id == "" {
		slog.Warn("gallery-dl fallback could not register the task")
		return
	}

	slog.Info("retrying with gallery-dl",
		slog.String("url", g.GetUrl()),
		slog.String("previous_id", g.GetId()),
		slog.String("id", next.GetId()),
	)

	m.Publish(next)
}

func (m *MessageQueue) metadataWorker() {
	slog.Info("metadata worker spawned", slog.Int("worker", 1))

	for {
		select {
		case <-m.ctx.Done():
			return
		case p := <-m.metadataQueue:
			if p == nil {
				continue
			}

			slog.Info("metadata worker started",
				slog.String("id", p.GetId()),
			)

			if p.IsCompleted() {
				slog.Warn("metadata skipped, illegal state",
					slog.String("id", p.GetId()),
				)
				continue
			}

			slog.Info("metadata worker started", slog.String("id", p.GetId()))
			p.SetMetadata(metadata.DefaultFetcher)
		}
	}
}

func (m *MessageQueue) Stop() {
	m.cancel()
	close(m.downloadQueue)
	close(m.metadataQueue)
}
