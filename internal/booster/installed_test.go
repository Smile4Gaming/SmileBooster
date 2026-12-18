package booster

import (
	"os"
	"path/filepath"
	"strings"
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
	name, dir, id := steamApp("\"AppState\"\n{\n\t\"appid\"\t\t\"359550\"\n\t\"name\"\t\t\"Tom Clancy's Rainbow Six Siege\"\n\t\"installdir\"\t\t\"Tom Clancy's Rainbow Six Siege\"\n}")
	if name != "Tom Clancy's Rainbow Six Siege" || dir != name || id != "359550" {
		t.Fatalf("acf: %q %q %q", name, dir, id)
	}
	if !notAGame("Steamworks Common Redistributables") || notAGame("DayZ") {
		t.Fatal("not-a-game names")
	}
}

func TestEpicItem(t *testing.T) {
	name, exe, app, ok := epicItem([]byte(`{"DisplayName":"Fortnite","InstallLocation":"C:\\Epic\\Fortnite","LaunchExecutable":"FortniteGame/Binaries/Win64/FortniteLauncher.exe","AppName":"Fortnite","AppCategories":["public","games","applications"]}`))
	if !ok || name != "Fortnite" || app != "Fortnite" || filepath.Base(filepath.FromSlash(exe)) != "FortniteLauncher.exe" {
		t.Fatalf("epic: %v %q %q %q", ok, name, exe, app)
	}
	if _, _, _, ok := epicItem([]byte(`{"DisplayName":"Unreal Engine","InstallLocation":"C:\\UE","LaunchExecutable":"x.exe","AppCategories":["engines"]}`)); ok {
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

func TestSteamPictures(t *testing.T) {
	root := t.TempDir()
	put := func(p string) {
		full := filepath.Join(root, "appcache", "librarycache", filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, []byte("x"), 0o644)
	}
	put("730_library_600x900.jpg") // older Steam
	put("730_header.jpg")
	put("570/abc123/library_600x900.jpg") // newer Steam: a folder per game
	put("570/library_hero.jpg")
	put("570/logo.png")
	if c, h, _ := steamPictures(root, "730"); filepath.Base(c) != "730_library_600x900.jpg" || filepath.Base(h) != "730_header.jpg" {
		t.Fatalf("730: %q %q", c, h)
	}
	if c, h, l := steamPictures(root, "570"); !strings.HasSuffix(filepath.ToSlash(c), "570/abc123/library_600x900.jpg") || filepath.Base(h) != "library_hero.jpg" || filepath.Base(l) != "logo.png" {
		t.Fatalf("570: %q %q %q", c, h, l)
	}
	if c, _, _ := steamPictures(root, "999"); c != "" {
		t.Fatal("no pictures for an unknown game")
	}
}

func TestMSGameConfig(t *testing.T) {
	cfg := []byte(`<Game><ShellVisuals DefaultDisplayName="Forza Horizon 5" PublisherDisplayName="Xbox Game Studios" StoreLogo="StoreLogo.png" Square150x150Logo="Logo150.png" Square480x480Logo="Logo480.png" SplashScreenImage="Splash.png"/></Game>`)
	if n, l, s := msGameConfig(cfg); n != "Forza Horizon 5" || l != "Logo480.png" || s != "Splash.png" {
		t.Fatalf("%q %q %q", n, l, s)
	}
	if n, l, _ := msGameConfig([]byte(`<ShellVisuals DefaultDisplayName="ms-resource:Name" StoreLogo="S.png"/>`)); n != "" || l != "S.png" {
		t.Fatalf("resource name: %q %q", n, l)
	}
}

func TestLaunchCommands(t *testing.T) {
	u := `"C:\Riot Games\Riot Client\RiotClientServices.exe" --uninstall-product=valorant --uninstall-patchline=live`
	if got := riotLaunch(u); got != `"C:\Riot Games\Riot Client\RiotClientServices.exe" --launch-product=valorant --launch-patchline=live` {
		t.Fatalf("riot: %q", got)
	}
	if riotLaunch(`"C:\x\unins000.exe"`) != "" {
		t.Fatal("not a Riot game")
	}
	for cmd, want := range map[string][2]string{
		"steam://rungameid/730": {"", "steam://rungameid/730"},
		`"C:\Riot Games\Riot Client\RiotClientServices.exe" --launch-product=valorant`: {`C:\Riot Games\Riot Client\RiotClientServices.exe`, "--launch-product=valorant"},
		`C:\Games\X\x.exe -windowed`: {`C:\Games\X\x.exe`, "-windowed"},
		`C:\Games\X\x.exe`:           {`C:\Games\X\x.exe`, ""},
	} {
		if p, a := SplitLaunch(cmd); p != want[0] || a != want[1] {
			t.Errorf("%s: %q %q", cmd, p, a)
		}
	}
}
