package booster

import "testing"

func TestGameDir(t *testing.T) {
	for p, want := range map[string]string{
		`e:\program files (x86)\steam\steamapps\common\ARK Survival Ascended\ShooterGame\Binaries\Win64\ArkAscended.exe`: `e:\program files (x86)\steam\steamapps\common\ARK Survival Ascended`,
		`E:\Battlestate Games\Escape from Tarkov\EscapeFromTarkov.exe`:                                                   `E:\Battlestate Games\Escape from Tarkov`,
		`C:\XboxGames\Forza\Content\f.exe`:                             `C:\XboxGames\Forza`,
		`D:\Epic Games\Fortnite\FortniteGame\Binaries\Win64\F.exe`:     `D:\Epic Games\Fortnite`,
		`C:\Riot Games\VALORANT\live\ShooterGame\Binaries\Win64\V.exe`: `C:\Riot Games\VALORANT\live`,
		`D:\Games\Old\Binaries\Win32\o.exe`:                            `D:\Games\Old`,
		`D:\Games\bin\o.exe`:                                           ``,
		`E:\Program Files (x86)\Hearthstone\Hearthstone.exe`:           `E:\Program Files (x86)\Hearthstone`,
		`C:\Program Files\x.exe`:                                       ``, `D:\x.exe`: ``, ``: ``,
	} {
		if got := GameDir(FoundGame{Path: p}); got != want {
			t.Errorf("%s: %q", p, got)
		}
	}
	if acfSizeOf("\"SizeOnDisk\"\t\t\"107374182400\"") != 100<<30 || acfSizeOf("x") != 0 {
		t.Error("size")
	}
}
