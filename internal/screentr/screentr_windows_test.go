//go:build windows

package screentr

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"gamebooster/internal/config"
)

const drawScript = `Add-Type -AssemblyName System.Drawing
$b=New-Object Drawing.Bitmap 1280,720; $g=[Drawing.Graphics]::FromImage($b); $g.Clear([Drawing.Color]::FromArgb(30,34,44)); $g.TextRenderingHint='AntiAlias'
$f=New-Object Drawing.Font 'Arial',26; $w=[Drawing.Brushes]::White
$g.DrawString('SETTINGS',$f,$w,60,40); $g.DrawString('You feel cold. Find shelter or light a fire.',$f,$w,60,200); $g.DrawString('Press F to open the door',$f,$w,400,600)
$b.Save($env:SB_PIC); $g.Dispose(); $b.Dispose()`

func drawn(t *testing.T) string {
	pic := filepath.Join(t.TempDir(), "screen.png")
	c := exec.Command("powershell.exe", "-NoProfile", "-Command", drawScript)
	c.Env = append(os.Environ(), "SB_PIC="+pic)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return pic
}

func TestReadScreen(t *testing.T) {
	l, err := Read(drawn(t))
	if err == ErrNoEnglish {
		t.Skip("no English reader here")
	}
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, x := range l {
		t.Logf("%+v", x)
		all += x.Text + "\n"
		if strings.Contains(x.Text, "SETTINGS") && (x.X < 40 || x.X > 90 || x.Y < 30 || x.Y > 70 || x.H < 12 || x.H > 50) {
			t.Fatalf("not in its place: %+v", x)
		}
	}
	if !strings.Contains(all, "SETTINGS") || !strings.Contains(all, "Find shelter") {
		t.Fatalf("read %q", all)
	}
}

// the whole way: the model comes from the internet, the window opens and shows Arabic
func TestTranslateScreen(t *testing.T) {
	if os.Getenv("SB_TR_ALL") == "" {
		t.Skip("needs the internet and WebView2")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) // the program's own main thread has it
	pic := drawn(t)
	dir := Dir(config.Dir())
	if !Ready(dir) {
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
		defer stop()
		if err := Download(ctx, ModelURL, dir, "SmileBooster/test", func(int64, int64) {}); err != nil {
			t.Fatal(err)
		}
	}
	said := ""
	onShow = func(s string, quit func()) {
		said = s
		time.Sleep(time.Second)
		quit()
	}
	defer func() { onShow = nil }()
	start := time.Now()
	Run(pic, "0,0,1280,720")
	t.Logf("%v\n%s", time.Since(start), said)
	if !strings.Contains(said, "الإعدادات") || !strings.Contains(said, "بالبرد") {
		t.Fatalf("shown %q\n%s", said, config.Log.Path())
	}
}
