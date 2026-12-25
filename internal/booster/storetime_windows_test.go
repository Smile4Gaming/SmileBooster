//go:build windows

package booster

import (
	"path/filepath"
	"testing"
)

func TestGogTimes(t *testing.T) {
	db := filepath.Join(t.TempDir(), "galaxy-2.0.db")
	for _, q := range []string{"CREATE TABLE GameTimes (userId INTEGER, releaseKey TEXT, minutesInGame INTEGER)",
		"INSERT INTO GameTimes VALUES (1, 'gog_1207658924', 95), (1, 'steam_730', 10), (2, 'gog_1207658924', 5), (1, 'gog_5', 0)"} {
		if err := sqliteRows(db, q, 2|4, nil); err != nil {
			t.Fatal(err)
		}
	}
	m, err := gogTimes(db)
	if err != nil || len(m) != 1 || m["1207658924"].Seconds != 6000 {
		t.Fatalf("%v %+v", err, m)
	}
	if _, err := gogTimes(filepath.Join(t.TempDir(), "none.db")); err == nil {
		t.Fatal("a missing database gives nothing")
	}
	StoreTimes()(FoundGame{Launch: "steam://rungameid/730"}) // no Steam here: no harm
}
