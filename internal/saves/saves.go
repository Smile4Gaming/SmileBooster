// Package saves finds where games keep their saves on this PC, copies them to
// a safe folder and puts them back when asked.
package saves

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Roots are the folders games keep their saves under.
type Roots struct{ Docs, Saved, Local, LocalLow, Roaming, SteamUser string }

// Game is what is needed to look for a game's saves.
type Game struct{ Exe, Name, Dir, SteamID string }

// Place is a folder with a game's saves.
type Place struct {
	Path  string `json:"path"`
	Guess bool   `json:"guess,omitempty"` // found by its name only
	Mine  bool   `json:"mine,omitempty"`  // the user chose it
	Files int    `json:"files"`
	Size  int64  `json:"size"`
}

const (
	maxSize  = 3 << 30 // more than this is not saves
	maxFiles = 20000
	// Keep is how many copies of each game are kept.
	Keep = 5
)

// known places, by exe: {D}ocuments, {S}aved Games, {L}ocal, {W} LocalLow, {R}oaming, {G}ame
var known = map[string][]string{
	"eurotrucks2.exe":       {`{D}/Euro Truck Simulator 2/profiles`, `{D}/Euro Truck Simulator 2/steam_profiles`},
	"amtrucks.exe":          {`{D}/American Truck Simulator/profiles`, `{D}/American Truck Simulator/steam_profiles`},
	"dayz_x64.exe":          {`{D}/DayZ`},
	"minecraftlauncher.exe": {`{R}/.minecraft/saves`},
	"javaw.exe":             {`{R}/.minecraft/saves`},
	"schedule i.exe":        {`{W}/TVGS/Schedule I/Saves`},
	"celeste.exe":           {`{G}/Saves`},
	"nierautomata.exe":      {`{D}/My Games/NieR_Automata`},
	"brotato.exe":           {`{R}/Brotato`},
	"eldenring.exe":         {`{R}/EldenRing`},
	"gta5.exe":              {`{D}/Rockstar Games/GTA V/Profiles`},
	"rdr2.exe":              {`{D}/Rockstar Games/Red Dead Redemption 2/Profiles`},
	"cyberpunk2077.exe":     {`{S}/CD Projekt Red/Cyberpunk 2077`},
	"witcher3.exe":          {`{D}/The Witcher 3/gamesaves`},
	"bg3.exe":               {`{L}/Larian Studios/Baldur's Gate 3/PlayerProfiles/Public/Savegames`},
	"stardew valley.exe":    {`{R}/StardewValley/Saves`},
	"terraria.exe":          {`{D}/My Games/Terraria`},
	"valheim.exe":           {`{W}/IronGate/Valheim`},
	"palworld.exe":          {`{L}/Pal/Saved/SaveGames`},
	"escapefromtarkov.exe":  {`{R}/Battlestate Games/Escape from Tarkov/Settings`},
	"rainbowsix.exe":        {`{D}/My Games/Rainbow Six - Siege`},
}

func plain(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// folders inside a save folder that are never saves
var notSaves = regexp.MustCompile(`(?i)^(.*cache.*|crash.*|logs?|.*shader.*|temp|tmp|telemetry|sentry|analytics|unity|player-prev\.log|player\.log|screenshots?|.*\.(log|dmp|mdmp))$`)

// Measure counts what a folder holds. ok = false: too much for saves, or empty.
func Measure(dir string) (files int, size int64, ok bool) {
	ok = true
	_ = walk(dir, func(_ string, i fs.FileInfo) error {
		files++
		size += i.Size()
		if files > maxFiles || size > maxSize {
			ok = false
			return fs.SkipAll
		}
		return nil
	})
	return files, size, ok && files > 0
}

func walk(dir string, each func(rel string, i fs.FileInfo) error) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil
		}
		if p == dir {
			return nil
		}
		if notSaves.MatchString(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return nil
		}
		return each(rel, i)
	})
}

