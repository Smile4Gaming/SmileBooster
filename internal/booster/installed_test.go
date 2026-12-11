package booster

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSteamFiles(t *testing.T) {
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
		"apps" { "228980" "1" }
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
	}
}`
	libs := steamLibraries(vdf)
	if len(libs) != 2 || libs[0] != `C:\Program Files (x86)\Steam` || libs[1] != `D:\SteamLibrary` {
		t.Fatalf("libraries: %q", libs)
	}
	name, dir := steamApp("\"AppState\"\n{\n\t\"appid\"\t\t\"359550\"\n\t\"name\"\t\t\"Tom Clancy's Rainbow Six Siege\"\n\t\"installdir\"\t\t\"Tom Clancy's Rainbow Six Siege\"\n}")
	if name != "Tom Clancy's Rainbow Six Siege" || dir != name {
		t.Fatalf("acf: %q %q", name, dir)
	}
	if !notAGame("Steamworks Common Redistributables") || notAGame("DayZ") {
		t.Fatal("not-a-game names")
	}
}

func TestEpicItem(t *testing.T) {
	name, exe, ok := epicItem([]byte(`{"DisplayName":"Fortnite","InstallLocation":"C:\\Epic\\Fortnite","LaunchExecutable":"FortniteGame/Binaries/Win64/FortniteLauncher.exe","AppCategories":["public","games","applications"]}`))
	if !ok || name != "Fortnite" || filepath.Base(filepath.FromSlash(exe)) != "FortniteLauncher.exe" {
		t.Fatalf("epic: %v %q %q", ok, name, exe)
	}
	if _, _, ok := epicItem([]byte(`{"DisplayName":"Unreal Engine","InstallLocation":"C:\\UE","LaunchExecutable":"x.exe","AppCategories":["engines"]}`)); ok {
		t.Fatal("an engine is not a game")
	}
}

func TestPickGameExe(t *testing.T) {
	root := t.TempDir()
	put := func(p string, size int) {
		full := filepath.Join(root, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, make([]byte, size), 0o644)
	}
	// an Unreal game: a small starter at the top, the real game deeper down
	put("Game/Game.exe", 2<<20)
	put("Game/ShooterGame/Binaries/Win64/Shooter-Win64-Shipping.exe", 80<<20)
	put("Game/_CommonRedist/vcredist_x64.exe", 30<<20)
	put("Game/Engine/Binaries/Win64/CrashReportClient.exe", 20<<20)
	if got := filepath.Base(pickGameExe(filepath.Join(root, "Game"))); got != "Shooter-Win64-Shipping.exe" {
		t.Fatalf("unreal: %s", got)
	}
	// a plain game: the biggest exe that looks like a game
	put("Other/EscapeFromTarkov.exe", 3<<20)
	put("Other/BsgLauncher.exe", 60<<20)
	put("Other/UnityCrashHandler64.exe", 2<<20)
	put("Other/uninstall.exe", 9<<20)
	if got := filepath.Base(pickGameExe(filepath.Join(root, "Other"))); got != "EscapeFromTarkov.exe" {
		t.Fatalf("plain: %s", got)
	}
	// nothing but a tiny stub
	put("Stub/play.exe", 1000)
	if got := pickGameExe(filepath.Join(root, "Stub")); got != "" {
		t.Fatalf("stub: %s", got)
	}
	list := tidyFound([]FoundGame{{Name: "B", Path: `x/B.exe`}, {Name: "a", Path: `y/A.exe`}, {Name: "A again", Path: `z/a.exe`}, {Name: "Setup", Path: `s/setup.exe`}})
	if len(list) != 2 || list[0].Exe != "a.exe" || list[1].Name != "B" {
		t.Fatalf("tidy: %+v", list)
	}
}
