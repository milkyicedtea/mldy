package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	rt "runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	updateRepository    = "milkyicedtea/mldy"
	updaterStartupDelay = 3 * time.Second
)

// updaterEnabled reports whether the running build/install supports in-app
// updates. It is false for dev builds and for non-AppImage Linux installs.
var updaterEnabled bool

// SetupUpdater configures the Wails updater and schedules a startup check.
// Linux self-updates only when running from an AppImage; deb/rpm/AUR installs
// are managed by the system package manager and get no updater.
func SetupUpdater(a *application.App, version string) error {
	updaterEnabled = false
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if !updatesSupported(version) {
		return nil
	}

	gh, err := github.New(github.Config{
		Repository:    updateRepository,
		ChecksumAsset: "SHA256SUMS",
	})
	if err != nil {
		return err
	}

	if err := a.Updater.Init(updater.Config{
		CurrentVersion: version,
		Providers:      []updater.Provider{gh},
		Window: &updater.BuiltinWindow{
			Options: updater.WindowOptions{Title: "Update mldy"},
		},
	}); err != nil {
		return err
	}

	updaterEnabled = true
	go checkForUpdatesOnStartup(a)
	return nil
}

func updatesSupported(version string) bool {
	if version == "" || version == "dev" || version == "(devel)" {
		return false
	}
	if rt.GOOS == "linux" {
		return isAppImage()
	}
	return true
}

// isAppImage mirrors the Wails updater's own check: APPIMAGE names the
// writable image file and APPDIR the mount the running executable lives in.
func isAppImage() bool {
	img, mount := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	if img == "" || mount == "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if !strings.HasPrefix(exe, filepath.Clean(mount)+string(os.PathSeparator)) {
		return false
	}
	info, err := os.Stat(img)
	return err == nil && info.Mode().IsRegular()
}

// checkForUpdatesOnStartup probes silently and only opens the updater window
// when a newer release exists, so up-to-date launches never show a dialog.
func checkForUpdatesOnStartup(a *application.App) {
	time.Sleep(updaterStartupDelay)
	ctx := context.Background()
	rel, err := a.Updater.Check(ctx)
	if err != nil || rel == nil {
		return
	}
	if err := a.Updater.CheckAndInstall(ctx); err != nil {
		log.Printf("update: %v", err)
	}
}

// CheckForUpdates opens the updater window and checks/downloads the latest
// release. Used by the manual "Check for updates" action in Settings.
func (d *DepsService) CheckForUpdates() error {
	a := application.Get()
	if a == nil {
		return errors.New("application not ready")
	}
	if !updaterEnabled {
		return errors.New("updates are only available for AppImage and installed builds")
	}
	return a.Updater.CheckAndInstall(context.Background())
}
