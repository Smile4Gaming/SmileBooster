//go:build windows

// Smile Booster: freezes background apps while you play, cleans temp files,
// frees RAM and shows CPU / GPU temperatures in a floating window.
package main

import (
	"fmt"
	"gamebooster/internal/i18n"
	"gamebooster/internal/sysdir"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/crash"
	"gamebooster/internal/install"
	"gamebooster/internal/screentr"
	"gamebooster/internal/studio"
	"gamebooster/internal/ui"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

func init() {
	// Windows GUI code (WebView2, tray, overlay) must stay on the main thread.
	runtime.LockOSThread()
}

func has(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// flagValue returns the value after a flag ("--color x" or "--color=x").
func flagValue(args []string, flag string) (string, bool) {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1], true
		}
		if strings.HasPrefix(a, flag+"=") {
			return strings.TrimPrefix(a, flag+"="), true
		}
	}
	return "", false
}

func main() {
	args := os.Args[1:]
	dir := config.Dir()
	config.OpenLog(dir)
	i18n.SetLang(config.SavedLang(dir))
	log.SetFlags(0)
	log.SetOutput(config.Log) // library messages go to our log file
	defer func() {
		if r := recover(); r != nil {
			config.Logf(i18n.T("خطأ غير متوقع: %v\n%s"), r, debug.Stack())
			crash.Note(fmt.Sprintf("panic: %v\n\n%s", r, debug.Stack())) // shown, with a way to report it, the next time it opens
			w32.MessageBox(0, fmt.Sprintf(i18n.T("صار خطأ غير متوقع وانقفل البرنامج.\nالتفاصيل في ملف السجل:\n%s"), config.Log.Path()),
				config.AppTitle, w32.MB_OK|w32.MB_ICONERROR)
		}
	}()

	// Windows starts the program in the folder of the file that was double-
	// clicked; nothing should ever be looked for there
	leaveFolder := func(v string) string {
		if p, err := filepath.Abs(v); err == nil && v != "" {
			v = p
		}
		_ = os.Chdir(sysdir.System())
		return v
	}

	// the clip studio runs as its own window and process
	if v, ok := flagValue(args, "--studio"); ok {
		v = leaveFolder(v)
		ui.CrashBegin("studio")
		if has(args, "--smart") {
			studio.RunSmart(v)
		} else {
			studio.Run(v, has(args, "--trim"))
		}
		crash.End()
		return
	}
	// a picture of the screen, shown again in Arabic over it
	if v, ok := flagValue(args, "--screen-tr"); ok {
		place, _ := flagValue(args, v)
		leaveFolder("")
		ui.CrashBegin("translation")
		screentr.Run(v, place)
		crash.End()
		return
	}
	if has(args, "--studio-new") {
		leaveFolder("")
		ui.CrashBegin("studio")
		studio.RunEmpty()
		crash.End()
		return
	}
	// a saved studio project (also what a double click on a .sbproj file runs)
	if v, ok := flagValue(args, "--project"); ok {
		v = leaveFolder(v)
		ui.CrashBegin("studio")
		studio.OpenProject(v)
		crash.End()
		return
	}

	leaveFolder("")

	// Stream Deck / shortcuts: SmileBooster.exe --color "Profile name" | normal | next
	if v, ok := flagValue(args, "--color"); ok {
		ui.ColorCommand(v)
		return
	}

	// Stream Deck: SmileBooster.exe --rec toggle | marker | replay
	if v, ok := flagValue(args, "--rec"); ok {
		if v != "marker" && v != "replay" {
			v = "toggle"
		}
		if ui.SendCommand("rec", v) {
			return
		}
		// not running: start normally; the program runs the command once it's up
	}

	if has(args, "--uninstall") {
		install.Uninstall(has(args, "--quiet"))
		return
	}

	admin := winsys.IsAdmin()
	if !admin && !has(args, "--no-elevate") {
		// 1) our scheduled task starts us as admin without a UAC prompt
		//    (not when we were just started by it: then this account has no admin rights)
		if !has(args, "--from-task") && winsys.TaskExists(winsys.LaunchTask) && winsys.RunTask(winsys.LaunchTask) {
			return
		}
		// 2) otherwise the normal UAC prompt
		if winsys.RelaunchAsAdmin(append(args, "--no-elevate")) {
			return
		}
		// the user said no: keep going with limited features
	}

	if has(args, "--no-single") {
		time.Sleep(1500 * time.Millisecond) // let the old copy close first
	}
	if ok, _ := winsys.SingleInstance(); !ok && !has(args, "--no-single") {
		return // the running copy shows its window instead
	}

	store := config.Open(filepath.Join(dir, "settings.json"), config.Defaults(winsys.HasBattery()))
	i18n.SetLang(store.Get().Lang)
	config.Logf(i18n.T("تشغيل %s %s | مسؤول: %v"), config.AppTitle, config.Version, admin)
	if admin {
		go winsys.EnsureLaunchTask()
	}
	// started by a Stream Deck button: stay in the tray so the game keeps focus
	minimized := has(args, "--minimized") || store.Get().StartMinimized || ui.PendingCommand() != ""
	ui.CrashBegin("app")
	ui.Run(store, dir, admin, minimized)
	crash.End()
}
