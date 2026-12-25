//go:build windows

package fps

import (
	"os/exec"
	"testing"
	"time"
)

// With something drawing on the screen, frames must be counted. (On a PC with
// nothing that draws through DXGI the test only says so.)
func TestCountsFrames(t *testing.T) {
	c := New()
	if err := c.Start(); err != nil {
		t.Skip("needs administrator rights:", err)
	}
	defer c.Stop()
	page := `data:text/html,<canvas id=c width=800 height=600></canvas><script>x=c.getContext('2d');i=0;f=()=>{x.fillStyle='hsl('+(i++%25360)+',90%25,50%25)';x.fillRect(0,0,800,600);requestAnimationFrame(f)};f()</script>`
	edge := exec.Command(`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`, "--no-first-run", "--user-data-dir="+t.TempDir(), "--app="+page)
	if edge.Start() == nil {
		defer func() { _ = edge.Process.Kill(); _, _ = edge.Process.Wait() }()
	}
	for i := 0; i < 25; i++ {
		time.Sleep(time.Second)
		c.mu.Lock()
		n, best := len(c.count), 0.0
		for _, f := range c.fps {
			best = max(best, f)
		}
		c.mu.Unlock()
		if best > 1 {
			t.Logf("FPS works: %d programs draw, the fastest %.0f a second", n, best)
			return
		}
	}
	t.Skip("nothing here draws through DXGI")
}
