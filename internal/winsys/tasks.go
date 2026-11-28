//go:build windows

package winsys

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

// Two scheduled tasks give admin rights without a UAC prompt every time:
//   - LaunchTask runs on demand (the shortcuts start the program through it)
//   - StartupTask runs at logon when "start with Windows" is on
const StartupTaskBase = `SmileBooster\Startup`

// StartupTask / LaunchTask are per user, so each account starts its own copy.
var (
	StartupTask = StartupTaskBase + "-" + taskUser()
	LaunchTask  = `SmileBooster\Launch-` + taskUser()
)

// Arguments the tasks pass to the program. --from-task stops a relaunch loop for
// accounts where "highest privileges" is not admin; --no-elevate keeps logon quiet.
const (
	LaunchArgs  = "--from-task"
	StartupArgs = "--minimized --no-elevate"
)

func taskUser() string {
	name := os.Getenv("USERNAME")
	if name == "" {
		name = "user"
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}

func currentUserID() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
}

func taskXML(exe, args string, atLogon bool, userID string) string {
	trigger := ""
	if atLogon {
		trigger = `<Triggers><LogonTrigger><Enabled>true</Enabled><UserId>` + xmlEscape(userID) +
			`</UserId><Delay>PT10S</Delay></LogonTrigger></Triggers>`
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Smile Booster</Description></RegistrationInfo>
  ` + trigger + `
  <Principals>
    <Principal id="Author">
      <UserId>` + xmlEscape(userID) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>Parallel</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings><StopOnIdleEnd>false</StopOnIdleEnd><RestartOnIdle>false</RestartOnIdle></IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>4</Priority>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + xmlEscape(exe) + `</Command>
      <Arguments>` + xmlEscape(args) + `</Arguments>
      <WorkingDirectory>` + xmlEscape(filepath.Dir(exe)) + `</WorkingDirectory>
    </Exec>
  </Actions>
</Task>`
}

func writeUTF16(path, text string) error {
	u := utf16.Encode([]rune(text))
	buf := make([]byte, 2+len(u)*2)
	buf[0], buf[1] = 0xFF, 0xFE // BOM
	for i, c := range u {
		buf[2+i*2] = byte(c)
		buf[3+i*2] = byte(c >> 8)
	}
	return os.WriteFile(path, buf, 0o644)
}

// CreateTask registers a task for exe. userID "" means the current user.
func CreateTask(name, exe, args string, atLogon bool, userID string) bool {
	if userID == "" {
		userID = currentUserID()
	}
	tmp := filepath.Join(os.TempDir(), "smilebooster-task.xml")
	if writeUTF16(tmp, taskXML(exe, args, atLogon, userID)) != nil {
		return false
	}
	defer os.Remove(tmp)
	_, err := RunHidden(20*time.Second, "schtasks", "/create", "/tn", name, "/xml", tmp, "/f")
	return err == nil
}

// DeleteTask removes a task (ignores "not found").
func DeleteTask(name string) {
	_, _ = RunHidden(20*time.Second, "schtasks", "/delete", "/tn", name, "/f")
}

// TaskExists reports whether a task is registered.
func TaskExists(name string) bool {
	_, err := RunHidden(10*time.Second, "schtasks", "/query", "/tn", name)
	return err == nil
}

// RunTask starts a task now.
func RunTask(name string) bool {
	_, err := RunHidden(10*time.Second, "schtasks", "/run", "/tn", name)
	return err == nil
}

// SetStartup turns "start with Windows" on or off for the current user.
func SetStartup(on bool) bool {
	if !on {
		DeleteTask(StartupTask)
		return !TaskExists(StartupTask)
	}
	return CreateTask(StartupTask, ExePath(), StartupArgs, true, "")
}

// DeleteAllTasks removes every Smile Booster task of every user (uninstall).
func DeleteAllTasks() { DeleteTaskFolder(`\SmileBooster\`) }

// DeleteTaskFolder removes every task whose name starts with prefix (e.g. `\GameBooster\`).
func DeleteTaskFolder(prefix string) {
	out, err := RunHidden(20*time.Second, "schtasks", "/query", "/fo", "csv", "/nh")
	if err != nil {
		return
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `"`+prefix) {
			continue
		}
		end := strings.Index(line[1:], `"`)
		if end < 0 {
			continue
		}
		name := line[1 : end+1]
		if !seen[name] {
			seen[name] = true
			DeleteTask(name)
		}
	}
}

// InProtectedFolder is true when the exe lives under Program Files, where only
// admins can write. Tasks that run with admin rights are only created then.
func InProtectedFolder(exe string) bool {
	for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		root := os.Getenv(env)
		if root != "" && strings.HasPrefix(strings.ToLower(filepath.Clean(exe)), strings.ToLower(filepath.Clean(root))+`\`) {
			return true
		}
	}
	return false
}

// EnsureLaunchTask creates the "start without UAC prompt" task for this user.
func EnsureLaunchTask() {
	exe := ExePath()
	if !InProtectedFolder(exe) || TaskExists(LaunchTask) {
		return
	}
	CreateTask(LaunchTask, exe, LaunchArgs, false, "")
}
