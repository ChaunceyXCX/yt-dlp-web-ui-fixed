package updater

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
)

// runner executes a command and returns its combined output.
type runner func(name string, args ...string) ([]byte, error)

func execRunner(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

// runCommand is a seam so that the update logic can be tested without touching
// the host (or the real yt-dlp binary).
var runCommand runner = execRunner

// PythonEnvVar overrides the interpreter used for the pip fallback.
const PythonEnvVar = "YTDLP_WEBUI_PYTHON"

// UpdateExecutable updates yt-dlp to its latest release.
//
// `yt-dlp -U` only works for standalone release binaries. When yt-dlp is
// installed through pip (which is what the official Docker image does) it exits
// with
//
//	ERROR: You installed yt-dlp with pip or using the wheel from PyPi; Use that to update.
//
// and the update failed silently on every attempt, leaving a months old
// extractor set behind (Instagram and other fast moving sites then break).
// Detect that case and update through pip instead.
func UpdateExecutable() error {
	return updateExecutable(runCommand, config.Instance().Paths.DownloaderPath)
}

func updateExecutable(run runner, downloaderPath string) error {
	out, err := run(downloaderPath, "-U")
	if err == nil {
		return nil
	}

	combined := string(out) + " " + err.Error()

	if !isPipManaged(combined) {
		if len(out) == 0 {
			return fmt.Errorf("yt-dlp self update failed: %w", err)
		}
		return fmt.Errorf("yt-dlp self update failed: %w: %s", err, lastMeaningfulLine(string(out)))
	}

	interpreter := pythonInterpreter()

	pipOut, pipErr := run(interpreter, "-m", "pip", "install", "--upgrade", "--no-cache-dir", "yt-dlp")
	if pipErr != nil {
		return fmt.Errorf(
			"yt-dlp is managed by pip, and the pip based update through %q failed: %w: %s",
			interpreter, pipErr, lastMeaningfulLine(string(pipOut)),
		)
	}

	return nil
}

// isPipManaged reports whether the update output says that yt-dlp was installed
// as a pip package or wheel.
func isPipManaged(output string) bool {
	markers := []string{
		"installed yt-dlp with pip",
		"using the wheel from PyPi",
		"Use that to update",
		"You installed yt-dlp with pip",
	}

	for _, marker := range markers {
		if strings.Contains(output, marker) {
			return true
		}
	}

	return false
}

// pythonInterpreter returns the interpreter used to run pip.
func pythonInterpreter() string {
	if p := os.Getenv(PythonEnvVar); p != "" {
		return p
	}

	for _, candidate := range []string{"python3", "python"} {
		if _, err := exec.LookPath(candidate); err == nil {
			return candidate
		}
	}

	return "python3"
}

// lastMeaningfulLine strips the noise of a multi line error and returns its
// last non empty line, which is usually the actionable part.
func lastMeaningfulLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")

	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}

	return ""
}
