//go:build windows

package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gamebooster/internal/config"
	"gamebooster/internal/i18n"
	"gamebooster/internal/pctools"
	"gamebooster/internal/twitchtest"
	"gamebooster/internal/w32"
	"gamebooster/internal/winsys"
)

// ttState is where getting and starting TwitchTest stands.
var ttState struct {
	mu        sync.Mutex
	busy      bool
	phase     string // checking | downloading | scanning | starting | done | error
	installed string
	latest    string
	err       string
}

// ttRoot is where TwitchTest is kept. It runs as administrator, so when this
// program does too it is kept where only administrators can change it.
var ttRoot = sync.OnceValue(func() string {
	old := filepath.Join(localAppData(), config.AppName, "Tools", "TwitchTest")
	if dir, ok := winsys.SafeDir("TwitchTest"); ok {
		_ = os.RemoveAll(old) // up to 3.0.0; it is downloaded again
		return dir
	}
	return old
})

func ttInfo() map[string]any {
	ttState.mu.Lock()
	defer ttState.mu.Unlock()
	if ttState.installed == "" {
		ttState.installed, _ = twitchtest.Installed(ttRoot())
	}
	return map[string]any{"busy": ttState.busy, "phase": ttState.phase, "installed": ttState.installed, "latest": ttState.latest, "err": ttState.err}
}

func ttGet(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) SmileBooster")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// ttOpen makes sure the newest TwitchTest is here (from its official page,
// checked by Windows Defender first), then starts it. Without the internet,
// the copy already here is started.
func (a *App) ttOpen() {
	ttState.mu.Lock()
	if ttState.busy {
		ttState.mu.Unlock()
		return
	}
	ttState.busy, ttState.err = true, ""
	ttState.mu.Unlock()
	phase := func(p string) {
		ttState.mu.Lock()
		ttState.phase = p
		ttState.mu.Unlock()
		a.emit("tt_state", ttInfo())
	}
	fail := func(msg string) {
		ttState.mu.Lock()
		ttState.busy, ttState.phase, ttState.err = false, "error", msg
		ttState.mu.Unlock()
		a.emit("tt_state", ttInfo())
	}
	root := ttRoot()
	have, exe := twitchtest.Installed(root)
	phase("checking")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if page, err := ttGet(ctx, twitchtest.Page, 2<<20); err == nil {
		if ver, url, ok := twitchtest.ParseLatest(string(page)); ok {
			ttState.mu.Lock()
			ttState.latest = ver
			ttState.mu.Unlock()
			if have == "" || twitchtest.Newer(ver, have) {
				phase("downloading")
				data, err := ttGet(ctx, url, 16<<20)
				if err != nil {
					if exe == "" {
						fail(i18n.T("ما قدرنا نحمّل TwitchTest من موقعه. تأكد من الإنترنت وجرّب مرة ثانية."))
						return
					}
				} else {
					tmp := filepath.Join(root, ver+".new")
					_ = os.RemoveAll(tmp)
					newExe, err := twitchtest.Unpack(data, tmp)
					if err != nil {
						_ = os.RemoveAll(tmp)
						fail(i18n.T("الملف اللي نزل من موقع TwitchTest مو مثل ما نتوقع، فما شغّلناه."))
						return
					}
					phase("scanning")
					if r, err := pctools.CheckFile(newExe); err != nil || r.Defender == "threat" {
						_ = os.RemoveAll(tmp)
						fail(i18n.T("Windows Defender ما رضى على ملف TwitchTest، فحذفناه وما شغّلناه."))
						return
					}
					// it must be the exact file known for this version; a version
					// newer than this program knows is the user's choice
					body, err := os.ReadFile(newExe)
					match, sure := twitchtest.Check(ver, body)
					if err != nil || (sure && !match) {
						_ = os.RemoveAll(tmp)
						fail(i18n.T("ملف TwitchTest اللي نزل مو نفس الملف الأصلي (بصمته مختلفة)، فحذفناه وما شغّلناه."))
						return
					}
					if !sure && w32.MessageBox(0, fmt.Sprintf(i18n.T("نزلت نسخة جديدة من TwitchTest (%s) من موقعه الرسمي، وما نعرف بصمتها للحين. تبي تستخدمها؟"), ver),
						config.AppTitle, w32.MB_YESNO|w32.MB_ICONQUESTION) != w32.IDYES {
						_ = os.RemoveAll(tmp)
						if exe == "" {
							fail(i18n.T("ما نزّلنا النسخة الجديدة لأنك ما وافقت عليها."))
							return
						}
						goto start
					}
					final := filepath.Join(root, ver)
					_ = os.RemoveAll(final)
					if err := os.Rename(tmp, final); err != nil {
						_ = os.RemoveAll(tmp)
						fail(err.Error())
						return
					}
					// only the newest copy stays
					if entries, err := os.ReadDir(root); err == nil {
						for _, e := range entries {
							if e.IsDir() && e.Name() != ver {
								_ = os.RemoveAll(filepath.Join(root, e.Name()))
							}
						}
					}
					have, exe = ver, filepath.Join(final, filepath.Base(newExe))
					config.Logf(i18n.T("نزّلنا TwitchTest %s من موقعه الرسمي"), ver)
				}
			}
		}
	}
start:
	if exe == "" {
		fail(i18n.T("ما قدرنا نوصل لموقع TwitchTest. تأكد من الإنترنت وجرّب مرة ثانية."))
		return
	}
	ttState.mu.Lock()
	ttState.installed = have
	ttState.mu.Unlock()
	phase("starting")
	// TwitchTest reads the connection's details, which Windows gives only to
	// programs running as administrator: Windows asks first if needed.
	// It is told not to send the results anywhere.
	// Its file is checked once more and held so nothing can swap it meanwhile.
	unlock, err := winsys.LockFile(exe, func(b []byte) bool { match, sure := twitchtest.Check(have, b); return match || !sure })
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(exe))
		fail(i18n.T("ملف TwitchTest اللي عندك تغيّر عن الأصلي، فحذفناه وما شغّلناه. جرّب مرة ثانية وبيتحمّل من جديد."))
		return
	}
	defer unlock()
	r, _, _ := w32.ShellExecuteW.Call(0, w32.StrPtr("runas"), w32.StrPtr(exe), w32.StrPtr("--disable-data-upload"),
		w32.StrPtr(filepath.Dir(exe)), w32.SW_SHOWNORMAL)
	if r <= 32 {
		fail(i18n.T("TwitchTest ما اشتغل. لو طلع لك سؤال ويندوز، لازم توافق عليه عشان يشتغل."))
		return
	}
	ttState.mu.Lock()
	ttState.busy, ttState.phase = false, "done"
	ttState.mu.Unlock()
	a.emit("tt_state", ttInfo())
}

func (a *App) bindTwitchTest(b func(string, any)) {
	b("gbTTState", func() map[string]any { return ttInfo() })
	b("gbTTOpen", func() { go a.ttOpen() })
}
