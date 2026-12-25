//go:build windows

// Package install copies Smile Booster to Program Files, creates the shortcuts,
// registers it in "Apps & features" and removes it again.
package install

import (
	"fmt"
	"gamebooster/internal/i18n"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gamebooster/internal/booster"
	"gamebooster/internal/config"
	"gamebooster/internal/crash"
	"gamebooster/internal/pctools"
	"gamebooster/internal/proc"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

const (
	ExeName   = "SmileBooster.exe"
	uninstKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\SmileBooster`
	Publisher = "Smile Booster"
	LinkName  = "Smile Booster.lnk"

	// the old name of the program (Game Booster 2.0), removed when Smile Booster is installed
	legacyExe   = "gamebooster.exe"
	legacyKey   = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\GameBooster`
	legacyLink  = "Game Booster.lnk"
	legacyTasks = `\GameBooster\`
)

// DefaultDir is C:\Program Files\Smile Booster.
func DefaultDir() string {
	pf := os.Getenv("ProgramW6432")
	if pf == "" {
		pf = os.Getenv("ProgramFiles")
	}
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, "Smile Booster")
}

// InstalledDir returns where Smile Booster is installed ("" if not installed).
func InstalledDir() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("InstallLocation")
	return v
}

// Options chosen in the setup window.
type Options struct {
	Dir              string
	DesktopShortcut  bool
	StartWithWindows bool
	InstallPawnIO    bool
	Files            map[string][]byte // name -> content (SmileBooster.exe, PawnIO_setup.exe, ...)
}

// Progress reports a percentage and a status line.
type Progress func(pct int, text string)

// HasDesktopShortcut reports whether the desktop shortcut is there (an update keeps it).
func HasDesktopShortcut() bool {
	_, err := os.Stat(filepath.Join(publicDesktop(), LinkName))
	return err == nil
}

func commonPrograms() string {
	return filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs`)
}

func publicDesktop() string {
	if p := os.Getenv("PUBLIC"); p != "" {
		return filepath.Join(p, "Desktop")
	}
	return `C:\Users\Public\Desktop`
}

// CloseRunning asks running copies to close (they resume every frozen app
// first) and force-closes them after a timeout.
func CloseRunning(timeout time.Duration) {
	winsys.SignalQuit()
	self := proc.Self()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		running := false
		for _, p := range proc.List() {
			if (p.Name == strings.ToLower(ExeName) || p.Name == legacyExe) && p.PID != self {
				running = true
			}
		}
		if !running {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	crash.Forget(config.Dir()) // closed by the installer, not by themselves
	kill := func(pid uint32) {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
			_ = windows.TerminateProcess(h, 1)
			windows.CloseHandle(h)
		}
	}
	apps := map[uint32]bool{}
	snap := proc.List()
	for _, p := range snap {
		if (p.Name == strings.ToLower(ExeName) || p.Name == legacyExe) && p.PID != self {
			apps[p.PID] = true
			kill(p.PID)
		}
	}
	for _, p := range snap { // a recording engine left without its app would keep running
		if p.Name == "ffmpeg.exe" && apps[p.PPID] {
			kill(p.PID)
		}
	}
	time.Sleep(500 * time.Millisecond)
}

func writeFile(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		// file in use: replace it at the next restart
		w32.MoveFileExW.Call(w32.StrPtr(tmp), w32.StrPtr(path), 0x1|0x4) // REPLACE_EXISTING | DELAY_UNTIL_REBOOT
		return nil
	}
	return nil
}

