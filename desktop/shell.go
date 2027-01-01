package desktop

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/Serajian/kandoo/app"
	"github.com/Serajian/kandoo/core"
	"github.com/Serajian/kandoo/desktop/callwin"
	"github.com/Serajian/kandoo/desktop/macaccess"
	"github.com/Serajian/kandoo/desktop/macsound"
)

// shell is the Mac around the app: windows, menu bar, dialogs, notifications.
type shell struct {
	wails   *application.App
	ui      *UI
	log     *slog.Logger
	exe     string // this program
	quietly string // a file that says: start without a window

	main, popover *application.WebviewWindow
	tray          *application.SystemTray
	opened        atomic.Bool // the main window is there, also when others cover it: IsVisible says no then
	wanted        atomic.Bool // the popover was opened by a click
	dock          *dock.DockService
	notes         *notifications.NotificationService // nil outside of a bundle
	updates       bool                               // the updater is set up

	inCall atomic.Bool
	missed missed

	mu         sync.Mutex
	categories map[string]bool
	hush       context.CancelFunc // while it rings
	call       context.Context    // while there is a call, else nil
	hangUp     context.CancelFunc // ends it
}

var _ app.Shell = (*shell)(nil)

// inBundle: the system offers notifications and the login item only to an .app.
func (s *shell) inBundle() bool { return strings.HasSuffix(filepath.Dir(s.exe), ".app/Contents/MacOS") }

func (s *shell) windows(quiet bool) {
	s.main = s.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "Kandoo", Width: 1180, Height: 780, MinWidth: 860, MinHeight: 560, URL: "/", Hidden: quiet, EnableFileDrop: true,
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHidden, InvisibleTitleBarHeight: 38,
			WebviewPreferences: application.MacWebviewPreferences{FullscreenEnabled: application.Enabled}}, // a shared screen in a call
		// Only our own page runs here. The system still asks the user.
		Permissions: map[application.PermissionType]application.Permission{application.PermissionMicrophone: application.PermissionAllow, application.PermissionCamera: application.PermissionAllow},
	})
	s.popover = s.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "popover", Title: "Kandoo", Width: 380, Height: 500, URL: "/#popover", Hidden: true,
		Frameless: true, AlwaysOnTop: true, DisableResize: true, HideOnFocusLost: true, HideOnEscape: true,
	})
	s.main.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		s.wails.Event.Emit("dropped", sendable(e.Context().DroppedFiles()))
	})
	// The page is there now. It says so again when it is loaded anew.
	var once sync.Once
	s.main.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeSync(func() {
				if !callwin.Allow(s.main.NativeWindow()) {
					s.log.Warn("a call gets no window of its own")
				}
			})
		})
	})
	// Kandoo lives in the menu bar. Closing the window only puts it away.
	s.main.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		s.opened.Store(false)
		s.main.Hide()
		s.rest("")
	})
	s.opened.Store(!quiet)
	// A click on the Dock shows every hidden window, and the popover is not meant.
	s.main.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) { s.opened.Store(true) })
	s.popover.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		if !s.wanted.Swap(false) {
			s.popover.Hide()
		}
	})
	s.tray = s.wails.SystemTray.New()
	s.tray.SetTemplateIcon(trayIcon)
	s.tray.SetTooltip("Kandoo")
	s.tray.AttachWindow(s.popover).WindowOffset(6)
	s.tray.OnClick(func() {
		if s.popover.IsVisible() {
			s.popover.Hide()
			return
		}
		s.wanted.Store(true)
		s.tray.ShowWindow()
	})
}

// rest leaves the Dock when the last window is away. closing is one that still counts as open.
func (s *shell) rest(closing string) {
	if s.opened.Load() || len(s.parts(closing)) > 0 {
		return
	}
	s.dock.HideAppIcon()
	s.renew(closing)
}

/* ---------- windows of their own ---------- */

// A part of a project or role in a window of its own is the page of Kandoo once
// more, with nothing else on it. The name of the window says which part it is.
const partName = "part "

var partPage = regexp.MustCompile(`^(project|role)/[\w-]+/(msg|set|jobs|card|rset|job|page):[\w-]+(/\w+)?$`)

func (s *shell) openPart(part, title string) error {
	if !partPage.MatchString(part) {
		return fmt.Errorf("open a window for %q: %w", part, core.ErrInvalid)
	}
	if w, ok := s.wails.Window.GetByName(partName + part); ok {
		w.UnMinimise()
		w.Show().Focus()
		return nil
	}
	x, y := s.main.Position()
	step := 36 * (len(s.parts("")) + 1) // none lies right on another
	w := s.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: partName + part, Title: title, Width: 760, Height: 680, MinWidth: 420, MinHeight: 360, URL: "/#win/" + part,
		InitialPosition: application.WindowXY, X: x + step, Y: y + step,
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHidden, InvisibleTitleBarHeight: 38},
	})
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { w.SetZoom(s.main.GetZoom()) }) // Wails leaves the option out on a Mac
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { s.rest(partName + part) })
	return nil
}

