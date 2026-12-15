package updater

import (
	"errors"
	"strings"
	"testing"
)

type call struct {
	name string
	args []string
}

func fakeRunner(results []struct {
	out []byte
	err error
}) (runner, *[]call) {
	calls := &[]call{}
	i := 0

	return func(name string, args ...string) ([]byte, error) {
		*calls = append(*calls, call{name: name, args: args})

		if i >= len(results) {
			return nil, errors.New("unexpected call")
		}

		r := results[i]
		i++

		return r.out, r.err
	}, calls
}

func TestUpdateSelfUpdateSucceeds(t *testing.T) {
	run, calls := fakeRunner([]struct {
		out []byte
		err error
	}{{out: []byte("yt-dlp is up to date"), err: nil}})

	if err := updateExecutable(run, "/bin/yt-dlp"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(*calls) != 1 || (*calls)[0].name != "/bin/yt-dlp" || (*calls)[0].args[0] != "-U" {
		t.Fatalf("unexpected calls: %+v", *calls)
	}
}

func TestUpdateFallsBackToPip(t *testing.T) {
	run, calls := fakeRunner([]struct {
		out []byte
		err error
	}{
		{
			out: []byte("ERROR: You installed yt-dlp with pip or using the wheel from PyPi; Use that to update."),
			err: errors.New("exit status 1"),
		},
		{out: []byte("Successfully installed yt-dlp-2026.12.1"), err: nil},
	})

	if err := updateExecutable(run, "/usr/local/bin/yt-dlp"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(*calls) != 2 {
		t.Fatalf("expected 2 calls, got %+v", *calls)
	}

	pipCall := (*calls)[1]

	if pipCall.args[0] != "-m" || pipCall.args[1] != "pip" || pipCall.args[2] != "install" {
		t.Fatalf("expected a pip install call, got %+v", pipCall)
	}

	if !strings.Contains(strings.Join(pipCall.args, " "), "yt-dlp") {
		t.Fatalf("pip call should target yt-dlp, got %+v", pipCall)
	}
}

func TestUpdatePropagatesUnrecoverableError(t *testing.T) {
	run, calls := fakeRunner([]struct {
		out []byte
		err error
	}{{out: []byte("ERROR: Unable to update: network unreachable"), err: errors.New("exit status 1")}})

	err := updateExecutable(run, "/bin/yt-dlp")
	if err == nil {
		t.Fatal("expected an error")
	}

	if len(*calls) != 1 {
		t.Fatalf("pip must not be invoked, calls: %+v", *calls)
	}

	if !strings.Contains(err.Error(), "network unreachable") {
		t.Fatalf("error should carry the yt-dlp output, got: %v", err)
	}
}

func TestUpdatePipFailureIsReported(t *testing.T) {
	run, _ := fakeRunner([]struct {
		out []byte
		err error
	}{
		{
			out: []byte("You installed yt-dlp with pip"),
			err: errors.New("exit status 1"),
		},
		{out: []byte("ERROR: Could not find an activated virtualenv"), err: errors.New("exit status 1")},
	})

	err := updateExecutable(run, "/bin/yt-dlp")
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "pip based update") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIsPipManaged(t *testing.T) {
	if !isPipManaged("You installed yt-dlp with pip or using the wheel from PyPi") {
		t.Fatal("expected pip install to be detected")
	}

	if isPipManaged("ERROR: HTTP Error 404") {
		t.Fatal("unexpected detection")
	}
}
