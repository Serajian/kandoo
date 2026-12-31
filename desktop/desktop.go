// Package desktop is Kandoo as a Mac app: a window, an icon in the menu bar and
// notifications around the package app.
package desktop

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"

	"github.com/Serajian/kandoo/app"
	"github.com/Serajian/kandoo/cli"
	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/core/agent"
	"github.com/Serajian/kandoo/core/secrets"
	"github.com/Serajian/kandoo/core/speech"
	"github.com/Serajian/kandoo/core/tailnet"
	"github.com/Serajian/kandoo/desktop/macsound"
)

// Version is set by the build.
var Version = "0.0.0"

// Where newer versions come from, and the key they have to be signed with. The
// other half of the key is not in the repository.
var updateURL = "https://github.com/Serajian/homebrew-tap/releases/latest/download/update.json"

//go:embed icons/update.pub
var updateKey string

//go:embed sounds/ring.m4a
var ringing []byte

//go:embed icons/tray.png
var trayIcon []byte

const quietFlag = "-quiet" // start in the menu bar, without a window

func Main() int {
	dir, err := cli.DataDir()
	if err != nil {
		slog.Error("find the data folder", "error", err)
		return 1
	}
	logs := &app.Logs{Dir: strings.TrimRight(dir, "/") + " Logs"}
	log := slog.New(slog.NewMultiHandler(slog.NewTextHandler(os.Stderr, nil), logs.Handler()))
	if err := run(dir, log, logs); err != nil {
		log.Error("run Kandoo", "error", err)
		return 1
	}
	return 0
}

func run(dir string, log *slog.Logger, logs *app.Logs) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	pages, err := fs.Sub(files, "ui")
	if err != nil {
		return err
	}
	models := &speech.Store{Dir: dir + " Speech", HTTP: slowly()}
	s := &shell{log: log, exe: exe, quietly: filepath.Join(dir, "start-quietly"), dock: dock.New(), categories: map[string]bool{}}
	engine := os.DirFS(resource(exe, "speech"))
	assets, err := Assets(engine, os.DirFS(models.Dir), macSound(listen, s.during, log))
	if err != nil {
		return err
	}
	s.ui = &UI{shell: s}
	services := []application.Service{application.NewService(s.ui), application.NewService(s.dock)}
	if s.inBundle() {
		s.notes = notifications.New()
		// The answer comes on the main thread, and the Dock icon waits for that thread: together they end the program.
		s.notes.OnNotificationResponse(func(r notifications.NotificationResult) { go s.answered(r) })
		services = append(services, application.NewService(s.notes))
	}
	_, err = os.Stat(s.quietly)
	quiet := slices.Contains(os.Args[1:], quietFlag) || err == nil
	policy := application.ActivationPolicyRegular
	if quiet {
		policy = application.ActivationPolicyAccessory
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// While an update is put in place this program runs once more as a helper,
	// and New does not return then. So nothing may touch the data before it.
	s.wails = application.New(application.Options{
		Name: "Kandoo", Description: "Mailboxes for coding agents", Services: services, Assets: assets, Logger: log,
		Mac: application.MacOptions{ActivationPolicy: policy},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               agentLabel + "." + base64.RawURLEncoding.EncodeToString([]byte(dir)), // one per data folder
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { s.show("") },
		},
		OnShutdown: func() {
			if s.ui.host != nil {
				s.ui.host.HangUp()
			}
			cancel()
			log.Info("Kandoo stops")
			if s.ui.host != nil {
				if err := s.ui.host.Stop(); err != nil {
					log.Error("close the data", "error", err)
				}
			}
		},
	})
	_ = os.Remove(s.quietly) // only now, or the helper would take it from the new version
	log.Info("Kandoo starts", "version", Version, "quiet", quiet)
	if err := s.setUpdater(); err != nil {
		return err
	}
	menu := s.wails.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	s.wails.Menu.Set(menu)
	s.windows(quiet)

	s.ui.host, s.ui.err = app.Start(ctx, app.Config{
		Version: Version, Command: command(exe), Home: home, Lang: language(ctx), Shell: s, Log: log, Logs: logs, Speech: models, HearsMac: macsound.Can(),
		Secrets: func(test bool) core.Secrets { return secrets.Keychain{Service: keychain(dir, test)} },
		Network: func(dir, hostname string, changed func()) app.Network {
			return &tailnet.Net{Dir: filepath.Join(dir, "tailscale"), Hostname: hostname, Log: log, Changed: changed}
		},
		Changed:   func() { s.wails.Event.Emit("changed") },
		SignedOut: agent.SignedOut, OpenCommand: agent.OpenCommand,
		WriteCard: agent.WriteCard,
		AskGuide:  agent.AskGuide,
		Pages:     pages,
		Engine:    engine,
	}, dir)
	if s.ui.err != nil {
		log.Error("open the data", "error", s.ui.err)
		s.ui.host = nil
	}

	s.wails.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		if s.ui.host != nil {
			s.ui.host.OpenLink(e.Context().URL())
		}
		s.show("")
	})
	s.wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { go s.started(ctx) })
	return s.wails.Run()
}

