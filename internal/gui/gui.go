package gui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/mc-harness-bridge/cli/internal/config"
)

var page = template.Must(template.New("profiles").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>Bridge profiles</title><style>
body{font:16px system-ui;margin:0;background:#ecefe9;color:#1c2c24}
main{margin:5vh auto;padding:2rem;max-width:48rem;background:white;border-radius:1rem}
nav{display:flex;gap:1rem;flex-wrap:wrap;margin-bottom:1.5rem}a{color:#126143}
label{display:block;margin:1rem 0 .5rem}input,textarea{box-sizing:border-box;width:100%;padding:.7rem;border:1px solid #647c6f;border-radius:.3rem}
textarea{font:14px monospace;min-height:18rem}button{margin:.7rem .5rem 0 0;padding:.65rem 1rem;border:1px solid #146044;border-radius:.3rem;background:#146044;color:#fff}
button[value=delete]{background:white;color:#853c32;border-color:#853c32}
</style></head><body><main><h1>Bridge profiles</h1>
<nav aria-label="Profiles"><a href="/">New profile</a>{{range .Names}}<a href="/?name={{.}}">{{.}}</a>{{end}}</nav>
{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}
<form method="post" action="/">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<label for="name">Profile name</label><input id="name" name="name" required value="{{.Name}}">
<label for="profile">Profile JSON</label><textarea id="profile" name="profile" spellcheck="false">{{.JSON}}</textarea>
<button name="action" value="save">Save profile</button>
{{if .Name}}<button name="action" value="delete">Delete profile</button>{{end}}
</form></main></body></html>`))

func Serve(store config.Store, out io.Writer) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	host := listener.Addr().String()
	if err := json.NewEncoder(out).Encode(map[string]any{"ok": true, "result": map[string]string{"url": "http://" + host + "/"}}); err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler(store, host, hex.EncodeToString(token)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	return server.Serve(listener)
}

func handler(store config.Store, host, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		state := struct {
			Names                   []string
			Error, CSRF, Name, JSON string
		}{CSRF: token, JSON: "{}", Name: r.URL.Query().Get("name")}
		status := http.StatusOK
		var err error
		switch r.Method {
		case http.MethodGet:
			if state.Name != "" {
				var p config.Profile
				p, err = store.Get(state.Name)
				if err == nil {
					data, _ := json.MarshalIndent(p, "", "  ")
					state.JSON = string(data)
				}
			}
		case http.MethodPost:
			r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
			if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(token)) != 1 {
				http.Error(w, "invalid form origin or CSRF token", http.StatusForbidden)
				return
			}
			state.Name = r.PostForm.Get("name")
			state.JSON = r.PostForm.Get("profile")
			dest := "/"
			switch r.PostForm.Get("action") {
			case "save":
				var p config.Profile
				p, err = config.DecodeProfile([]byte(state.JSON))
				if err == nil {
					err = store.Set(state.Name, p)
				}
				dest += "?name=" + url.QueryEscape(state.Name)
			case "delete":
				err = store.Delete(state.Name)
			default:
				err = fmt.Errorf("invalid action")
			}
			if err == nil {
				http.Redirect(w, r, dest, http.StatusSeeOther)
				return
			}
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err != nil {
			state.Error = err.Error()
			status = http.StatusBadRequest
		}
		state.Names, err = store.List()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		page.Execute(w, state)
	})
}
