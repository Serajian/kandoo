package desktop

import (
	"context"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Serajian/kandoo/app"
	"github.com/Serajian/kandoo/desktop/macaccess"
)

//go:embed ui
var files embed.FS

// UI is what the pages can call.
type UI struct {
	host  *app.Host
	err   error // why there is no host
	shell *shell
}

func (u *UI) State(ctx context.Context) (app.State, error) {
	if u.host == nil {
		return app.State{}, u.err
	}
	return u.host.State(ctx)
}

func (u *UI) Call(ctx context.Context, method string, args json.RawMessage) app.Answer {
	if u.host == nil {
		return app.Reply(nil, u.err)
	}
	return app.Reply(u.host.Call(ctx, method, args))
}

func (u *UI) ShowWindow(page string) { u.shell.show(page) }

// OpenWindow gives a part of a project or role a window of its own, CloseWindow
// takes it away.
func (u *UI) OpenWindow(part, title string) error { return u.shell.openPart(part, title) }
func (u *UI) CloseWindow(part string)             { u.shell.closePart(part) }

func (u *UI) Zoom(factor float64) { u.shell.zoom(factor) }
func (u *UI) HidePopover()        { u.shell.popover.Hide() }
func (u *UI) Sharing(on bool)     { u.shell.Sharing(on) }
func (u *UI) Quit()               { u.shell.wails.Quit() }

// Access is what the user lets Kandoo do on this Mac.
type Access struct {
	Kind  macaccess.Kind
	State macaccess.State
}

func (u *UI) Access() []Access { return u.shell.access() }

// AskAccess comes back when the user has answered the Mac.
func (u *UI) AskAccess(kind macaccess.Kind) { kind.Ask() }

func (u *UI) OpenAccess(kind macaccess.Kind) error { return u.shell.openAccess(kind) }

// Assets serves the pages. Messages come from other people, so the pages may
// load nothing from outside and run no script but their own. A blob: is made by
// the page itself, from the pictures and recordings of a chat. Speech becomes
// text in WebAssembly: the engine comes with the app, the models are what the
// user installed. The sound of the Mac goes through a page into a call.
func Assets(engine, models fs.FS, sound http.Handler) (application.AssetOptions, error) {
	pages, err := fs.Sub(files, "ui")
	const policy = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src blob:; object-src 'none'; base-uri 'none'; form-action 'none'"
	return application.AssetOptions{
		Handler:        application.AssetFileServerFS(pages),
		DisableLogging: true,
		Middleware: func(next http.Handler) http.Handler {
			mux := http.NewServeMux()
			mux.Handle("/", next)
			mux.Handle("GET /speech/engine/", http.StripPrefix("/speech/engine/", http.FileServerFS(engine)))
			mux.Handle("GET /sound/mac", sound)
			mux.Handle("GET /speech/", http.StripPrefix("/speech/", http.FileServerFS(models)))
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Security-Policy", policy)
				mux.ServeHTTP(w, r)
			})
		},
	}, err
}

// macSound streams what the Mac plays for as long as the page reads, and no longer
// than the call. during is nil when there is none.
func macSound(listen func(context.Context) (io.ReadCloser, int, error), during func() context.Context, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := during()
		if call == nil {
			http.Error(w, "there is no call", http.StatusConflict)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		defer context.AfterFunc(call, cancel)()
		sound, rate, err := listen(ctx)
		if err != nil {
			log.Warn("send the sound of the Mac", "error", err)
			http.Error(w, "the Mac gives no sound", http.StatusInternalServerError)
			return
		}
		defer sound.Close()
		log.Info("the sound of the Mac goes into the call", "rate", rate)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Sound-Rate", strconv.Itoa(rate))
		w.WriteHeader(http.StatusOK) // before the first sound, which may take a while
		_, err = io.Copy(w, sound)
		if ctx.Err() != nil {
			err = nil // the page has enough, or the call is over
		}
		log.Info("the sound of the Mac stops", "error", err)
	})
}
