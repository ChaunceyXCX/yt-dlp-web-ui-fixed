package twitch

import (
	"context"
	"fmt"
	"iter"
	"log/slog"
	"maps"
	"path/filepath"
	"sync"
	"time"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/downloaders"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/kv"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/pipes"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal/queue"

	bolt "go.etcd.io/bbolt"
)

var bucket = []byte("twitch-monitor")

// maxPollBackoff caps the exponential backoff applied to a channel whose poll
// keeps failing (wrong credentials, revoked app, Twitch outage).
const maxPollBackoff = time.Hour

// pollFailure tracks the consecutive failures of a single monitored channel.
type pollFailure struct {
	attempts    int
	nextAttempt time.Time
}

type Monitor struct {
	liveChannel           chan *StreamInfo
	monitored             map[string]*Client
	lastState             map[string]bool
	failures              map[string]*pollFailure
	interval              time.Duration
	missingCredsWarned    bool
	mu                    sync.RWMutex
	db                    *bolt.DB
	authenticationManager *AuthenticationManager
}

func NewMonitor(authenticationManager *AuthenticationManager, db *bolt.DB) *Monitor {
	db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucket)
		return err
	})

	return &Monitor{
		liveChannel:           make(chan *StreamInfo, 16),
		monitored:             make(map[string]*Client),
		lastState:             make(map[string]bool),
		failures:              make(map[string]*pollFailure),
		interval:              time.Minute * 5,
		authenticationManager: authenticationManager,
		db:                    db,
	}
}

func (m *Monitor) Add(user string) {
	m.mu.Lock()
	m.monitored[user] = NewTwitchClient(m.authenticationManager)
	delete(m.failures, user)
	m.mu.Unlock()

	m.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		//TODO: the empty byte array will be replaced with configs per user
		err := b.Put([]byte(user), []byte(""))
		return err
	})

	slog.Info("added user to twitch monitor", slog.String("user", user))
}

// inCooldown reports whether the channel is still backing off after a failure.
// recordPoll updates the failure bookkeeping of a channel.
//
// Only the first failure of a streak (and every doubling afterwards) is logged
// at error level: a permanently broken configuration used to print one error
// every 5 minutes forever, drowning every other message in the journal.
func (m *Monitor) recordPoll(user string, err error, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err == nil {
		if _, failing := m.failures[user]; failing {
			slog.Info("polling recovered", slog.String("user", user))
			delete(m.failures, user)
		}
		return
	}

	failure, ok := m.failures[user]
	if !ok {
		failure = &pollFailure{}
		m.failures[user] = failure
	}

	failure.attempts++

	backoff := m.interval
	for i := 1; i < failure.attempts && backoff < maxPollBackoff; i++ {
		backoff *= 2
	}
	if backoff > maxPollBackoff {
		backoff = maxPollBackoff
	}
	failure.nextAttempt = now.Add(backoff)

	// 1, 2, 4, 8 ... : log the streak, then go quiet until the next milestone
	if failure.attempts&(failure.attempts-1) == 0 {
		slog.Error("polling failed",
			slog.String("user", user),
			slog.Int("consecutive_failures", failure.attempts),
			slog.Duration("next_attempt_in", backoff),
			slog.Any("err", err),
		)
		return
	}

	slog.Debug("polling still failing",
		slog.String("user", user),
		slog.Int("consecutive_failures", failure.attempts),
		slog.Any("err", err),
	)
}

func (m *Monitor) Monitor(ctx context.Context, interval time.Duration, handler func(user string) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	m.mu.Lock()
	m.interval = interval
	m.mu.Unlock()

	for {
		select {
		case <-ticker.C:
			m.pollAll()
		case stream := <-m.liveChannel:
			wasLive := m.lastState[stream.UserName]
			if stream.IsLive && !wasLive {
				slog.Info("stream went live", slog.String("user", stream.UserName))
				if err := handler(stream.UserName); err != nil {
					slog.Error("handler failed", slog.String("user", stream.UserName), slog.Any("err", err))
				}
			}
			m.lastState[stream.UserName] = stream.IsLive

		case <-ctx.Done():
			slog.Info("stopping twitch monitor")
			return
		}
	}
}

// pollAll polls every monitored channel, honouring the per channel backoff.
func (m *Monitor) pollAll() {
	m.mu.RLock()
	count := len(m.monitored)
	m.mu.RUnlock()

	if count == 0 {
		return
	}

	if !m.authenticationManager.HasCredentials() {
		m.mu.Lock()
		warned := m.missingCredsWarned
		m.missingCredsWarned = true
		m.mu.Unlock()

		if !warned {
			slog.Warn("twitch client_id/client_secret are not configured, live monitoring is disabled",
				slog.Int("monitored_channels", count),
			)
		}
		return
	}

	type job struct {
		user   string
		client *Client
	}

	jobs := make([]job, 0, count)

	m.mu.RLock()
	for user, client := range m.monitored {
		if m.inCooldownLocked(user, time.Now()) {
			continue
		}
		jobs = append(jobs, job{user: user, client: client})
	}
	m.mu.RUnlock()

	for _, j := range jobs {
		go func(user string, client *Client) {
			err := client.PollStream(user, m.liveChannel)
			m.recordPoll(user, err, time.Now())
		}(j.user, j.client)
	}
}

// inCooldown reports whether the channel is still backing off after a failure.
func (m *Monitor) inCooldown(user string, now time.Time) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.inCooldownLocked(user, now)
}

// inCooldownLocked is the lock free variant of inCooldown, for callers that
// already hold the read lock.
func (m *Monitor) inCooldownLocked(user string, now time.Time) bool {
	failure, ok := m.failures[user]
	if !ok {
		return false
	}

	return now.Before(failure.nextAttempt)
}

func (m *Monitor) GetMonitoredUsers() iter.Seq[string] {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return maps.Keys(m.monitored)
}

func (m *Monitor) DeleteUser(user string) {
	m.mu.Lock()
	delete(m.monitored, user)
	delete(m.lastState, user)
	delete(m.failures, user)
	m.mu.Unlock()

	m.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		err := b.Delete([]byte(user))
		return err
	})
}

func DEFAULT_DOWNLOAD_HANDLER(db *kv.Store, mq *queue.MessageQueue) func(user string) error {
	return func(user string) error {
		var (
			url      = fmt.Sprintf("https://www.twitch.tv/%s", user)
			filename = filepath.Join(
				config.Instance().Paths.DownloadPath,
				fmt.Sprintf("%s (live) %s", user, time.Now().Format(time.ANSIC)),
			)
			ext  = ".webm"
			path = filename + ext
		)

		d := downloaders.NewLiveStreamDownloader(url, []pipes.Pipe{
			&pipes.Transcoder{
				Args: []string{
					"-c:a", "libopus",
					"-c:v", "libsvtav1",
					"-crf", "30",
					"-preset", "7",
				},
			},
			&pipes.FileWriter{
				Path:    path,
				IsFinal: true,
			},
		})

		db.Set(d)
		mq.Publish(d)
		return nil
	}
}

func (m *Monitor) Restore() error {
	var users []string

	m.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		return b.ForEach(func(k, v []byte) error {
			users = append(users, string(k))
			return nil
		})
	})

	m.monitored = make(map[string]*Client)
	for _, user := range users {
		m.monitored[user] = NewTwitchClient(m.authenticationManager)
	}

	return nil
}