// Install does the whole installation.
func Install(o Options, progress Progress) error {
	progress(5, i18n.T("جاري إغلاق النسخة الشغالة..."))
	CloseRunning(30 * time.Second) // long enough for a running recording to be saved

	progress(10, i18n.T("جاري حذف النسخة القديمة (Game Booster) إذا موجودة..."))
	removeLegacy()

	progress(15, i18n.T("جاري نسخ الملفات..."))
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return fmt.Errorf(i18n.T("ما قدرنا ننشئ المجلد: %v"), err)
	}
	var total int64
	for name, data := range o.Files {
		if err := writeFile(filepath.Join(o.Dir, name), data); err != nil {
			return fmt.Errorf(i18n.T("ما قدرنا ننسخ %s: %v"), name, err)
		}
		total += int64(len(data))
	}
	exe := filepath.Join(o.Dir, ExeName)

	progress(45, i18n.T("جاري إنشاء الاختصارات..."))
	desc := i18n.T("سرّع ألعابك وراقب الحرارة")
	_ = os.MkdirAll(commonPrograms(), 0o755)
	if err := winsys.CreateShortcut(filepath.Join(commonPrograms(), LinkName), exe, "", o.Dir, exe, desc); err != nil {
		config.Logf("start menu shortcut: %v", err)
	}
	desktop := filepath.Join(publicDesktop(), LinkName)
	if o.DesktopShortcut {
		if err := winsys.CreateShortcut(desktop, exe, "", o.Dir, exe, desc); err != nil {
			config.Logf("desktop shortcut: %v", err)
		}
	} else {
		_ = os.Remove(desktop)
	}

	progress(60, i18n.T("جاري تسجيل البرنامج في ويندوز..."))
	if err := register(o.Dir, total); err != nil {
		return fmt.Errorf(i18n.T("ما قدرنا نسجل البرنامج: %v"), err)
	}

	progress(70, i18n.T("جاري ضبط التشغيل بدون نافذة الصلاحيات..."))
	winsys.DeleteTask(winsys.LaunchTask)
	winsys.CreateTask(winsys.LaunchTask, exe, winsys.LaunchArgs, false, "")
	winsys.DeleteTask(winsys.StartupTask)
	if o.StartWithWindows {
		winsys.CreateTask(winsys.StartupTask, exe, winsys.StartupArgs, true, "")
	}

	if o.InstallPawnIO && winsys.PawnIOVersion() == "" {
		progress(80, i18n.T("جاري تثبيت تعريف PawnIO (لحرارة المعالج)..."))
		setup := filepath.Join(o.Dir, "PawnIO_setup.exe")
		cmd := exec.Command(setup, "-install", "-silent")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Run(); err != nil {
			config.Logf("PawnIO setup: %v", err)
		}
	}
	// RivaTuner's FPS overlay crashes WebView2 (black window when maximizing):
	// ask it to leave WebView2 alone (games keep their overlay)
	if p, err := winsys.RTSSKeepOut(); err != nil {
		config.Logf("RivaTuner: %v", err)
	} else if p != "" {
		config.Logf(i18n.T("RivaTuner ما راح يدخل على واجهة البرنامج بعد اليوم (عشان الشاشة ما تصير سودة): %s"), p)
	}
	restartRTSS() // so it reads that at once
	shellChanged()
	progress(100, i18n.T("تم التثبيت ✓"))
	return nil
}

func register(dir string, size int64) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstKey, registry.ALL_ACCESS|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	exe := filepath.Join(dir, ExeName)
	vals := map[string]string{
		"DisplayName":          config.AppTitle,
		"DisplayVersion":       config.Version,
		"Publisher":            Publisher,
		"DisplayIcon":          exe + ",0",
		"InstallLocation":      dir,
		"UninstallString":      `"` + exe + `" --uninstall`,
		"QuietUninstallString": `"` + exe + `" --uninstall --quiet`,
		"InstallDate":          time.Now().Format("20060102"),
		"Comments":             i18n.T("سرّع ألعابك وراقب الحرارة"),
	}
	for name, v := range vals {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	_ = k.SetDWordValue("EstimatedSize", uint32(size/1024))
	registerProjects(exe)
	return nil
}

// Project files (.sbproj) open in the studio with a double click.
const (
	projExt   = `SOFTWARE\Classes\.sbproj`
	projClass = `SOFTWARE\Classes\SmileBooster.Project`
	projProg  = "SmileBooster.Project"
)

func registerProjects(exe string) {
	set := func(path, name, val string) {
		k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE|registry.WOW64_64KEY)
		if err != nil {
			return
		}
		_ = k.SetStringValue(name, val)
		k.Close()
	}
	set(projExt, "", projProg)
	set(projClass, "", i18n.T("مشروع Smile Booster"))
	set(projClass+`\DefaultIcon`, "", exe+",0")
	set(projClass+`\shell\open\command`, "", `"`+exe+`" --project "%1"`)
}

func unregisterProjects() {
	for _, sub := range []string{`\shell\open\command`, `\shell\open`, `\shell`, `\DefaultIcon`, ""} {
		_ = registry.DeleteKey(registry.LOCAL_MACHINE, projClass+sub)
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, projExt, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
		v, _, _ := k.GetStringValue("")
		k.Close()
		if v == projProg { // only if it is still ours
			_ = registry.DeleteKey(registry.LOCAL_MACHINE, projExt)
		}
	}
}

func shellChanged() {
	w32.SHChangeNotify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED
}

// ---------------------------------------------------------------- uninstall

