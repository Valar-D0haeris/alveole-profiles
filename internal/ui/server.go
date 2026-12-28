// Package ui serves the page of the application, to this computer and this user only.
package ui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Valar-D0haeris/alveole/internal/app"
	"github.com/Valar-D0haeris/alveole/internal/fsx"
	"github.com/Valar-D0haeris/alveole/internal/i18n"
	"github.com/Valar-D0haeris/alveole/internal/platform"
)

//go:embed page
var page embed.FS

const (
	silence = 3 * time.Minute // browsers slow the timers of hidden windows down to one a minute
	leaving = 5 * time.Second // time for a page that reloads to come back
)

// Server is one open window.
type Server struct {
	app     *app.App
	link    string // when choosing where a link goes; never sent to the page
	host    string
	secret  string // lets a second start of the program ask for a ticket
	session string
	mu      sync.Mutex
	tickets map[string]bool // each opens the page once
	end     time.Time
	stop    chan struct{}
	once    sync.Once
	launch  func(id string) error
}

// New prepares a server. A link makes it ask which Claude should open it.
func New(a *app.App, link string) *Server {
	s := &Server{app: a, link: link, secret: rand.Text(), session: rand.Text(), tickets: map[string]bool{}, stop: make(chan struct{}), end: time.Now().Add(silence)}
	s.launch = func(id string) error {
		if _, err := a.Dir.Get(id); err != nil {
			return err
		}
		// On its own: it must go on after this window is closed.
		return platform.Start(a.Exe, []string{"--root", string(a.Dir), "launch", id}, os.Environ(), "")
	}
	return s
}

func (s *Server) ticket() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := rand.Text()
	s.tickets[t] = true
	return "http://" + s.host + "/?ticket=" + t
}

type running struct{ Host, Secret string }

func (s *Server) file() string { return filepath.Join(string(s.app.Dir), "window.json") }

// openExisting shows the window of a program that already runs.
func (s *Server) openExisting() bool {
	var r running
	b, err := fsx.Read(s.file())
	if err != nil || json.Unmarshal(b, &r) != nil || !strings.HasPrefix(r.Host, "127.0.0.1:") {
		return false
	}
	request, err := http.NewRequest("POST", "http://"+r.Host+"/ticket", nil)
	if err != nil {
		return false
	}
	request.Header.Set("X-Alveole-Secret", r.Secret)
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	url, err := io.ReadAll(io.LimitReader(response.Body, 200))
	return err == nil && response.StatusCode == 200 && strings.HasPrefix(string(url), "http://"+r.Host+"/") && platform.OpenPage(string(url)) == nil
}

// Run shows the page and returns when its window is closed.
func (s *Server) Run() error {
	if err := os.MkdirAll(string(s.app.Dir), 0o700); err != nil {
		return err
	}
	if s.link == "" && s.openExisting() {
		return nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.host = l.Addr().String()
	if s.link == "" {
		b, err := json.Marshal(running{s.host, s.secret})
		if err != nil {
			return err
		}
		if err := fsx.WriteAtomic(s.file(), b); err != nil {
			return err
		}
		defer os.Remove(s.file())
	}
	server := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(l) }()
	defer server.Close()
	if err := platform.OpenPage(s.ticket()); err != nil {
		return err
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			time.Sleep(300 * time.Millisecond) // let the last answer go
			return nil
		case <-tick.C:
			s.mu.Lock()
			over := time.Now().After(s.end)
			s.mu.Unlock()
			if over {
				return nil
			}
		}
	}
}