func listen(ctx context.Context) (io.ReadCloser, int, error) {
	l, err := macsound.Listen(ctx)
	if err != nil {
		return nil, 0, err // a nil *Listener would not be a nil ReadCloser
	}
	return l, l.Rate, nil
}

// started does what needs the running app.
func (s *shell) started(ctx context.Context) {
	if s.notes != nil {
		if ok, err := s.notes.RequestNotificationAuthorization(); err != nil || !ok {
			s.log.Info("notifications are off", "error", err)
		}
	}
	if s.ui.host == nil {
		return
	}
	state, err := s.ui.host.State(ctx)
	if err != nil {
		s.log.Error("read the settings", "error", err)
		return
	}
	// On by default, and written anew at each start because the app may have moved.
	if state.Settings["open_at_login"] != "0" {
		if err := s.OpenAtLogin(true); err != nil {
			s.log.Warn("open at login", "error", err)
		}
	}
	if err := s.ui.host.TellUpdated(ctx); err != nil {
		s.log.Warn("tell of the newer version", "error", err)
	}
	s.ui.host.WatchUpdates(ctx)
}

func (s *shell) setUpdater() error {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(updateKey))
	if err != nil {
		return err
	}
	if !s.inBundle() || Version == "0.0.0" {
		return nil // a build for trying things out
	}
	from, err := endpoint.New(endpoint.Config{URL: updateURL, HTTPClient: slowly()})
	if err != nil {
		return err
	}
	s.updates = true
	return s.wails.Updater.Init(updater.Config{CurrentVersion: Version, Providers: []updater.Provider{from}, PublicKey: key, Window: updater.WindowNone})
}

// keychain names the place of the keys. Another data folder has its own, or it
// would overwrite those of the real one.
func keychain(dir string, test bool) string {
	name := "Kandoo"
	if os.Getenv("KANDOO_DIR") != "" {
		name += " " + dir
	}
	if test {
		name += " Test"
	}
	return name
}

// command finds the kandoo command.
func command(exe string) string { return resource(exe, filepath.Join("bin", "kandoo")) }

// resource finds a part of the app, or the one beside the program while developing.
func resource(exe, name string) string {
	in := filepath.Join(filepath.Dir(exe), "..", "Resources", name)
	if _, err := os.Stat(in); errors.Is(err, os.ErrNotExist) {
		return filepath.Join(filepath.Dir(exe), filepath.Base(name))
	}
	return in
}

func language(ctx context.Context) string {
	out, _ := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	return firstLanguage(string(out))
}

// firstLanguage reads a list like ("fa-IR", "en-US"). Kandoo knows two languages.
func firstLanguage(list string) string {
	first, _, _ := strings.Cut(strings.Trim(list, "( \n"), ",")
	if strings.HasPrefix(strings.Trim(cmp.Or(first, "en"), "\" \n"), "fa") {
		return "fa"
	}
	return "en"
}
