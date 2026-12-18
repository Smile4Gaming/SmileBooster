// Package booster contains the game-mode logic: detecting games, freezing the
// apps the user picked, cleaning temp files and choosing what is safe.
package booster

import (
	"strings"
)

// Protected processes are never frozen: Windows itself, drivers, security, anti-cheat.
var Protected = toSet(
	"system", "system idle process", "idle", "registry", "memory compression", "secure system",
	"smss.exe", "csrss.exe", "wininit.exe", "winlogon.exe", "services.exe", "lsass.exe",
	"lsaiso.exe", "lsm.exe", "svchost.exe", "dwm.exe", "explorer.exe", "fontdrvhost.exe",
	"sihost.exe", "ctfmon.exe", "taskhostw.exe", "runtimebroker.exe", "startmenuexperiencehost.exe",
	"shellexperiencehost.exe", "shellhost.exe", "textinputhost.exe", "applicationframehost.exe",
	"audiodg.exe", "conhost.exe", "dllhost.exe", "wudfhost.exe", "dashost.exe", "spoolsv.exe",
	"wlanext.exe", "sgrmbroker.exe", "lockapp.exe", "logonui.exe", "userinit.exe", "consent.exe",
	"werfault.exe", "wermgr.exe", "trustedinstaller.exe", "tiworker.exe", "msiexec.exe",
	"taskmgr.exe", "searchhost.exe", "searchindexer.exe", "searchapp.exe",
	"msmpeng.exe", "nissrv.exe", "mpdefendercoreservice.exe", "securityhealthservice.exe",
	"securityhealthsystray.exe", "smartscreen.exe", "mpcmdrun.exe",
	"powershell.exe", "pwsh.exe", "cmd.exe", "windowsterminal.exe", "openconsole.exe",
	"smilebooster.exe", "smileboostersetup.exe", "gamebooster.exe", "gameboostersetup.exe",
	// GPU / audio drivers & services
	"nvcontainer.exe", "nvdisplay.container.exe", "nvsphelper64.exe", "nvidia web helper.exe",
	"amdrsserv.exe", "amdrssrcext.exe", "atiesrxx.exe", "atieclxx.exe", "amdfendrsr.exe",
	"amdow.exe", "igfxem.exe", "igfxcuiservice.exe", "igfxhk.exe", "intelcphdcpsvc.exe",
	"rtkauduservice64.exe", "ravbg64.exe", "nahimicsvc64.exe", "nahimicsvc32.exe",
	// anti-cheat: freezing these gets you kicked or banned
	"easyanticheat.exe", "easyanticheat_eos.exe", "beservice.exe", "beservice_x64.exe",
	"vgc.exe", "vgtray.exe", "faceit.exe", "faceitservice.exe", "faceitclient.exe",
	"gameguard.exe", "gamemon.exe", "gamemon64.exe", "xigncode3.exe", "sguard64.exe",
	"sguardsvc64.exe", "eaanticheat.gameservice.exe", "eaanticheat.installer.exe",
	"esea client.exe", "eseaclient.exe", "zakynthos.exe",
)

var protectedKeywords = []string{"anticheat", "anti-cheat", "battleye", "easyanticheat",
	"vanguard", "gameguard", "xigncode", "nprotect", "sguard"}

// Caution lists apps that may be frozen, with a warning shown in the list.
var Caution = map[string]string{
	"steam.exe":               "ألعاب Steam تحتاجه شغال — البرنامج يتجاهله تلقائياً إذا اللعبة من Steam",
	"steamwebhelper.exe":      "واجهة Steam — تقدر توقفها بس أوفرلاي Steam ما بيشتغل",
	"steamservice.exe":        "خدمة Steam",
	"epicgameslauncher.exe":   "بعض ألعاب Epic تحتاجه شغال",
	"epicwebhelper.exe":       "واجهة Epic",
	"battle.net.exe":          "ألعاب Blizzard تحتاجه",
	"agent.exe":               "خدمة Battle.net",
	"riotclientservices.exe":  "VALORANT و LoL يحتاجونه — لا توقفه",
	"riotclientux.exe":        "واجهة Riot",
	"eadesktop.exe":           "ألعاب EA تحتاجه",
	"eabackgroundservice.exe": "خدمة EA",
	"upc.exe":                 "Ubisoft Connect — ألعاب Ubisoft تحتاجه",
	"ubisoftconnect.exe":      "ألعاب Ubisoft تحتاجه",
	"galaxyclient.exe":        "GOG Galaxy",
	"discord.exe":             "إذا وقفته بينقطع الصوت والمحادثة",
	"spotify.exe":             "الأغاني بتوقف",
	"obs64.exe":               "التسجيل والبث بيوقف",
	"nvidia share.exe":        "أوفرلاي NVIDIA والتسجيل",
	"nvidia overlay.exe":      "أوفرلاي NVIDIA",
	"radeonsoftware.exe":      "أوفرلاي AMD",
	"msedgewebview2.exe":      "تستخدمه برامج كثيرة (Teams، Widgets...)",
}