func (s *shell) closePart(part string) {
	if w, ok := s.wails.Window.GetByName(partName + part); ok {
		w.Close()
	}
}

// parts lists the windows of their own, without the one named but.
func (s *shell) parts(but string) []application.Window {
	return slices.DeleteFunc(s.wails.Window.GetAll(), func(w application.Window) bool {
		return !strings.HasPrefix(w.Name(), partName) || w.Name() == but
	})
}

func (s *shell) zoom(factor float64) {
	s.main.SetZoom(factor)
	for _, w := range s.parts("") {
		w.SetZoom(factor)
	}
}

// front is the window that a dialog belongs to.
func (s *shell) front() application.Window {
	if w := s.wails.Window.Current(); w != nil && strings.HasPrefix(w.Name(), partName) {
		return w
	}
	return s.main
}

// Dropped is what the user let go over a chat.
type Dropped struct {
	Files  []string
	Others bool // there was something else too, such as a folder
}

func sendable(paths []string) Dropped {
	var d Dropped
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			d.Files = append(d.Files, p)
		} else {
			d.Others = true
		}
	}
	return d
}

// show brings the window up, on a page or on a message when one is named.
func (s *shell) show(page string) {
	s.popover.Hide()
	s.dock.ShowAppIcon()
	s.opened.Store(true)
	s.main.UnMinimise()
	s.main.Show().Focus()
	if page != "" {
		s.wails.Event.Emit("page", page)
	}
}

func (s *shell) OpenURL(url string) error { return s.wails.Browser.OpenURL(url) }
func (s *shell) Reveal(path string) error { return s.wails.Env.OpenFileManager(path, true) }
func (s *shell) Copy(text string)         { s.wails.Clipboard.SetText(text) }

func (s *shell) PickFolder() (string, error) {
	return s.wails.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).AttachToWindow(s.front()).PromptForSingleSelection()
}

func (s *shell) PickFiles() ([]string, error) {
	return s.wails.Dialog.OpenFile().CanChooseFiles(true).AttachToWindow(s.front()).PromptForMultipleSelection()
}

func (s *shell) PickBackup() (string, error) {
	return s.wails.Dialog.OpenFile().CanChooseFiles(true).AddFilter("Kandoo", "*.kandoo-backup").AttachToWindow(s.front()).PromptForSingleSelection()
}

func (s *shell) SaveAs(name string) (string, error) {
	return s.wails.Dialog.SaveFile().SetFilename(name).AttachToWindow(s.front()).PromptForSingleSelection()
}

func (s *shell) Badge(waiting int, trouble bool) {
	if s.tray == nil {
		return // before the first window
	}
	label := ""
	if waiting > 0 {
		label = strconv.Itoa(waiting)
	}
	if trouble {
		label += "!"
	}
	s.tray.SetLabel(label)
}

// Calling rings, and keeps an update from ending the app in the middle of a call.
// What listens to the Mac for a call stops with it.
func (s *shell) Calling(rings, busy bool) {
	s.inCall.Store(busy)
	if !busy {
		s.Sharing(false) // the page may be gone
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if busy && s.call == nil {
		s.call, s.hangUp = context.WithCancel(context.Background())
	}
	if !busy && s.call != nil {
		s.hangUp()
		s.call, s.hangUp = nil, nil
	}
	if s.hush != nil && !rings {
		s.hush()
		s.hush = nil
	}
	if rings && s.hush == nil {
		var ctx context.Context
		ctx, s.hush = context.WithCancel(context.Background())
		go s.ring(ctx)
	}
}

func (s *shell) during() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.call
}

func (s *shell) ring(ctx context.Context) {
	sound := filepath.Join(filepath.Dir(s.quietly), "ring.m4a") // afplay needs a file
	if err := os.WriteFile(sound, ringing, 0o600); err != nil {
		s.log.Warn("write the ring", "error", err)
		sound = "/System/Library/Sounds/Submarine.aiff"
	}
	for ctx.Err() == nil {
		if err := exec.CommandContext(ctx, "/usr/bin/afplay", sound).Run(); err != nil && ctx.Err() == nil {
			s.log.Warn("ring", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(300 * time.Millisecond): // afplay adds a second of its own
		}
	}
}

/* ---------- notifications ---------- */

const yes, no = "yes", "no"

func (s *shell) Notify(n app.Note) {
	if s.notes == nil {
		return
	}
	s.missed.keep(n)
	o := notifications.NotificationOptions{ID: n.ID, Title: n.Title, Subtitle: n.Subtitle, Body: n.Body, Data: map[string]any{"message": n.Page}}
	send := s.notes.SendNotification
	if n.Decide {
		o.Data["message"], o.CategoryID = n.ID, s.category(n)
		send = s.notes.SendNotificationWithActions
	}
	if err := send(o); err != nil {
		s.log.Warn("send a notification", "error", err)
	}
}

// Sharing says whether the user shows the screen in a call. What came meanwhile
// comes again after it.
func (s *shell) Sharing(on bool) {
	if on {
		s.missed.start()
		return
	}
	s.missed.end(func(notes []app.Note) {
		for _, n := range notes {
			s.Notify(n)
		}
	})
}

// category is the pair of buttons under a notification, once per language.
func (s *shell) category(n app.Note) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := n.Yes + "|" + n.No
	if !s.categories[id] {
		err := s.notes.RegisterNotificationCategory(notifications.NotificationCategory{ID: id, Actions: []notifications.NotificationAction{
			{ID: yes, Title: n.Yes}, {ID: no, Title: n.No, Destructive: true},
		}})
		if err != nil {
			s.log.Warn("register the buttons of a notification", "error", err)
		}
		s.categories[id] = err == nil
	}
	return id
}

