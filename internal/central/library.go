package central

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"savesyncpspc/internal/bridge"
	"sort"
	"strings"
	"time"
)

type Game struct{ ID, Name, Store, Folder, Exe, Profile, Title string }
type Library struct {
	Version int
	Games   []Game
}
type Candidate struct {
	Folder, Store string
	Changed       time.Time
}
type Template struct {
	Key, Name  string
	Candidates []Candidate
}

var templates = []Template{
	{Key: "crimson", Name: "Crimson Desert"},
	{Key: "phantom", Name: "Phantom Blade Zero"},
	{Key: "control", Name: "CONTROL Resonant"},
	{Key: "pragmata", Name: "PRAGMATA"},
	{Key: "dawn", Name: "The Blood of Dawnwalker"},
	{Key: "bond", Name: "007 First Light"},
	{Key: "custom", Name: "Outro jogo"},
}
var ppsa = regexp.MustCompile("^PPSA[0-9]{5}$")
var validID = regexp.MustCompile("^[0-9a-f]{24}$")

func id() string { var b [12]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func local(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//")
}

func validate(g Game) error {
	ok := false
	for _, t := range templates {
		if t.Key == g.Profile {
			ok = true
		}
	}
	if !ok || !validID.MatchString(g.ID) || g.Name == "" || len(g.Name) > 120 || g.Store == "" || len(g.Store) > 60 || !local(g.Folder) {
		return errors.New("Informe jogo, origem, perfil e uma pasta local absoluta.")
	}
	if g.Title != "" && !ppsa.MatchString(g.Title) {
		return errors.New("Use um identificador como PPSA12345.")
	}
	if g.Exe != "" && (!local(g.Exe) || !strings.EqualFold(filepath.Ext(g.Exe), ".exe")) {
		return errors.New("O executável opcional deve ser um arquivo .exe local.")
	}
	return nil
}

var errFuture = errors.New("Versão da biblioteca mais recente. Atualize o aplicativo.")

func readLibrary(path string) (Library, error) {
	var l Library
	data, err := os.ReadFile(path)
	if err != nil {
		return l, err
	}
	if err = json.Unmarshal(data, &l); err != nil {
		return l, err
	}
	if l.Version > 1 {
		return l, errFuture
	}
	if l.Version != 1 || l.Games == nil {
		return l, errors.New("Biblioteca inválida.")
	}
	ids := map[string]bool{}
	for _, g := range l.Games {
		if err := validate(g); err != nil {
			return l, err
		}
		if ids[g.ID] {
			return l, errors.New("Cadastro duplicado.")
		}
		ids[g.ID] = true
	}
	return l, nil
}
func (s *app) load() (Library, string, error) {
	path := filepath.Join(s.root, "library.json")
	l, err := readLibrary(path)
	if err == nil || errors.Is(err, errFuture) {
		return l, "", err
	}
	bak, e := readLibrary(path + ".bak")
	if e == nil {
		return bak, "A biblioteca foi recuperada da cópia anterior. Confira os cadastros.", nil
	}
	if errors.Is(err, os.ErrNotExist) && errors.Is(e, os.ErrNotExist) {
		return Library{1, []Game{}}, "", nil
	}
	return l, "", fmt.Errorf("Não foi possível ler a biblioteca: %w", err)
}
func (s *app) update(l Library, recovered bool, g Game, remove bool) (string, error) {
	prev, err := json.Marshal(l)
	if err != nil {
		return "", err
	}
	i := -1
	for n, item := range l.Games {
		if item.ID == g.ID {
			i = n
		}
	}
	if g.ID != "" && i < 0 || remove && i < 0 {
		return "", errors.New("Cadastro não encontrado.")
	}
	if remove {
		l.Games = append(l.Games[:i], l.Games[i+1:]...)
	} else {
		if g.ID == "" {
			g.ID = id()
		}
		g.Name = strings.TrimSpace(g.Name)
		g.Store = strings.TrimSpace(g.Store)
		g.Folder = filepath.Clean(strings.TrimSpace(g.Folder))
		g.Title = strings.ToUpper(strings.TrimSpace(g.Title))
		if err := validate(g); err != nil {
			return "", err
		}
		info, e := os.Stat(g.Folder)
		if e != nil || !info.IsDir() || filepath.Dir(g.Folder) == g.Folder {
			return "", errors.New("Selecione uma pasta de saves existente, não a raiz do disco.")
		}
		for _, item := range l.Games {
			if item.ID != g.ID && strings.EqualFold(item.Folder, g.Folder) && item.Profile == g.Profile && item.Store == g.Store && item.Name == g.Name {
				return "", errors.New("Esta edição já está cadastrada nessa pasta.")
			}
		}
		if i < 0 {
			l.Games = append(l.Games, g)
		} else {
			l.Games[i] = g
		}
	}
	if err := os.MkdirAll(s.root, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(s.root, "library.json")
	if !recovered {
		if err := bridge.AtomicWrite(path+".bak", prev); err != nil {
			return "", err
		}
	}
	next, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return "", err
	}
	return g.ID, bridge.AtomicWrite(path, next)
}

// Only examine known save locations. Never combine account directories.
func discover(base, steam string) []Template {
	out := append([]Template(nil), templates...)
	seen := map[string]bool{}
	add := func(key, store, root, pattern string) {
		if !local(root) {
			return
		}
		matches, _ := filepath.Glob(filepath.Join(root, pattern))
		for _, p := range matches {
			k := key + "|" + strings.ToLower(filepath.Clean(p))
			if seen[k] {
				continue
			}
			seen[k] = true
			entries, err := os.ReadDir(p)
			if err != nil || len(entries) == 0 {
				continue
			}
			var mt time.Time
			for _, e := range entries {
				if info, err := e.Info(); err == nil && info.ModTime().After(mt) {
					mt = info.ModTime()
				}
			}
			for i, t := range out {
				if t.Key == key {
					out[i].Candidates = append(t.Candidates, Candidate{p, store, mt})
				}
			}
		}
	}
	add("crimson", "Local", base, "Pearl Abyss/CD/save/*")
	add("dawn", "Local", base, "Dawnwalker/Saved/SaveGames")
	add("dawn", "GOG", base, "Dawnwalker/Saved/GOGSaveGames")
	add("control", "Epic Games", base, "Remedy/CONTROLResonant/*/slot-*")
	add("control", "Steam", steam, "userdata/*/3669870/remote")
	add("bond", "Steam", steam, "userdata/*/3768760/remote")
	add("pragmata", "Steam", steam, "userdata/*/3357650/remote/win64_save")
	add("phantom", "Local", base, "ProjectPBZ/Saved/SaveGames/Steam/*")
	libs := map[string]bool{filepath.Clean(steam): true}
	if local(steam) {
		b, _ := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf"))
		re := regexp.MustCompile(`"path"\s+"([^"]+)"`)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			libs[filepath.Clean(strings.ReplaceAll(m[1], `\\`, `\`))] = true
		}
	}
	for lib := range libs {
		add("phantom", "Steam", lib, "steamapps/common/PBZ/ProjectPBZ/Saved/SaveGames/Steam/*")
	}
	for i := range out {
		sort.Slice(out[i].Candidates, func(a, b int) bool { return out[i].Candidates[a].Changed.After(out[i].Candidates[b].Changed) })
	}
	return out
}