// IsProtected reports whether a process must never be frozen.
func IsProtected(name string) bool {
	n := strings.ToLower(name)
	if Protected[n] {
		return true
	}
	for _, k := range protectedKeywords {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- game detection helpers

var libraryHints = []string{
	`\steamapps\common\`, `\epic games\`, `\xboxgames\`, `\riot games\`, `\ea games\`,
	`\ubisoft game launcher\games\`, `\gog galaxy\games\`, `\gog games\`, `\rockstar games\`,
	`\battlestate games\`, `\games\`,
	// Minecraft (Java) runs in the Java that comes with its launcher
	`\minecraft launcher\runtime\`, `\microsoft.4297127d64ec6_8wekyb3d8bbwe\localcache\local\runtime\`,
	`\.minecraft\runtime\`,
}

var notGameNames = toSet(
	"riotclientservices.exe", "riotclientux.exe", "riotclientuxrender.exe",
	"riotclientcrashhandler.exe", "unitycrashhandler64.exe", "unitycrashhandler32.exe",
	"crashreportclient.exe", "crashpad_handler.exe", "steamwebhelper.exe",
	"steamerrorreporter.exe", "steamerrorreporter64.exe", "cefsharp.browsersubprocess.exe",
	"qtwebengineprocess.exe", "epicgameslauncher.exe", "epicwebhelper.exe",
	"eadesktop.exe", "eabackgroundservice.exe", "rockstarservice.exe",
	"socialclubhelper.exe", "launcher.exe", "launcherpatcher.exe", "dxsetup.exe",
	"node.exe", "python.exe", "pythonw.exe", "dotnet.exe", "start_protected_game.exe", "dayzdiag_x64.exe",
)

// (only "crash" words that are helpers: Crash Bandicoot is a game)
var notGameWords = []string{"setup", "unins", "install", "crashhandler", "crashpad", "crashsender", "crashup",
	"crashdump", "crash_", "report", "helper", "handler", "utility", "updater", "uploader", "overlay",
	"redist", "prereq", "webhelper", "browser", "service", "launcher"}

// FullscreenIgnore are full-screen apps that are not games.
var FullscreenIgnore = toSet(
	"chrome.exe", "msedge.exe", "firefox.exe", "opera.exe", "opera_gx.exe", "brave.exe",
	"vivaldi.exe", "vlc.exe", "mpc-hc64.exe", "mpc-hc.exe", "mpc-be64.exe", "potplayermini64.exe",
	"potplayer64.exe", "wmplayer.exe", "microsoft.media.player.exe", "video.ui.exe",
	"powerpnt.exe", "explorer.exe", "applicationframehost.exe", "netflix.exe", "obs64.exe",
	"discord.exe", "steam.exe", "steamwebhelper.exe", "smilebooster.exe", "gamebooster.exe", "msedgewebview2.exe",
)

// LooksLikeGameExe filters out launchers, installers and helpers.
func LooksLikeGameExe(name string) bool {
	n := strings.ToLower(name)
	if !strings.HasSuffix(n, ".exe") || notGameNames[n] || IsProtected(n) {
		return false
	}
	stem := strings.TrimSuffix(n, ".exe")
	for _, w := range notGameWords {
		if strings.Contains(stem, w) {
			return false
		}
	}
	return true
}

// InLibrary reports whether an exe path is inside a known game-library folder.
func InLibrary(exePath string) bool {
	p := strings.ToLower(strings.ReplaceAll(exePath, "/", `\`))
	if p == "" {
		return false
	}
	for _, h := range libraryHints {
		if strings.Contains(p, h) {
			return true
		}
	}
	return false
}

func toSet(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, i := range items {
		m[i] = true
	}
	return m
}