// Find looks for a game's saves.
func Find(g Game, r Roots) []Place {
	var out []Place
	seen := map[string]bool{}
	add := func(p string, guess bool) bool {
		p = filepath.Clean(p)
		key := strings.ToLower(p)
		for k := range seen {
			if key == k || strings.HasPrefix(key, k+string(filepath.Separator)) {
				return false
			}
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return false
		}
		n, size, ok := Measure(p)
		if !ok {
			return false
		}
		seen[key] = true
		out = append(out, Place{Path: p, Guess: guess, Files: n, Size: size})
		return true
	}
	if g.SteamID != "" && r.SteamUser != "" {
		add(filepath.Join(r.SteamUser, g.SteamID, "remote"), false)
	}
	hit := false
	for _, t := range known[strings.ToLower(g.Exe)] {
		root := map[byte]string{'D': r.Docs, 'S': r.Saved, 'L': r.Local, 'W': r.LocalLow, 'R': r.Roaming, 'G': g.Dir}[t[1]]
		if root != "" && add(filepath.Join(root, filepath.FromSlash(t[4:])), false) {
			hit = true
		}
	}
	if hit {
		return out
	}
	// by name: a folder called like the game
	want := map[string]bool{}
	for _, n := range []string{g.Name, strings.TrimSuffix(strings.ToLower(g.Exe), ".exe"), lastPart(g.Dir)} {
		n = strings.TrimSuffix(plain(n), "win64shipping")
		if len([]rune(n)) >= 4 {
			want[n] = true
		}
	}
	look := func(root string, deep, whole bool) {
		if root == "" {
			return
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(root, e.Name())
			if want[plain(e.Name())] {
				inner := false
				for _, s := range []string{"Saved/SaveGames", "SaveGames", "Saves", "Save", "saves"} { // only the saves, when they have a folder of their own
					if add(filepath.Join(p, filepath.FromSlash(s)), true) {
						inner = true
						break
					}
				}
				if !inner && whole {
					add(p, true)
				}
				continue
			}
			if !deep {
				continue
			}
			subs, err := os.ReadDir(p)
			if err != nil || len(subs) > 200 {
				continue
			}
			for _, s := range subs {
				if s.IsDir() && want[plain(s.Name())] {
					add(filepath.Join(p, s.Name()), true)
				}
			}
		}
	}
	look(filepath.Join(r.Docs, "My Games"), false, true)
	look(r.Docs, false, true)
	look(r.Saved, false, true)
	look(r.LocalLow, true, true)
	look(r.Local, false, false)
	look(r.Roaming, false, true)
	return out
}

