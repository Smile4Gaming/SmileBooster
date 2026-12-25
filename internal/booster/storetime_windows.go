//go:build windows

package booster

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func steamRoot() string {
	root := filepath.FromSlash(regString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"))
	if root == "" {
		root = regString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath")
	}
	return root
}

// steamUserFile is the settings file of the account signed in to Steam now,
// or the one that was last (never another account's).
func steamUserFile() string {
	root := steamRoot()
	if root == "" {
		return ""
	}
	id := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam\ActiveProcess`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("ActiveUser"); err == nil && v != 0 {
			id = strconv.FormatUint(v, 10)
		}
		k.Close()
	}
	if id == "" {
		if b, err := os.ReadFile(filepath.Join(root, "config", "loginusers.vdf")); err == nil {
			id = steamLastUser(string(b))
		}
	}
	if id == "" {
		return ""
	}
	return filepath.Join(root, "userdata", id, "config", "localconfig.vdf")
}

// SteamUserDir is that account's own folder, where Steam Cloud keeps saves.
func SteamUserDir() string {
	f := steamUserFile()
	if f == "" {
		return ""
	}
	return filepath.Dir(filepath.Dir(f))
}

var storeCache struct {
	sync.Mutex
	file       string
	mod        time.Time
	steam, gog map[string]StoreTime
	gogMod     time.Time
}

// StoreTimes gives how long a store says a game was played (ok = the store knows).
func StoreTimes() func(g FoundGame) (StoreTime, bool) {
	c := &storeCache
	c.Lock()
	defer c.Unlock()
	if f := steamUserFile(); f != "" {
		if st, err := os.Stat(f); err == nil && (f != c.file || !st.ModTime().Equal(c.mod)) && st.Size() < 64<<20 {
			if b, err := os.ReadFile(f); err == nil {
				if m := steamTimes(string(b)); len(m) > 0 { // Steam may be writing it right now: the last good reading stays
					c.file, c.mod, c.steam = f, st.ModTime(), m
				}
			}
		}
	}
	db := filepath.Join(env("ProgramData", `C:\ProgramData`), "GOG.com", "Galaxy", "storage", "galaxy-2.0.db")
	if st, err := os.Stat(db); err == nil && !st.ModTime().Equal(c.gogMod) {
		if m, err := gogTimes(db); err == nil {
			c.gog, c.gogMod = m, st.ModTime()
		}
	}
	steam, gog := c.steam, c.gog
	return func(g FoundGame) (StoreTime, bool) {
		if id := SteamID(g.Launch); id != "" {
			t, ok := steam[id]
			return t, ok && t.Seconds > 0
		}
		if g.From == "GOG" && g.Store != "" {
			t, ok := gog[g.Store]
			return t, ok && t.Seconds > 0
		}
		return StoreTime{}, false
	}
}

// Windows comes with SQLite, which is what GOG Galaxy keeps its data in.
var (
	sqlite        = windows.NewLazySystemDLL("winsqlite3.dll")
	sqliteOpen    = sqlite.NewProc("sqlite3_open_v2")
	sqliteClose   = sqlite.NewProc("sqlite3_close_v2")
	sqlitePrepare = sqlite.NewProc("sqlite3_prepare_v2")
	sqliteStep    = sqlite.NewProc("sqlite3_step")
	sqliteText    = sqlite.NewProc("sqlite3_column_text")
	sqliteInt     = sqlite.NewProc("sqlite3_column_int64")
	sqliteEnd     = sqlite.NewProc("sqlite3_finalize")
)

// sqliteRows runs one question on a database opened with these flags (1 = only
// reading) and hands over each row: a text and a number.
func sqliteRows(file, query string, flags uintptr, row func(string, int64)) error {
	if err := sqliteOpen.Find(); err != nil {
		return err
	}
	name, err := windows.BytePtrFromString(filepath.ToSlash(file))
	if err != nil {
		return err
	}
	q, err := windows.BytePtrFromString(query)
	if err != nil {
		return err
	}
	var db, st uintptr
	r, _, _ := sqliteOpen.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&db)), flags, 0)
	defer sqliteClose.Call(db)
	if int32(r) != 0 {
		return errors.New("the database did not open")
	}
	if r, _, _ = sqlitePrepare.Call(db, uintptr(unsafe.Pointer(q)), ^uintptr(0), uintptr(unsafe.Pointer(&st)), 0); int32(r) != 0 {
		return errors.New("the database has another shape")
	}
	defer sqliteEnd.Call(st)
	for {
		r, _, _ = sqliteStep.Call(st)
		if int32(r) != 100 { // no more rows (101) or an error
			if int32(r) != 101 {
				return errors.New("the database is busy")
			}
			return nil
		}
		p, _, _ := sqliteText.Call(st, 0)
		n, _, _ := sqliteInt.Call(st, 1)
		if p != 0 && row != nil {
			row(windows.BytePtrToString(*(**byte)(unsafe.Pointer(&p))), int64(n))
		}
	}
}

// gogTimes reads GOG Galaxy's minutes per game, by the game's GOG number.
func gogTimes(db string) (map[string]StoreTime, error) {
	out := map[string]StoreTime{}
	err := sqliteRows(db, "SELECT releaseKey, SUM(minutesInGame) FROM GameTimes GROUP BY releaseKey", 1, func(k string, n int64) {
		if id, ok := strings.CutPrefix(k, "gog_"); ok && n > 0 {
			out[id] = StoreTime{Seconds: n * 60}
		}
	})
	return out, err
}
