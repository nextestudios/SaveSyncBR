package central

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type File struct {
	Name    string
	Size    int64
	Changed time.Time
}
type Snapshot struct {
	Name    string
	Files   []File
	Size    int64
	Changed time.Time
}

const maxBytes = 512 << 20

func inside(a, b string) bool {
	r, e := filepath.Rel(a, b)
	return e == nil && (r == "." || filepath.IsLocal(r))
}

func scan(folder, root string) (Snapshot, error) {
	var s Snapshot
	p, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return s, err
	}
	if r, e := filepath.EvalSymlinks(root); e == nil {
		root = r
	}
	if inside(p, root) || inside(root, p) || !local(p) || filepath.Dir(p) == p {
		return s, errors.New("Use uma pasta de saves separada dos backups.")
	}
	err = filepath.WalkDir(p, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("Link ou arquivo especial: %s", path)
		}
		if d.IsDir() {
			return nil
		}
		f, e := d.Info()
		if e != nil {
			return e
		}
		if !f.Mode().IsRegular() {
			return fmt.Errorf("Arquivo especial: %s", path)
		}
		rel, e := filepath.Rel(p, path)
		if e != nil || !filepath.IsLocal(rel) {
			return errors.New("Caminho inválido.")
		}
		s.Size += f.Size()
		if len(s.Files) >= 4096 || s.Size > maxBytes {
			return errors.New("Selecione uma subpasta com até 4096 arquivos e 512 MiB.")
		}
		if f.ModTime().After(s.Changed) {
			s.Changed = f.ModTime()
		}
		s.Files = append(s.Files, File{filepath.ToSlash(rel), f.Size(), f.ModTime()})
		return nil
	})
	if err == nil && len(s.Files) == 0 {
		err = errors.New("Esta pasta não contém arquivos.")
	}
	return s, err
}

func slots(g Game, s Snapshot) []Snapshot {
	groups := map[string]*Snapshot{}
	for _, f := range s.Files {
		dir, name := filepath.Split(filepath.FromSlash(f.Name))
		key := filepath.ToSlash(strings.TrimSuffix(dir, string(filepath.Separator)))
		switch g.Profile {
		case "crimson":
			if name != "save.save" && name != "lobby.save" {
				continue
			}
		case "phantom":
			if !strings.EqualFold(name, "PBZSaveGame.sav") {
				continue
			}
		case "control":
			if !strings.HasPrefix(name, "slot-") || !strings.Contains(name, "_") {
				continue
			}
			prefix, _, _ := strings.Cut(name, "_")
			key = filepath.ToSlash(filepath.Join(key, prefix))
		default:
			continue
		}
		if groups[key] == nil {
			groups[key] = &Snapshot{Name: key}
		}
		v := groups[key]
		v.Files = append(v.Files, f)
		v.Size += f.Size
		if f.Changed.After(v.Changed) {
			v.Changed = f.Changed
		}
	}
	var list []Snapshot
	for _, v := range groups {
		if g.Profile == "crimson" && len(v.Files) != 2 {
			continue
		}
		// A single CONTROL chunk is not a complete save.
		if g.Profile == "control" && len(v.Files) < 4 {
			continue
		}
		if v.Name == "" {
			v.Name = "Principal"
		}
		list = append(list, *v)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Changed.After(list[j].Changed) })
	return list
}

func readFiles(folder string, files []File) (map[string][]byte, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data := map[string][]byte{}
	for _, f := range files {
		file, e := root.Open(filepath.FromSlash(f.Name))
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(file, f.Size+1))
		st, se := file.Stat()
		file.Close()
		if e != nil {
			return nil, e
		}
		if se != nil || int64(len(b)) != f.Size || !st.ModTime().Equal(f.Changed) {
			return nil, errors.New("O save mudou durante a leitura. Feche o jogo e tente novamente.")
		}
		data[f.Name] = b
	}
	return data, nil
}

func (s *app) archive(g Game, kind string, data map[string][]byte) (string, error) {
	folder := filepath.Join(s.root, "backups", g.ID)
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(folder, ".part-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	w := zip.NewWriter(f)
	for name, b := range data {
		if !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
			return "", errors.New("Nome de arquivo inválido.")
		}
		z, e := w.Create(name)
		if e != nil {
			return "", e
		}
		if _, e = z.Write(b); e != nil {
			return "", e
		}
	}
	if err = w.Close(); err != nil {
		return "", err
	}
	if err = f.Sync(); err != nil {
		return "", err
	}
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	r, err := zip.NewReader(f, st.Size())
	if err != nil {
		return "", err
	}
	for _, z := range r.File {
		in, e := z.Open()
		if e != nil {
			return "", e
		}
		b, e := io.ReadAll(io.LimitReader(in, int64(len(data[z.Name]))+1))
		in.Close()
		if e != nil || !bytes.Equal(b, data[z.Name]) {
			return "", errors.New("Falha ao verificar o ZIP.")
		}
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	name := time.Now().Format("2006-01-02_15-04-05") + "_" + kind + "_" + id()[:8] + ".zip"
	return name, os.Rename(f.Name(), filepath.Join(folder, name))
}

func (s *app) history(g Game) []File {
	entries, _ := os.ReadDir(filepath.Join(s.root, "backups", g.ID))
	var out []File
	for _, d := range entries {
		if e, err := d.Info(); err == nil && e.Mode().IsRegular() && strings.HasSuffix(e.Name(), ".zip") {
			out = append(out, File{e.Name(), e.Size(), e.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Changed.After(out[j].Changed) })
	return out
}
