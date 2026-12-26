package central

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DIYTechnologist/savesync-engine/util"
	"savesyncpspc/internal/garlic"
)

type target struct{ URL, UID, Title, Save, Slot string }
type mapping struct {
	PC, PS5       string
	Local, Remote int
	Same          bool
}
type preview struct {
	Pairs          []mapping
	Token, Archive string
}
type pending struct {
	key     [32]byte
	token   string
	expires time.Time
}

func client(raw string) (*garlic.Client, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return nil, errors.New("Use http://IP-DO-PS5:8082.")
	}
	ip := net.ParseIP(u.Hostname())
	if !ip.IsPrivate() && !ip.IsLoopback() {
		return nil, errors.New("Informe o IP local do console.")
	}
	c := garlic.New("http://"+u.Host, 15*time.Second)
	c.HTTP.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c, nil
}

type catalog struct {
	Saves   []garlic.Save `json:"saves"`
	Extra   []garlic.Save `json:"extra"`
	Users   []garlic.User `json:"users"`
	Warning string        `json:"warning,omitempty"`
}

func listSaves(raw string) (catalog, error) {
	out := catalog{Saves: []garlic.Save{}, Users: []garlic.User{}}
	c, e := client(raw)
	if e != nil {
		return out, e
	}
	saves, e := c.Saves()
	if e != nil {
		return out, fmt.Errorf("Não foi possível listar os saves no Garlic: %w", e)
	}
	// Some versions of Garlic can return malformed JSON for a username.
	// A directory lookup failure must not hide saves or their owner IDs.
	users, err := c.Users()
	if err != nil {
		out.Warning = "O Garlic não retornou os nomes dos usuários. Os saves continuam disponíveis pelo ID."
	}
	seen := make(map[string]bool)
	add := func(id, name any) {
		if id == nil {
			return
		}
		uid := fmt.Sprint(id)
		if uid == "" || seen[uid] {
			return
		}
		seen[uid] = true
		label, _ := name.(string)
		out.Users = append(out.Users, garlic.User{"id": uid, "name": strings.TrimSpace(label)})
	}
	for _, user := range users {
		add(user["id"], user["name"])
	}
	for _, v := range saves {
		if v["save_name"] == nil || v["uid"] == nil {
			continue
		}
		add(v["uid"], nil)
		id, _ := v["title_id"].(string)
		name, _ := v["title_name"].(string)
		lookup := strings.TrimSpace(name) == "" || strings.EqualFold(name, id)
		if lookup {
			name = offlineNames()[strings.ToUpper(id)]
		}
		source := v["type"]
		if util.BoolValue(v["usb"], false) {
			source = "usb"
		} else if util.BoolValue(v["backup"], false) {
			source = "backup"
		}
		entry := garlic.Save{"title_id": id, "title_name": name, "catalog_name": lookup, "save_name": v["save_name"], "uid": v["uid"], "type": v["type"], "source": source}
		if source == "ps5" {
			out.Saves = append(out.Saves, entry)
		} else {
			out.Extra = append(out.Extra, entry)
		}
	}
	return out, nil
}

var controlPart = regexp.MustCompile(`^([a-zA-Z0-9_-]+)-(header|player|persi-global|bundle-container)$`)

// Only map existing regular gameplay files. Never infer a format from its engine.
func match(profile string, slot Snapshot, remote []garlic.MountedFile) (map[string]string, error) {
	names := map[string]int64{}
	for _, f := range remote {
		if !f.Dir {
			names[f.Name] = f.Size
		}
	}
	pairs := map[string]string{}
	var total int64
	for _, f := range slot.Files {
		n := filepath.Base(f.Name)
		switch profile {
		case "crimson":
			if _, ok := names[n]; !ok {
				n = strings.TrimSuffix(n, ".save")
			}
		case "phantom":
			if _, ok := names[n]; !ok {
				n = strings.TrimSuffix(n, ".sav")
			}
		case "control":
			_, n, _ = strings.Cut(n, "_")
			if !controlPart.MatchString(n) {
				return nil, errors.New("Nome de arquivo CONTROL inesperado.")
			}
		default:
			return nil, errors.New("Perfil sem transferência direta.")
		}
		size, ok := names[n]
		if !ok || size <= 0 || f.Size <= 0 || pairs[n] != "" {
			return nil, fmt.Errorf("O slot do PS5 não tem uma correspondência segura para %s.", f.Name)
		}
		total += size
		if total > maxBytes || size > maxBytes {
			return nil, errors.New("Slot grande demais.")
		}
		pairs[n] = f.Name
	}
	if profile == "control" {
		for n := range names {
			if controlPart.MatchString(n) && pairs[n] == "" {
				return nil, errors.New("O slot do PS5 tem partes adicionais. A cópia parcial foi bloqueada.")
			}
		}
		for n := range pairs {
			base := controlPart.FindStringSubmatch(n)[1]
			for _, suffix := range []string{"-header", "-player", "-persi-global", "-bundle-container"} {
				if pairs[base+suffix] == "" {
					return nil, errors.New("O conjunto de arquivos do CONTROL está incompleto.")
				}
			}
		}
	}
	return pairs, nil
}

