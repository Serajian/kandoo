package desktop

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Serajian/kandoo/app"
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
func (u *UI) Zoom(factor float64)    { u.shell.main.SetZoom(factor) }
func (u *UI) HidePopover()           { u.shell.popover.Hide() }
func (u *UI) Quit()                  { u.shell.wails.Quit() }

// Assets serves the pages. Messages come from other people, so the pages may
// load nothing from outside and run no script but their own. A blob: is made by
// the page itself, from the pictures and recordings of a chat. Speech becomes
// text in WebAssembly: the engine comes with the app, the models are what the
// user installed.
func Assets(engine, models fs.FS) (application.AssetOptions, error) {
	pages, err := fs.Sub(files, "ui")
	const policy = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src blob:; object-src 'none'; base-uri 'none'; form-action 'none'"
	return application.AssetOptions{
		Handler:        application.AssetFileServerFS(pages),
		DisableLogging: true,
		Middleware: func(next http.Handler) http.Handler {
			mux := http.NewServeMux()
			mux.Handle("/", next)
			mux.Handle("GET /speech/engine/", http.StripPrefix("/speech/engine/", http.FileServerFS(engine)))
			mux.Handle("GET /speech/", http.StripPrefix("/speech/", http.FileServerFS(models)))
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Security-Policy", policy)
				mux.ServeHTTP(w, r)
			})
		},
	}, err
}
