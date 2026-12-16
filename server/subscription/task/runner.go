package task

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/archive"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/downloaders"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/kv"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/queue"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/subscription/domain"
	"github.com/robfig/cron/v3"
)

type TaskRunner interface {
	Submit(subcription *domain.Subscription) error
	Spawner(ctx context.Context)
	StopTask(id string) error
	Recoverer()
}

type monitorTask struct {
	Done         chan struct{}
	Schedule     cron.Schedule
	Subscription *domain.Subscription
}

type CronTaskRunner struct {
	mq *queue.MessageQueue
	db *kv.Store

	tasks  chan monitorTask
	errors chan error

	running map[string]*monitorTask
}

func NewCronTaskRunner(mq *queue.MessageQueue, db *kv.Store) TaskRunner {
	return &CronTaskRunner{
		mq:      mq,
		db:      db,
		tasks:   make(chan monitorTask),
		errors:  make(chan error),
		running: make(map[string]*monitorTask),
	}
}

var argsSplitterRe = regexp.MustCompile(`(?mi)[^\s"']+|"([^"]*)"|'([^']*)'`)

func (t *CronTaskRunner) Submit(subcription *domain.Subscription) error {
	schedule, err := cron.ParseStandard(subcription.CronExpr)
	if err != nil {
		return err
	}

	job := monitorTask{
		Done:         make(chan struct{}),
		Schedule:     schedule,
		Subscription: subcription,
	}

	t.tasks <- job

	return nil
}

// Handles the entire lifecylce of a monitor job.
func (t *CronTaskRunner) Spawner(ctx context.Context) {
	for req := range t.tasks {
		t.running[req.Subscription.Id] = &req // keep track of the current job

		go func() {
			ctx, cancel := context.WithCancel(ctx) // inject into the job's context a cancellation singal
			fetcherEvents := t.doFetch(ctx, &req)  // retrieve the channel of events of the job

			for {
				select {
				case <-req.Done:
					slog.Info("stopping cron job and removing schedule", slog.String("url", req.Subscription.URL))
					cancel()
					return
				case <-fetcherEvents:
					slog.Info("finished monitoring channel", slog.String("url", req.Subscription.URL))
				}
			}
		}()
	}
}

// Stop a currently scheduled job
func (t *CronTaskRunner) StopTask(id string) error {
	task := t.running[id]
	if task != nil {
		t.running[id].Done <- struct{}{}
		delete(t.running, id)
	}
	return nil
}

// Start a fetcher and notify on a channel when a fetcher has completed
func (t *CronTaskRunner) doFetch(ctx context.Context, req *monitorTask) <-chan struct{} {
	completed := make(chan struct{})

	// generator func
	go func() {
		for {
			sleepFor := t.fetcher(ctx, req)
			completed <- struct{}{}

			time.Sleep(sleepFor)
		}
	}()

	return completed
}

// subscriptionArchivePath is the per-subscription gallery-dl download archive.
//
// gallery-dl records every post id it downloaded in that file and skips it on
// the next run: that is what makes a subscription update incremental (only new
// media is fetched, every day, without re-downloading old posts).
func subscriptionArchivePath(id string) (string, error) {
	base := config.Instance().Paths.LocalDatabasePath
	if base == "" {
		base = "."
	}

	dir := filepath.Join(base, "subscriptions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	return filepath.Join(dir, id+".archive"), nil
}

// scheduleGalleryDl queues a gallery-dl task for the subscription.
//
// Used for the URLs yt-dlp cannot enumerate (Instagram profiles, ...): gallery-dl
// walks the profile itself and, thanks to --download-archive, only pulls the
// posts that are not in the archive yet.
func (t *CronTaskRunner) scheduleGalleryDl(req *monitorTask, nextSchedule time.Duration) time.Duration {
	sub := req.Subscription

	archive, err := subscriptionArchivePath(sub.Id)
	if err != nil {
		t.errors <- err
		return nextSchedule
	}

	d := downloaders.NewGalleryDlDownload(sub.URL, argsSplitterRe.FindAllString(sub.Params, -1))
	if g, ok := d.(*downloaders.GalleryDlDownloader); ok {
		g.ArchivePath = archive
	}

	t.db.Set(d)     // give it an id
	t.mq.Publish(d) // send it to the message queue waiting to be processed

	slog.Info("subscription queued for gallery-dl",
		slog.String("url", sub.URL),
		slog.String("archive", archive),
		slog.Any("duration", nextSchedule),
	)

	return nextSchedule
}

// Perform the retrieval of the latest video of the channel.
// Returns a time.Duration containing the amount of time to the next schedule.
func (t *CronTaskRunner) fetcher(ctx context.Context, req *monitorTask) time.Duration {
	slog.Info("fetching latest video for channel", slog.String("channel", req.Subscription.URL))

	nextSchedule := time.Until(req.Schedule.Next(time.Now()))

	// Instagram profiles and the other URLs yt-dlp cannot enumerate go through
	// gallery-dl, which walks the profile and downloads only what is new
	if downloaders.PrefersGalleryDl(req.Subscription.URL) {
		return t.scheduleGalleryDl(req, nextSchedule)
	}

	cmd := exec.CommandContext(
		ctx,
		config.Instance().Paths.DownloaderPath,
		"-I1",
		"--flat-playlist",
		"--print", "webpage_url",
		req.Subscription.URL,
	)

	stdout, err := cmd.Output()
	if err != nil {
		t.errors <- err
		return time.Duration(0)
	}

	latestVideoURL := string(bytes.Trim(stdout, "\n"))

	// if the download exists there's not point in sending it into the message queue.
	exists, err := archive.DownloadExists(ctx, latestVideoURL)
	if exists && err == nil {
		return nextSchedule
	}

	// TODO: autoremove hook
	d := downloaders.NewGenericDownload(
		latestVideoURL,
		append(
			argsSplitterRe.FindAllString(req.Subscription.Params, -1),
			[]string{
				"--break-on-existing",
				"--download-archive",
				filepath.Join(config.Instance().Dir(), "archive.txt"),
			}...),
	)

	t.db.Set(d)     // give it an id
	t.mq.Publish(d) // send it to the message queue waiting to be processed

	slog.Info(
		"cron task runner next schedule",
		slog.String("url", req.Subscription.URL),
		slog.Any("duration", nextSchedule),
	)

	return nextSchedule
}

func (t *CronTaskRunner) Recoverer() {
	panic("unimplemented")
}