func lastPart(p string) string {
	f := strings.FieldsFunc(p, func(r rune) bool { return r == '\\' || r == '/' })
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// Meta is kept inside each copy.
type Meta struct {
	Game   string    `json:"game"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
	Why    string    `json:"why"` // user | auto | before (made just before putting an older one back)
	Places []string  `json:"places"`
	Print  string    `json:"print"` // tells whether anything changed since
}

// Copy is one copy on disk.
type Copy struct {
	File string `json:"file"` // its file name
	At   int64  `json:"at"`
	Size int64  `json:"size"`
	Why  string `json:"why"`
}

var (
	// ErrSame: nothing changed since the last copy.
	ErrSame = errors.New("same")
	// ErrNone: there is nothing to copy.
	ErrNone = errors.New("none")
)

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// GameFolder is where a game's copies go.
func GameFolder(dir, id string) string {
	return filepath.Join(dir, strings.Trim(badName.ReplaceAllString(strings.TrimSuffix(id, ".exe"), "_"), ". "))
}

func fingerprint(places []string) string {
	h := fnv.New64a()
	for _, p := range places {
		fmt.Fprintln(h, strings.ToLower(p))
		_ = walk(p, func(rel string, i fs.FileInfo) error {
			fmt.Fprintln(h, rel, i.Size(), i.ModTime().Unix())
			return nil
		})
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

// Backup copies the places into one new file under dir. An automatic copy is
// skipped (ErrSame) when nothing changed since the last one.
func Backup(dir, id, name string, places []string, why string, now time.Time) (Copy, error) {
	into := GameFolder(dir, id)
	m := Meta{Game: id, Name: name, At: now, Why: why, Places: places, Print: fingerprint(places)}
	list := List(dir, id)
	if why == "auto" && len(list) > 0 {
		if last, err := readMeta(filepath.Join(into, list[0].File)); err == nil && last.Print == m.Print {
			return Copy{}, ErrSame
		}
	}
	if err := os.MkdirAll(into, 0o755); err != nil {
		return Copy{}, err
	}
	file := now.Format("2006-01-02 15-04-05")
	if why == "before" {
		file += " before restore"
	}
	out := filepath.Join(into, file+".zip")
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return Copy{}, err
	}
	z, n := zip.NewWriter(f), 0
	fail := func(err error) (Copy, error) {
		_ = f.Close()
		_ = os.Remove(tmp)
		return Copy{}, err
	}
	for i, p := range places {
		err := walk(p, func(rel string, fi fs.FileInfo) error {
			src, err := os.Open(filepath.Join(p, rel))
			if err != nil {
				return fmt.Errorf("%s: %w", fi.Name(), err) // a copy with a hole in it is worse than none
			}
			defer src.Close()
			h := &zip.FileHeader{Name: fmt.Sprintf("%d/%s", i, filepath.ToSlash(rel)), Method: zip.Deflate, Modified: fi.ModTime()}
			w, err := z.CreateHeader(h)
			if err != nil {
				return err
			}
			if _, err = io.Copy(w, src); err != nil {
				return fmt.Errorf("%s: %w", fi.Name(), err)
			}
			n++
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return fail(err)
		}
	}
	if n == 0 {
		return fail(ErrNone)
	}
	w, err := z.Create("smile-booster.json")
	if err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(w).Encode(m); err != nil {
		return fail(err)
	}
	if err := z.Close(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		return fail(err)
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Remove(tmp)
		return Copy{}, err
	}
	if why != "before" {
		trim(dir, id)
	}
	st, _ := os.Stat(out)
	c := Copy{File: filepath.Base(out), At: now.Unix(), Why: why}
	if st != nil {
		c.Size = st.Size()
	}
	return c, nil
}

// trim keeps the newest copies. The ones the user made himself are only
// counted among themselves, so automatic ones never push them out.
func trim(dir, id string) {
	n := map[string]int{}
	for _, c := range List(dir, id) {
		n[c.Why]++
		if n[c.Why] > Keep {
			_ = os.Remove(filepath.Join(GameFolder(dir, id), c.File))
		}
	}
}

func readMeta(file string) (Meta, error) {
	var m Meta
	z, err := zip.OpenReader(file)
	if err != nil {
		return m, err
	}
	defer z.Close()
	f, err := z.Open("smile-booster.json")
	if err != nil {
		return m, err
	}
	defer f.Close()
	return m, json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&m)
}

// List is a game's copies, newest first.
func List(dir, id string) []Copy {
	files, _ := filepath.Glob(filepath.Join(escGlob(GameFolder(dir, id)), "*.zip"))
	out := []Copy{}
	for _, f := range files {
		m, err := readMeta(f)
		st, err2 := os.Stat(f)
		if err != nil || err2 != nil || m.Game != id {
			continue
		}
		out = append(out, Copy{File: filepath.Base(f), At: m.At.Unix(), Size: st.Size(), Why: m.Why})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File > out[j].File })
	return out
}

func escGlob(p string) string {
	if filepath.Separator == '\\' {
		return strings.ReplaceAll(p, "[", "[[]")
	}
	return strings.NewReplacer("[", `\[`, "*", `\*`, "?", `\?`).Replace(p)
}

// Restore puts a copy back where it came from. What is there now is copied
// first. Files made since are left where they are.
func Restore(dir, id, file string, now time.Time) error {
	if filepath.Base(file) != file || !strings.HasSuffix(file, ".zip") {
		return errors.New("bad name")
	}
	src := filepath.Join(GameFolder(dir, id), file)
	m, err := readMeta(src)
	if err != nil {
		return err
	}
	if m.Game != id || len(m.Places) == 0 {
		return errors.New("not this game's copy")
	}
	if _, err := Backup(dir, id, m.Name, m.Places, "before", now); err != nil && !errors.Is(err, ErrNone) {
		return err
	}
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		num, rel, ok := strings.Cut(f.Name, "/")
		i := -1
		if ok {
			if _, err := fmt.Sscanf(num, "%d", &i); err != nil {
				i = -1
			}
		}
		rel = filepath.FromSlash(rel)
		if i < 0 || i >= len(m.Places) || f.FileInfo().IsDir() {
			continue
		}
		if !filepath.IsLocal(rel) {
			return errors.New("a file points outside its folder")
		}
		if err := putBack(f, filepath.Join(m.Places[i], rel)); err != nil {
			return err
		}
	}
	return nil
}

func putBack(f *zip.File, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	tmp := to + ".sbtmp"
	w, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if e := w.Close(); err == nil {
		err = e
	}
	if err == nil {
		_ = os.Chtimes(tmp, f.Modified, f.Modified)
		err = os.Rename(tmp, to)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
