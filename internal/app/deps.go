package app

import (
	"errors"
	"io"
	"os"
	"os/exec"
	rt "runtime"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"mldy/internal/deps"
)

// DepsStatus is the startup dependency report the frontend acts on: missing
// installs, runtime upgrades, and pending yt-dlp updates.
type DepsStatus struct {
	YtDlpInstalled            bool             `json:"ytDlpInstalled"`
	FfmpegInstalled           bool             `json:"ffmpegInstalled"`
	Runtime                   string           `json:"runtime"`
	RuntimeFound              bool             `json:"runtimeFound"`
	RuntimeVersion            string           `json:"runtimeVersion,omitempty"`
	RuntimeRecommendedVersion string           `json:"runtimeRecommendedVersion,omitempty"`
	RuntimeRecommended        bool             `json:"runtimeRecommended"`
	RuntimeUpdateNeedsSudo    bool             `json:"runtimeUpdateNeedsSudo"`
	Update                    *deps.UpdateInfo `json:"update,omitempty"`
	UpdateAvailable           bool             `json:"updateAvailable"`
	SudoRequired              bool             `json:"sudoRequired"`
	UpdatesEnabled            bool             `json:"updatesEnabled"`
}

// DepsService exposes dependency detection, installation and updates.
// Install/update output is streamed to the frontend as "deps:log" events.
type DepsService struct {
	busy atomic.Bool
}

func NewDepsService() *DepsService {
	return &DepsService{}
}

// Check reports the current dependency state. Update checking is throttled
// internally to once per day.
func (d *DepsService) Check() DepsStatus {
	deps.SetOutput(io.Discard)
	defer deps.SetOutput(io.Discard)

	status := DepsStatus{}
	_, err := exec.LookPath("yt-dlp")
	status.YtDlpInstalled = err == nil
	_, err = exec.LookPath("ffmpeg")
	status.FfmpegInstalled = err == nil

	runtime, st, found := deps.DetectRuntime()
	status.Runtime = runtime
	status.RuntimeFound = found
	status.RuntimeVersion = st.Version
	status.RuntimeRecommendedVersion = st.RecommendedVersion
	status.RuntimeRecommended = st.MeetsRecommended
	status.RuntimeUpdateNeedsSudo = runtime == "deno" && deps.DenoUpdateNeedsSudo()

	if info, ok := deps.CheckUpdateAvailable(); ok {
		status.Update = &info
		status.UpdateAvailable = true
	}
	status.SudoRequired = deps.NeedsSudo()
	status.UpdatesEnabled = updaterEnabled
	return status
}

// eventWriter forwards each written line to the frontend as a "deps:log" event.
type eventWriter struct {
	app *application.App
}

func (w eventWriter) Write(p []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if line != "" {
			w.app.Event.Emit("deps:log", line)
		}
	}
	return len(p), nil
}

// streamOutput installs the event-streaming writer and returns a restore func.
func (d *DepsService) streamOutput() (restore func()) {
	deps.SetOutput(eventWriter{app: application.Get()})
	return func() { deps.SetOutput(io.Discard) }
}

// Install installs a dependency: "yt-dlp", "ffmpeg" or "deno".
// sudoPassword is required on Linux for package-manager installs run as non-root.
func (d *DepsService) Install(name string, sudoPassword string) error {
	if !d.busy.CompareAndSwap(false, true) {
		return errors.New("another dependency operation is already running")
	}
	defer d.busy.Store(false)
	defer d.streamOutput()()
	defer deps.SetSudoPassword("")

	if (name == "yt-dlp" || name == "ffmpeg") && deps.NeedsSudo() && sudoPassword == "" {
		return errors.New("sudo password is required to install " + name)
	}
	deps.SetSudoPassword(sudoPassword)

	var err error
	switch name {
	case "yt-dlp":
		err = deps.InstallYtDlp()
	case "ffmpeg":
		err = deps.InstallFfmpeg()
	case "deno":
		err = deps.InstallDeno()
	default:
		err = errors.New("unknown dependency: " + name)
	}
	if err != nil {
		return err
	}

	if name == "deno" && rt.GOOS == "windows" {
		restartSelf()
	}
	return nil
}

// Update updates a dependency: "yt-dlp", "ffmpeg" or a JS runtime name
// ("deno", "bun", "node").
func (d *DepsService) Update(name string, sudoPassword string) error {
	if !d.busy.CompareAndSwap(false, true) {
		return errors.New("another dependency operation is already running")
	}
	defer d.busy.Store(false)
	defer d.streamOutput()()
	defer deps.SetSudoPassword("")

	// ffmpeg and node always go through the distro package manager on Linux;
	// deno only when its binary is package-managed. yt-dlp tries its own
	// updater first and only falls back to sudo.
	needsSudo := name == "ffmpeg" || name == "node" ||
		(name == "deno" && deps.DenoUpdateNeedsSudo())
	if rt.GOOS == "linux" && needsSudo && deps.NeedsSudo() && sudoPassword == "" {
		return errors.New("sudo password is required to update " + name)
	}
	deps.SetSudoPassword(sudoPassword)

	var err error
	switch name {
	case "yt-dlp":
		err = deps.UpdateYtDlp()
	case "ffmpeg":
		err = deps.UpdateFfmpeg()
	case "deno", "bun", "node":
		err = deps.UpdateRuntime(name)
	default:
		err = errors.New("unknown dependency: " + name)
	}
	if err != nil {
		return err
	}

	if rt.GOOS == "windows" && (name == "deno" || name == "bun" || name == "node") {
		restartSelf()
	}
	return nil
}

// restartSelf re-executes the current binary with the same arguments and
// exits. Used on Windows after installs/updates so the new PATH is picked up.
func restartSelf() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, os.Args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
	os.Exit(0)
}

// Quit exits the application. Used when the user declines a mandatory
// dependency install — the app cannot function without yt-dlp.
func (d *DepsService) Quit() {
	if a := application.Get(); a != nil {
		a.Quit()
	}
}
