package booster

import "testing"

func TestSteamTimes(t *testing.T) {
	got := steamTimes(`"UserLocalConfigStore"
{
	"friends" { "1" { "name" "a \"quoted\" { name" } }
	"Software" { "Valve" { "Steam" {
		"apps"
		{
			"359550" { "LastPlayed" "1798222774" "cloud" { "last_sync_state" "synchronized" } "playtime" "24978" "Playtime2wks" "375" "autocloud" { "lastlaunch" "1" } }
			"730" { "LastPlayed" "5" "Playtime" "351" }
			"10" { "eula" "1" }
		}
	} } }
	"apptickets" { "359550" "08" }
}`)
	if g := got["359550"]; g.Seconds != 24978*60 || g.Last != 1798222774 {
		t.Fatalf("%+v", got)
	}
	if got["730"].Seconds != 351*60 || len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestSteamLastUser(t *testing.T) {
	v := `"users" { "76561197960265729" { "AccountName" "x" "MostRecent" "0" } "76561198122316778" { "PersonaName" "y" "MostRecent" "1" } }`
	if id := steamLastUser(v); id != "162051050" {
		t.Fatal(id)
	}
}
