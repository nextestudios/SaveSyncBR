package central

import (
	"embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"savesyncpspc/internal/ui"
	"strings"
	"sync"
)

//go:embed web/*
var web embed.FS

type app struct {
	root    string
	mu      sync.Mutex
	pending pending
}
type request struct {
	Op     string
	Game   Game
	Target target
	Token  string
}
type result = map[string]any

func Handler(root, host string) http.Handler {
	s := &app{root: root}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/web/", http.StatusFound) })
	mux.HandleFunc("POST /api", s.api)
	original := ui.Server{}.Handler()
	mux.HandleFunc("POST /api/pc-saves", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path string `json:"pc_dir"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || !local(req.Path) {
			http.Error(w, "Pasta local inválida", 400)
			return
		}
		raw, _ := json.Marshal(req)
		r.Body = http.NoBody
		r2, _ := http.NewRequest("POST", "/api/pc-saves", strings.NewReader(string(raw)))
		original.ServeHTTP(w, r2)
	})
	mux.HandleFunc("GET /zip/{id}/{name}", func(w http.ResponseWriter, r *http.Request) {
		id, name := r.PathValue("id"), r.PathValue("name")
		if !validID.MatchString(id) || !filepath.IsLocal(name) || filepath.Base(name) != name || !strings.HasSuffix(name, ".zip") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", "attachment")
		http.ServeFile(w, r, filepath.Join(root, "backups", id, name))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != host || r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Method == "POST" && (r.Header.Get("X-SaveSync") != "local" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
			http.Error(w, "Acesso local apenas", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		mux.ServeHTTP(w, r)
	})
}
func (s *app) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var q request
	err := json.NewDecoder(r.Body).Decode(&q)
	var res any
	if err == nil {
		s.mu.Lock()
		res, err = s.run(q)
		s.mu.Unlock()
	}
	if err != nil {
		w.WriteHeader(400)
		res = result{"error": err.Error()}
	}
	json.NewEncoder(w).Encode(res)
}
func (s *app) run(q request) (any, error) {
	l, warn, e := s.load()
	if e != nil {
		return nil, e
	}
	switch q.Op {
	case "library":
		home, _ := os.UserHomeDir()
		return result{"games": l.Games, "warning": warn, "root": s.root, "home": home, "templates": discover(os.Getenv("LOCALAPPDATA"), steamDir()), "garlic": os.Getenv("SAVESYNC_GARLIC")}, nil
	case "save", "remove":
		id, err := s.update(l, warn != "", q.Game, q.Op == "remove")
		return result{"id": id}, err
	case "connect":
		return listSaves(q.Target.URL)
	}
	for _, g := range l.Games {
		if g.ID != q.Game.ID {
			continue
		}
		switch q.Op {
		case "preview", "apply", "export":
			return s.transfer(g, q.Target, q.Op, q.Token)
		case "inspect", "backup":
			a, e := scan(g.Folder, s.root)
			if q.Op == "inspect" {
				issue := ""
				if e != nil {
					issue = e.Error()
					a = Snapshot{}
				}
				return result{"pc": a, "slots": slots(g, a), "history": s.history(g), "issue": issue}, nil
			}
			if e != nil {
				return nil, e
			}
			data, e := readFiles(g.Folder, a.Files)
			if e != nil {
				return nil, e
			}
			name, e := s.archive(g, "PC", data)
			return result{"name": name}, e
		}
	}
	return nil, errors.New("Jogo ou operação desconhecida.")
}