// Uninstall removes the program. Runs from SmileBooster.exe --uninstall.
func Uninstall(quiet bool) {
	if !winsys.IsAdmin() {
		args := []string{"--uninstall", "--no-elevate"}
		if quiet {
			args = append(args, "--quiet")
		}
		winsys.RelaunchAsAdmin(args)
		return
	}
	title := config.AppTitle
	if !quiet && w32.MessageBox(0, i18n.T("تبي تحذف Smile Booster من جهازك؟"), title, w32.MB_YESNO|w32.MB_ICONQUESTION) != w32.IDYES {
		return
	}
	CloseRunning(30 * time.Second) // long enough for a running recording to be saved
	// make sure nothing stays frozen
	booster.NewSuspender(filepath.Join(config.Dir(), "suspended.json")).Recover()

	dir := InstalledDir()
	if dir == "" {
		dir = filepath.Dir(winsys.ExePath())
	}
	winsys.DeleteAllTasks()
	_ = os.Remove(filepath.Join(commonPrograms(), LinkName))
	_ = os.Remove(filepath.Join(publicDesktop(), LinkName))
	if home, err := os.UserHomeDir(); err == nil {
		_ = os.Remove(filepath.Join(home, "Desktop", LinkName))
	}
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, uninstKey)
	unregisterProjects()
	shellChanged()

	removeData := false
	if !quiet {
		removeData = w32.MessageBox(0, i18n.T("تبي تحذف إعداداتك والسجل كمان؟"), title, w32.MB_YESNO|w32.MB_ICONQUESTION) == w32.IDYES
	}
	if !removeData {
		pctools.KeepForUninstall()
	}
	if removeData {
		_ = os.RemoveAll(config.Dir())
		_ = os.RemoveAll(filepath.Join(os.Getenv("LOCALAPPDATA"), config.AppName))
	}

	if !quiet {
		w32.MessageBox(0, i18n.T("تم حذف Smile Booster ✓\n\nتعريف PawnIO (إذا ثبّته) يبقى بالجهاز لأن برامج ثانية ممكن تستخدمه، وتقدر تحذفه من إعدادات التطبيقات."),
			title, w32.MB_OK|w32.MB_ICONINFORMATION)
	}
	// we are running from the folder we want to delete: cmd.exe removes it
	// a moment after this process exits
	if dir != "" && strings.Contains(strings.ToLower(dir), "smile booster") {
		script := fmt.Sprintf(`ping -n 4 127.0.0.1 >nul & rmdir /s /q "%s"`, dir)
		cmd := exec.Command("cmd.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000,
			CmdLine: `cmd.exe /c ` + script}
		cmd.Dir = os.TempDir()
		_ = cmd.Start()
	}
}

// removeLegacy deletes the old "Game Booster" install (same program, old name).
// Its settings were already copied by config.Dir(); frozen apps are resumed.
func removeLegacy() {
	booster.NewSuspender(filepath.Join(config.LegacyDir(), "suspended.json")).Recover()
	winsys.DeleteTaskFolder(legacyTasks)
	_ = os.Remove(filepath.Join(commonPrograms(), legacyLink))
	_ = os.Remove(filepath.Join(publicDesktop(), legacyLink))
	if home, err := os.UserHomeDir(); err == nil {
		_ = os.Remove(filepath.Join(home, "Desktop", legacyLink))
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, legacyKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return
	}
	dir, _, _ := k.GetStringValue("InstallLocation")
	k.Close()
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, legacyKey)
	if dir != "" && strings.Contains(strings.ToLower(dir), "game booster") {
		_ = os.RemoveAll(dir)
	}
	config.Logf("%s", i18n.T("تم حذف النسخة القديمة Game Booster"))
}

// restartRTSS closes RivaTuner and opens it again when it is running since
// before its "leave WebView2 alone" profile was written (it reads profiles
// when it starts). Nothing happens when RivaTuner isn't installed or running,
// or already started after the profile was there.
func restartRTSS() {
	dir := winsys.RTSSDir()
	if dir == "" {
		return
	}
	st, err := os.Stat(filepath.Join(dir, "Profiles", "msedgewebview2.exe.cfg"))
	if err != nil {
		return
	}
	written := st.ModTime().UnixNano()/100 + 116444736000000000 // as Windows counts time
	low := strings.ToLower(filepath.Clean(dir)) + `\`
	var pids []uint32
	stale := false
	for _, p := range proc.List() {
		if p.Name != "rtss.exe" && !strings.HasPrefix(p.Name, "rtsshooksloader") {
			continue
		}
		if p.Exe != "" && !strings.HasPrefix(strings.ToLower(p.Exe), low) {
			continue
		}
		pids = append(pids, p.PID)
		if p.Name == "rtss.exe" && p.CreateTime > 0 && p.CreateTime < written {
			stale = true
		}
	}
	if !stale {
		return
	}
	for _, pid := range pids {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid); err == nil {
			_ = windows.TerminateProcess(h, 0)
			_, _ = windows.WaitForSingleObject(h, 5000)
			windows.CloseHandle(h)
		}
	}
	cmd := exec.Command(filepath.Join(dir, "RTSS.exe"))
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		config.Logf("RivaTuner: %v", err)
		return
	}
	_ = cmd.Process.Release()
	config.Logf("%s", i18n.T("أعدنا تشغيل RivaTuner عشان الإعداد الجديد يشتغل على طول"))
}
