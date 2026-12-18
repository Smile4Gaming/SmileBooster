package booster

import (
	"fmt"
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
	// two games with the same exe name are both kept, each with its own ID;
	// the same file found twice is kept once
	list := tidyFound([]FoundGame{{Name: "B", Path: `x/B.exe`}, {Name: "a", Path: `y/A.exe`}, {Name: "A again", Path: `z/a.exe`},
		{Name: "a twice", Path: `y/A.exe`}, {Name: "Setup", Path: `s/setup.exe`}})
	if len(list) != 3 || list[0].ID != "a.exe" || list[1].ID != "a.exe~2" || list[2].Name != "B" {
		t.Fatalf("tidy: %+v", list)
	}
	// a Steam game whose exe wasn't found is kept (it starts through Steam);
	// a folder with no way to start it isn't; a launcher is kept when marked
	list = tidyFound([]FoundGame{{ID: "steam-1", Name: "Hades", Path: `lib/Hades`, Launch: "steam://rungameid/1", NoAuto: true},
		{Name: "Nothing", Path: `lib/Nothing`}, {Name: "Minecraft", Path: `mc/MinecraftLauncher.exe`, NoAuto: true},
		{Name: "Rockstar Games Launcher", Path: `r/Launcher.exe`}})
	if len(list) != 2 || list[0].ID != "steam-1" || list[0].Exe != "" || list[1].Exe != "minecraftlauncher.exe" {
		t.Fatalf("tidy (no exe): %+v", list)
	}
}

// folders laid out like the games on a real PC
func TestPickGameExeReal(t *testing.T) {
	root := t.TempDir()
	put := func(p string, size int) {
		full := filepath.Join(root, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, make([]byte, size), 0o644)
	}
	pick := func(dir string, names ...string) string {
		return filepath.Base(pickGameExe(filepath.Join(root, dir), names...))
	}
	// Unity: the game's exe is a small starter next to <name>_Data
	put("Mini Motorways/Mini Motorways.exe", 650<<10)
	put("Mini Motorways/Mini Motorways_Data/globalgamemanagers", 10)
	put("Mini Motorways/UnityCrashHandler32.exe", 1<<20)
	put("Mini Motorways/UnityPlayer.dll", 23<<20)
	if got := pick("Mini Motorways", "Mini Motorways"); got != "Mini Motorways.exe" {
		t.Fatalf("unity: %s", got)
	}
	// Unity with a big helper deep in its data folder (Aimlabs)
	put("Aim Lab/AimLab_tb.exe", 650<<10)
	put("Aim Lab/AimLab_tb_Data/StreamingAssets/DeepL/AimLabLinksHandler.exe", 40<<20)
	if got := pick("Aim Lab", "Aimlabs"); got != "AimLab_tb.exe" {
		t.Fatalf("unity data: %s", got)
	}
	// Godot: <name>.exe next to <name>.pck, and a bigger tool beside it
	put("Brotato/Brotato.exe", 30<<20)
	put("Brotato/Brotato.pck", 10)
	put("Brotato/GodotWorkshopUtility.exe", 60<<20)
	if got := pick("Brotato", "Brotato"); got != "Brotato.exe" {
		t.Fatalf("godot: %s", got)
	}
	// a data folder with thousands of files before the game's folder (Hades)
	for i := 0; i < 4500; i++ {
		put(fmt.Sprintf("Hades/Content/Audio/f%04d.bank", i), 1)
	}
	put("Hades/x64/Hades.exe", 2<<20)
	put("Hades/x86/Hades.exe", 2<<20)
	if got := pickGameExe(filepath.Join(root, "Hades"), "Hades"); !strings.Contains(filepath.ToSlash(got), "/x64/") {
		t.Fatalf("hades: %s", got)
	}
	// a game whose name has "crash" in it
	put("Crash/CrashBandicootNSaneTrilogy.exe", 29<<20)
	if got := pick("Crash", "Crash Bandicoot™ N. Sane Trilogy"); got != "CrashBandicootNSaneTrilogy.exe" {
		t.Fatalf("crash: %s", got)
	}
	// a test build bigger than the game (DayZ), and node.exe from a mod (HITMAN)
	put("DayZ/DayZ_x64.exe", 30<<20)
	put("DayZ/DayZDiag_x64.exe", 40<<20)
	put("DayZ/DayZLauncher.exe", 5<<20)
	if got := pick("DayZ", "DayZ"); got != "DayZ_x64.exe" {
		t.Fatalf("dayz: %s", got)
	}
	put("HITMAN 3/Launcher.exe", 10<<20)
	put("HITMAN 3/Peacock/nodedist/node.exe", 80<<20)
	put("HITMAN 3/Retail/HITMAN3.exe", 50<<20)
	if got := pick("HITMAN 3", "HITMAN World of Assassination"); got != "HITMAN3.exe" {
		t.Fatalf("hitman: %s", got)
	}
	// a leftover folder (the game was uninstalled): nothing
	put("Grand Theft Auto V/commandline.txt", 26)
	if got := pickGameExe(filepath.Join(root, "Grand Theft Auto V")); got != "" {
		t.Fatalf("leftover: %s", got)
	}
}

func TestFolderGames(t *testing.T) {
	root := t.TempDir()
	put := func(p string, size int) {
		full := filepath.Join(root, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, make([]byte, size), 0o644)
	}
	put("Games/Game One/one.exe", 5<<20)
	put("Games/Game Two/bin/two.exe", 5<<20)
	put("Games/Empty/readme.txt", 5)
	put("Single/thegame.exe", 5<<20) // a folder that is itself one game
	got := FolderGames([]string{filepath.Join(root, "Games"), filepath.Join(root, "Single"), filepath.Join(root, "Missing")})
	if len(got) != 3 || got[0].Name != "Game One" || got[1].Name != "Game Two" || got[2].Name != "Single" || got[0].From != "folder" {
		t.Fatalf("folders: %+v", got)
	}
}

func TestBattleNetGame(t *testing.T) {
	ow := `"C:\ProgramData\Battle.net\Agent\Blizzard Uninstaller.exe" --lang=enUS --uid=prometheus --displayname="Overwatch"`
	if b, uid, code := battleNetGame(ow); !b || uid != "prometheus" || code != "Pro" {
		t.Fatalf("overwatch: %v %s %s", b, uid, code)
	}
	if _, _, code := battleNetGame(`"C:\ProgramData\Battle.net\Agent\Blizzard Uninstaller.exe" --uid=zeus`); code != "ZEUS" {
		t.Fatalf("cold war: %s", code)
	}
	if b, uid, _ := battleNetGame(`"C:\ProgramData\Battle.net\Agent\Blizzard Uninstaller.exe" --uid=battle.net`); !b || uid != "battle.net" {
		t.Fatal("battle.net itself")
	}
	if b, _, _ := battleNetGame(`"C:\Program Files\Foo\uninstall.exe"`); b {
		t.Fatal("not blizzard")
	}
	if !LooksLikeGameExe("CrashBandicootNSaneTrilogy.exe") || LooksLikeGameExe("node.exe") || LooksLikeGameExe("RockstarErrorHandler.exe") ||
		LooksLikeGameExe("UnityCrashHandler64.exe") || LooksLikeGameExe("GodotWorkshopUtility.exe") {
		t.Fatal("game exe names")
	}
	if !InLibrary(`C:\Users\me\AppData\Local\Packages\Microsoft.4297127D64EC6_8wekyb3d8bbwe\LocalCache\Local\runtime\java-runtime-delta\windows-x64\java-runtime-delta\bin\javaw.exe`) {
		t.Fatal("minecraft java")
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
