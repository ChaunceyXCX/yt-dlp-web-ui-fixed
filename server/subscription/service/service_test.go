package service

import (
	"context"
	"testing"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/subscription/data"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/subscription/domain"
)

type fakeRepo struct {
	stored *data.Subscription
}

func (f *fakeRepo) Submit(ctx context.Context, sub *data.Subscription) (*data.Subscription, error) {
	// the real repository assigns the id
	sub.Id = "generated-id"
	f.stored = sub
	return sub, nil
}

func (f *fakeRepo) List(ctx context.Context, start int64, limit int) (*[]data.Subscription, error) {
	return &[]data.Subscription{}, nil
}

func (f *fakeRepo) UpdateByExample(ctx context.Context, example *data.Subscription) error { return nil }
func (f *fakeRepo) Delete(ctx context.Context, id string) error                           { return nil }
func (f *fakeRepo) GetCursor(ctx context.Context, id string) (int64, error)               { return 0, nil }

type fakeRunner struct {
	submitted []*domain.Subscription
}

func (f *fakeRunner) Submit(sub *domain.Subscription) error {
	f.submitted = append(f.submitted, sub)
	return nil
}

func (f *fakeRunner) Spawner(ctx context.Context) {}
func (f *fakeRunner) StopTask(id string) error    { return nil }
func (f *fakeRunner) Recoverer()                  {}

func TestSubmitPassesThePersistedSubscription(t *testing.T) {
	repo := &fakeRepo{}
	runner := &fakeRunner{}

	svc := New(repo, runner)

	_, err := svc.Submit(context.Background(), &domain.Subscription{
		URL:    "https://www.instagram.com/hannazuki22/",
		Params: "",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(runner.submitted) != 1 {
		t.Fatalf("submitted = %d, want 1", len(runner.submitted))
	}

	// the runner needs the generated id: the per-subscription archive path is
	// derived from it
	if runner.submitted[0].Id != "generated-id" {
		t.Fatalf("runner received id %q, want generated-id", runner.submitted[0].Id)
	}

	if runner.submitted[0].CronExpr != "0 3 * * *" {
		t.Fatalf("default cron = %q, want a daily schedule", runner.submitted[0].CronExpr)
	}
}