func (s *shell) Withdraw(id string) {
	s.missed.drop(id)
	if s.notes != nil {
		_ = s.notes.RemoveDeliveredNotification(id) // it may be gone already
	}
}

func (s *shell) answered(r notifications.NotificationResult) {
	if r.Error != nil {
		s.log.Warn("answer to a notification", "error", r.Error)
		return
	}
	id, _ := r.Response.UserInfo["message"].(string)
	switch {
	case id == "":
		s.show("all")
		return
	case r.Response.ActionIdentifier == no:
		s.show("no:" + id) // where the user can say why
		return
	case r.Response.ActionIdentifier != yes:
		s.show(id)
		return
	}
	args, _ := json.Marshal(struct{ ID string }{id}) // a string always marshals
	if s.ui.Call(context.Background(), "message.approve", args).Error != "" {
		s.show(id) // the message says what is the matter
	}
}

/* ---------- what the Mac allows ---------- */

// access leaves out what this Mac does not have or does not tell.
func (s *shell) access() []Access {
	all := []Access{}
	for _, k := range macaccess.Kinds {
		if k == macaccess.Notifications && !s.inBundle() || k == macaccess.Sound && !macsound.Can() {
			continue
		}
		if state := k.Get(); state != macaccess.Unknown {
			all = append(all, Access{Kind: k, State: state})
		}
	}
	return all
}

func (s *shell) openAccess(k macaccess.Kind) error {
	page := k.Settings(agentLabel)
	if page == "" {
		return fmt.Errorf("access to %q: %w", k, core.ErrNotFound)
	}
	return s.OpenURL(page)
}

/* ---------- start at login ---------- */

const agentLabel = "com.serajian.kandoo"

// OpenAtLogin writes a launch agent, because a login item of the system cannot
// be told to start without a window.
func (s *shell) OpenAtLogin(on bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist")
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	// The system runs a fresh download from a folder that is gone after it.
	if !s.inBundle() || strings.Contains(s.exe, "/AppTranslocation/") {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, launchAgent(s.exe), 0o644)
}

func launchAgent(exe string) []byte {
	var name strings.Builder
	_ = xml.EscapeText(&name, []byte(exe)) // a Builder does not fail
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key><array><string>%s</string><string>%s</string></array>
	<key>RunAtLoad</key><true/>
	<key>ProcessType</key><string>Interactive</string>
</dict></plist>
`, agentLabel, name.String(), quietFlag)
}

/* ---------- updates ---------- */

func (s *shell) CheckUpdate(ctx context.Context) (version, notes string, err error) {
	if !s.updates || s.wails.Updater.State() == updater.StateReady {
		return "", "", nil
	}
	r, err := s.wails.Updater.Check(ctx)
	if err != nil || r == nil {
		return "", "", plain(err)
	}
	return r.Version, r.Notes, nil
}

// InstallUpdate downloads the newer version and checks its signature. The swap
// needs a restart, which happens by itself while no window is open.
func (s *shell) InstallUpdate(ctx context.Context) error {
	if !s.updates {
		return nil
	}
	if err := s.wails.Updater.DownloadAndInstall(ctx); err != nil {
		return plain(err)
	}
	s.renew("")
	return nil
}

func (s *shell) renew(closing string) {
	if s.updates && s.wails.Updater.State() == updater.StateReady && !s.inCall.Load() && len(s.parts(closing)) == 0 && !s.opened.Load() && !s.popover.IsVisible() {
		if err := os.WriteFile(s.quietly, nil, 0o600); err != nil {
			s.log.Warn("mark a quiet restart", "error", err)
		}
		if err := s.Restart(context.Background()); err != nil {
			s.log.Warn("restart into the newer version", "error", err)
		}
	}
}

func (s *shell) Restart(ctx context.Context) error { return s.wails.Updater.Restart(ctx) }