func (s *app) transfer(g Game, t target, op, token string) (p preview, err error) {
	if t.UID == "" || t.Save == "" || !ppsa.MatchString(t.Title) || g.Title != "" && g.Title != t.Title {
		return p, errors.New("Confira o jogo, usuário e slot no PS5.")
	}
	snap, e := scan(g.Folder, s.root)
	if e != nil {
		return p, e
	}
	var slot Snapshot
	for _, v := range slots(g, snap) {
		if v.Name == t.Slot {
			slot = v
		}
	}
	if len(slot.Files) == 0 {
		return p, errors.New("Slot local ausente ou incompatível.")
	}
	pc, e := readFiles(g.Folder, slot.Files)
	if e != nil {
		return p, e
	}
	c, e := client(t.URL)
	if e != nil {
		return p, e
	}
	idx, e := c.FindSaveIndex([]string{t.Title}, t.Save, t.UID)
	if e != nil {
		return p, e
	}
	saves, _ := c.Saves()
	title := strings.ToLower(fmt.Sprint(saves[idx]["title_name"]))
	for _, word := range map[string][]string{"crimson": {"crimson", "desert"}, "phantom": {"phantom", "blade"}, "control": {"control", "resonant"}}[g.Profile] {
		if !strings.Contains(title, word) {
			return p, errors.New("O nome do jogo no Garlic não corresponde ao perfil.")
		}
	}
	files, e := c.Mount(idx)
	if e != nil {
		return p, e
	}
	defer func() {
		if e := c.Unmount(); e != nil {
			err = errors.Join(err, fmt.Errorf("Confira o slot no Garlic. Falha ao desmontar: %w", e))
		}
	}()
	pairs, e := match(g.Profile, slot, files)
	if e != nil {
		return p, e
	}
	before := map[string][]byte{}
	reverse := map[string][]byte{}
	var changed []string
	for name, path := range pairs {
		b, e := c.DownloadFile(name)
		if e != nil {
			return p, e
		}
		if !slices.ContainsFunc(files, func(f garlic.MountedFile) bool { return f.Name == name && f.Size == int64(len(b)) }) {
			return p, errors.New("Tamanho do arquivo recebido diverge do Garlic.")
		}
		before[name] = b
		reverse[path] = b
		same := bytes.Equal(pc[path], b)
		p.Pairs = append(p.Pairs, mapping{path, name, len(pc[path]), len(b), same})
		if !same {
			changed = append(changed, name)
		}
	}
	if op == "export" {
		p.Archive, err = s.archive(g, "PS5-para-PC", reverse)
		return
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	enc.Encode(g)
	enc.Encode(t)
	// JSON sorts map keys. Bind the confirmation to both snapshots.
	for _, m := range []map[string][]byte{pc, before} {
		digests := map[string][32]byte{}
		for name, b := range m {
			digests[name] = sha256.Sum256(b)
		}
		enc.Encode(digests)
	}
	var key [32]byte
	copy(key[:], h.Sum(nil))
	if op == "preview" {
		if len(changed) > 0 {
			p.Token = id()
		}
		s.pending = pending{key, p.Token, time.Now().Add(3 * time.Minute)}
		return p, nil
	}
	prev := s.pending
	s.pending = pending{}
	if op != "apply" || token == "" || token != prev.token || prev.key != key || time.Now().After(prev.expires) {
		return p, errors.New("A prévia expirou ou os dados mudaram. Compare novamente.")
	}
	if _, e = s.archive(g, "PC-origem", pc); e != nil {
		return p, e
	}
	p.Archive, e = s.archive(g, "PS5-original", before)
	if e != nil {
		return p, e
	}
	slices.Sort(changed)
	for i, name := range changed {
		if e = writeChecked(c, name, pc[pairs[name]]); e != nil {
			for _, old := range changed[:i+1] {
				if x := writeChecked(c, old, before[old]); x != nil {
					e = errors.Join(e, fmt.Errorf("restauração de %s falhou: %w", old, x))
				}
			}
			return p, fmt.Errorf("Envio interrompido. Confira o backup %s antes de jogar. %w", p.Archive, e)
		}
	}
	return p, nil
}
func writeChecked(c *garlic.Client, name string, b []byte) error {
	if err := c.UploadFile(name, b); err != nil {
		return err
	}
	got, e := c.DownloadFile(name)
	if e != nil {
		return e
	}
	if !bytes.Equal(got, b) {
		return fmt.Errorf("Falha na verificação de %s.", name)
	}
	return nil
}