func (s *Server) alive(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end = time.Now().Add(d)
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func (s *Server) cookie() string { _, port, _ := net.SplitHostPort(s.host); return "alveole-" + port }

func (s *Server) allowed(r *http.Request) bool {
	c, err := r.Cookie(s.cookie())
	return err == nil && equal(c.Value, s.session)
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /ticket", func(w http.ResponseWriter, r *http.Request) {
		if s.link != "" || !equal(r.Header.Get("X-Alveole-Secret"), s.secret) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		s.alive(silence)
		_, _ = io.WriteString(w, s.ticket())
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if t := r.URL.Query().Get("ticket"); t != "" {
			s.mu.Lock()
			ok := s.tickets[t]
			delete(s.tickets, t)
			s.mu.Unlock()
			if ok {
				http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		if !s.allowed(r) {
			http.Error(w, "Open Alvéole from its shortcut.", http.StatusForbidden)
			return
		}
		s.static(w, "index.html", "text/html; charset=utf-8")
	})
	for name, kind := range map[string]string{"app.js": "text/javascript; charset=utf-8", "app.css": "text/css; charset=utf-8"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) { s.static(w, name, kind) })
	}
	mux.HandleFunc("GET /icon/{id}", s.guard(func(w http.ResponseWriter, r *http.Request) {
		dir, err := s.app.Dir.Path(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		b, err := fsx.Read(filepath.Join(dir, "icon.ico"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/x-icon")
		_, _ = w.Write(b)
	}))
	s.api(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:; connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if r.Host != s.host { // a site whose name was pointed at this computer
			http.Error(w, "", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) static(w http.ResponseWriter, name, kind string) {
	b, err := page.ReadFile("page/" + name)
	if err != nil {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", kind)
	_, _ = w.Write(b)
}

func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !s.allowed(r) || r.Method != "GET" && origin != "http://"+s.host {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *Server) api(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter, v any, err error) {
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			e := app.Explain(err)
			w.WriteHeader(http.StatusBadRequest)
			v = map[string]string{"key": e.Key, "arg": e.Arg}
		}
		_ = json.NewEncoder(w).Encode(v)
	}
	get := func(path string, f func(*http.Request) (any, error)) {
		mux.HandleFunc("GET /api/"+path, s.guard(func(w http.ResponseWriter, r *http.Request) {
			v, err := f(r)
			answer(w, v, err)
		}))
	}
	post := func(path string, f func(app.Change) (any, error)) {
		mux.HandleFunc("POST /api/"+path, s.guard(func(w http.ResponseWriter, r *http.Request) {
			var c app.Change
			if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
				answer(w, nil, err)
				return
			}
			v, err := f(c)
			answer(w, v, err)
		}))
	}
	get("texts", func(r *http.Request) (any, error) { return i18n.Texts(s.app.Language), nil })
	post("ping", func(app.Change) (any, error) { s.alive(silence); return true, nil })
	post("bye", func(app.Change) (any, error) { s.alive(leaving); return true, nil })

	if s.link != "" { // this window only sends the link
		get("state", func(*http.Request) (any, error) {
			list, err := s.app.OpenProfiles()
			return map[string]any{"link": true, "login": strings.HasPrefix(s.link, "claude://login"), "profiles": list}, err
		})
		post("link", func(c app.Change) (any, error) {
			err := s.app.SendLink(c.ID, s.link)
			if err == nil {
				s.once.Do(func() { close(s.stop) }) // a sign-in code is used once
			}
			return true, err
		})
		return
	}
	get("state", func(*http.Request) (any, error) { return s.app.State() })
	get("projects", func(r *http.Request) (any, error) { return s.app.Engine.Projects(r.URL.Query().Get("id")) })
	post("save", func(c app.Change) (any, error) { return s.app.Save(c) })
	post("delete", func(c app.Change) (any, error) { return true, s.app.Delete(c.ID) })
	post("open", func(c app.Change) (any, error) { return true, s.launch(c.ID) })
	post("web", func(c app.Change) (any, error) { return true, s.app.Web(c.ID) })
	post("code", func(c app.Change) (any, error) { return true, s.app.Terminal(c.ID) })
	post("sync", func(app.Change) (any, error) { return s.app.Sync() })
	post("undo", func(app.Change) (any, error) { return true, s.app.Undo() })
	post("links", func(app.Change) (any, error) {
		err := platform.OpenLinkSettings()
		return platform.LinksActive(), err
	})
}
