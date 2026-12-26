package central

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"savesyncpspc/internal/garlic"
	"strings"
	"testing"
)

func fixture(t *testing.T) (*app, Game) {
	t.Helper()
	dir := t.TempDir()
	folder := filepath.Join(dir, "Pearl Abyss", "CD", "save", "101")
	slot := filepath.Join(folder, "slot0")
	if e := os.MkdirAll(slot, 0700); e != nil {
		t.Fatal(e)
	}
	for _, n := range []string{"lobby", "save"} {
		if e := os.WriteFile(filepath.Join(slot, n+".save"), []byte("pc-"+n), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if got := discover(dir, "")[0].Candidates; len(got) != 1 || got[0].Folder != folder {
		t.Fatal(got)
	}
	return &app{root: filepath.Join(dir, "config")}, Game{ID: id(), Name: "Crimson Desert", Profile: "crimson", Store: "Local", Folder: folder}
}

func TestLibraryAndBackup(t *testing.T) {
	s, g := fixture(t)
	g.ID = ""
	l, _, e := s.load()
	if e != nil {
		t.Fatal(e)
	}
	g.ID, e = s.update(l, false, g, false)
	if e != nil {
		t.Fatal(e)
	}
	l, _, e = s.load()
	if e != nil || len(l.Games) != 1 || l.Games[0] != g {
		t.Fatal(l, e)
	}
	if _, e = s.run(request{Op: "backup", Game: g}); e != nil {
		t.Fatal(e)
	}
	h := s.history(g)
	if len(h) != 1 {
		t.Fatal(h)
	}
	z, e := zip.OpenReader(filepath.Join(s.root, "backups", g.ID, h[0].Name))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	f, e := z.Open("slot0/save.save")
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(f)
	f.Close()
	if string(b) != "pc-save" || e != nil {
		t.Fatal(string(b), e)
	}
	g.Store = "Steam"
	if _, e := s.update(l, false, g, false); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(s.root, "library.json")
	if e = os.WriteFile(file, []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	l, warning, e := s.load()
	if e != nil || warning == "" || l.Games[0].Store != "Local" {
		t.Fatal(l, warning, e)
	}
	if e = os.WriteFile(file, []byte(`{"Version":99}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.load(); e != errFuture {
		t.Fatal(e)
	}
	if _, e = scan(g.Folder, filepath.Join(g.Folder, "out")); e == nil {
		t.Fatal("recursive backup permitted")
	}
}

func TestLocalOnly(t *testing.T) {
	s, _ := fixture(t)
	handler := Handler(s.root, "127.0.0.1:8766")
	for _, host := range []string{"attacker.invalid", "127.0.0.1:8766"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "http://"+host+"/api", strings.NewReader("{}"))
		if host == "attacker.invalid" {
			req.Header.Set("X-SaveSync", "local")
		}
		handler.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	if _, e := client("http://example.org"); e == nil {
		t.Fatal("public hostname accepted")
	}
}

func TestCatalogWithoutPC(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				t.Error("unexpected write")
			}
			switch r.URL.Path {
			case "/api/users":
				if unavailable {
					http.Error(w, "offline", 503)
					return
				}
				fmt.Fprint(w, `{"users":[{"id":"a1","name":"João"},{"id":"a2","name":"Sem saves"}]}`)
			case "/api/saves":
				fmt.Fprint(w, `{"saves":[
					{"uid":"a1","type":"ps5","title_id":"PPSA25286","title_name":"","save_name":"slot1"},
					{"uid":"a3","type":"ps5","title_id":"PPSA25286","title_name":"Nome do console","save_name":"slot1"},
					{"uid":"a1","type":"ps4","title_id":"CUSA00001","save_name":"other"},
					{"uid":"a1","type":"ps5","backup":true,"save_name":"copy"},
					{"uid":"a1","type":"ps5","usb":true,"save_name":"stick"}]}`)
			default:
				t.Errorf("unexpected Garlic request %s", r.URL.Path)
			}
		}))
		s := app{root: t.TempDir()}
		raw, e := s.run(request{Op: "connect", Target: target{URL: server.URL}})
		server.Close()
		if e != nil {
			t.Fatal(e)
		}
		c := raw.(catalog)
		if len(c.Saves) != 2 || len(c.Extra) != 3 || c.Saves[0]["title_name"] != "Crimson Desert" || c.Saves[0]["catalog_name"] != true || c.Saves[1]["title_name"] != "Nome do console" || c.Extra[0]["source"] != "ps4" || c.Extra[1]["source"] != "backup" || c.Extra[2]["source"] != "usb" {
			t.Fatal(c)
		}
		if unavailable {
			if len(c.Users) != 2 || c.Warning == "" || c.Users[1]["id"] != "a3" {
				t.Fatal(c.Users)
			}
		} else if len(c.Users) != 3 || c.Users[0]["name"] != "João" || c.Users[1]["id"] != "a2" || c.Warning != "" {
			t.Fatal(c.Users)
		}
	}
}

func TestTransfer(t *testing.T) {
	for _, mode := range []string{"apply", "rollback", "stale", "export"} {
		t.Run(mode, func(t *testing.T) {
			s, g := fixture(t)
			files := map[string]string{"lobby": "ps-lobby", "save": "ps-save"}
			writes, mounts := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				name := r.URL.Query().Get("name")
				switch r.URL.Path {
				case "/api/saves":
					fmt.Fprint(w, `{"saves":[{"title_id":"PPSA11111","title_name":"Crimson Desert","save_name":"sdimg_slot0","uid":"123","type":"ps5"}]}`)
				case "/api/mount":
					mounts++
					var list []garlic.MountedFile
					for n, b := range files {
						list = append(list, garlic.MountedFile{Name: n, Size: int64(len(b))})
					}
					json.NewEncoder(w).Encode(result{"files": list})
				case "/api/unmount":
					mounts--
					fmt.Fprint(w, "{}")
				case "/api/download_file":
					fmt.Fprint(w, files[name])
				case "/api/upload_file":
					writes++
					if mode == "rollback" && writes == 2 {
						http.Error(w, "interrupted", 500)
						return
					}
					if len(s.history(g)) != 2 {
						t.Error("missing backups before write")
					}
					b, _ := io.ReadAll(r.Body)
					files[name] = string(b)
					fmt.Fprint(w, "{}")
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			tr := target{server.URL, "123", "PPSA11111", "sdimg_slot0", "slot0"}
			p, e := s.transfer(g, tr, "preview", "")
			if e != nil || p.Token == "" || writes != 0 || len(p.Pairs) != 2 {
				t.Fatal(p, e)
			}
			if mode == "stale" {
				files["save"] = "changed"
			}
			op := "apply"
			if mode == "export" {
				op = "export"
			}
			_, e = s.transfer(g, tr, op, p.Token)
			if mounts != 0 {
				t.Fatal("left mounted")
			}
			switch mode {
			case "apply":
				if e != nil || writes != 2 || files["save"] != "pc-save" || files["lobby"] != "pc-lobby" {
					t.Fatal(files, e)
				}
			case "rollback":
				if e == nil || writes != 4 || files["lobby"] != "ps-lobby" || files["save"] != "ps-save" {
					t.Fatal(files, e)
				}
			case "stale":
				if e == nil || writes != 0 {
					t.Fatal(e)
				}
			case "export":
				if e != nil || writes != 0 || len(s.history(g)) != 1 {
					t.Fatal(e)
				}
			}
			b, e := os.ReadFile(filepath.Join(g.Folder, "slot0", "save.save"))
			if e != nil || string(b) != "pc-save" {
				t.Fatal("local save modified")
			}
		})
	}
}
func TestProfiles(t *testing.T) {
	for _, profile := range []string{"control", "phantom"} {
		names := []string{"PBZSaveGame.sav"}
		prefix := ""
		if profile == "control" {
			prefix = "slot-0_"
			names = []string{"auto-1-header", "auto-1-player", "auto-1-bundle-container", "auto-1-persi-global"}
		}
		var pc Snapshot
		var remote []garlic.MountedFile
		for _, name := range names {
			pc.Files = append(pc.Files, File{Name: prefix + name, Size: 5})
			remote = append(remote, garlic.MountedFile{Name: name, Size: 5})
		}
		groups := slots(Game{Profile: profile}, pc)
		if len(groups) != 1 {
			t.Fatal(groups)
		}
		m, e := match(profile, groups[0], remote)
		if e != nil || m[names[0]] != prefix+names[0] {
			t.Fatal(m, e)
		}
		if _, e := match(profile, groups[0], remote[1:]); e == nil {
			t.Fatal("missing target accepted")
		}
	}
}
