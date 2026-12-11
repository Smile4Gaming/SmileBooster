//go:build windows

package recorder

import (
	"os/exec"
	"strings"
	"time"
)

const belowNormalPrio = 0x00004000

// BeforeCamera, when set, runs before a recording (or the instant replay)
// opens the webcam: the live preview lets go of it there, because many
// cameras can be used by one program at a time.
var BeforeCamera func()

func beforeCamera() {
	if f := BeforeCamera; f != nil {
		f()
	}
}

// Preview is a running live preview (one FFmpeg).
type Preview struct {
	cmd    *exec.Cmd
	stderr *tail
	done   chan struct{}
}

// StartPreview starts the live preview of a screen; onFrame gets each JPEG
// picture (from another goroutine). The camera, if any, is in preview
// coordinates.
func StartPreview(output, srcW, srcH, fps int, cursor bool, cam *CamIn, onFrame func([]byte)) (*Preview, error) {
	if !EngineReady() {
		return nil, ErrNoEngine
	}
	cmd := hiddenCmd(FFmpegPath(), PreviewArgs(output, srcW, srcH, fps, cursor, cam)...)
	cmd.SysProcAttr.CreationFlags |= belowNormalPrio // the game and the recording come first
	p := &Preview{cmd: cmd, stderr: &tail{}, done: make(chan struct{})}
	cmd.Stdout = &jpegSplitter{onFrame: onFrame}
	cmd.Stderr = p.stderr
	if err := startTied(cmd); err != nil {
		return nil, err
	}
	go func() {
		_ = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

// Done is closed when the preview's FFmpeg has ended.
func (p *Preview) Done() <-chan struct{} { return p.done }

// Err is what FFmpeg said before it ended.
func (p *Preview) Err() string { return strings.TrimSpace(p.stderr.String()) }

// Stop ends the preview and waits (a little) until the camera and the screen
// are let go.
func (p *Preview) Stop() {
	if p == nil {
		return
	}
	_ = p.cmd.Process.Kill()
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
	}
}
