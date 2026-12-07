package recorder

import (
	"strings"
	"testing"
)

func basePlan() Plan {
	return Plan{T0: 1795800000.123456, LeadIn: 1.0, Output: 1, SrcW: 3840, SrcH: 2160, FPS: 60,
		Encoder: "hevc_nvenc", Quality: "balanced", Cursor: true, Mix: true, Out: `F:\Clips\a.recording.mkv`,
		Audio: []AudioIn{{`\\.\pipe\sb-1`, "Game"}, {`\\.\pipe\sb-2`, "Mic"}, {`\\.\pipe\sb-3`, "Discord"}}}
}

func argAfter(a []string, flag string) string {
	for i := 0; i+1 < len(a); i++ {
		if a[i] == flag {
			return a[i+1]
		}
	}
	return ""
}

func TestPlanArgsSyncAndTracks(t *testing.T) {
	p := basePlan()
	a := p.Args()
	j := strings.Join(a, " ")
	for _, want := range []string{"-copyts", "-use_wallclock_as_timestamps 1", "-itsoffset -1795800000.123456",
		"ddagrab=output_idx=1:framerate=60:draw_mouse=1:dup_frames=1",
		"-f wav -max_size 3840 -i \\\\.\\pipe\\sb-1", "-c:v hevc_nvenc", "-cq 24", "-bf 2",
		"-metadata:s:a:0 title=Mix", "-metadata:s:a:3 title=Discord", "-disposition:a:0 default", "-disposition:a:1 0",
		"-c:a aac", "-f matroska"} {
		if !strings.Contains(j, want) {
			t.Errorf("missing %q in\n%s", want, j)
		}
	}
	// the wallclock flag must apply to the video input only (it comes before -f lavfi)
	if strings.Count(j, "-use_wallclock_as_timestamps") != 1 || strings.Index(j, "-use_wallclock") > strings.Index(j, "-f lavfi") {
		t.Error("wallclock timestamps must be set once, on the screen input")
	}
	g := argAfter(a, "-filter_complex")
	for _, want := range []string{"[0:v]trim=start=1.000000,setpts=PTS-1.000000/TB,fps=60:start_time=0[v]",
		"[1:a]atrim=start=1.000000,asetpts=PTS-STARTPTS,asplit=2[a0][m0]", "[m0][m1][m2]amix=inputs=3:normalize=0"} {
		if !strings.Contains(g, want) {
			t.Errorf("graph missing %q in %s", want, g)
		}
	}
	if strings.Contains(g, "scale_d3d11") {
		t.Error("native size must not scale")
	}
	maps := 0
	for i, x := range a {
		if x == "-map" {
			maps++
			if maps == 2 && a[i+1] != "[mix]" {
				t.Errorf("first audio track must be the mix, got %s", a[i+1])
			}
		}
	}
	if maps != 5 { // video + mix + 3 sources
		t.Errorf("maps = %d, want 5", maps)
	}
	if got := p.TrackTitles(); strings.Join(got, ",") != "Mix,Game,Mic,Discord" {
		t.Errorf("titles = %v", got)
	}
}

func TestPlanScaledAndFallbacks(t *testing.T) {
	p := basePlan()
	p.Height = 1440
	g := argAfter(p.Args(), "-filter_complex")
	if !strings.Contains(g, "scale_d3d11=width=2560:height=1440:format=nv12,setparams=colorspace=bt470bg:range=tv") {
		t.Errorf("4K->1440p on NVENC should scale on the GPU with correct tags: %s", g)
	}
	p.Encoder = "h264_mf"
	g = argAfter(p.Args(), "-filter_complex")
	if !strings.Contains(g, "hwdownload,format=bgra,scale=2560:1440:flags=bicubic,format=nv12,setparams=colorspace=bt470bg:range=tv:color_primaries=bt709:color_trc=bt709[v]") {
		t.Errorf("software path: %s", g)
	}
	p.Encoder = "hevc_qsv"
	if g = argAfter(p.Args(), "-filter_complex"); !strings.Contains(g, "hwmap=derive_device=qsv,format=qsv[v]") {
		t.Errorf("qsv path: %s", g)
	}
	// one audio source: no mix track, no split
	p = basePlan()
	p.Audio = p.Audio[:1]
	g = argAfter(p.Args(), "-filter_complex")
	if strings.Contains(g, "amix") || strings.Contains(g, "asplit") {
		t.Errorf("single source should not mix: %s", g)
	}
	if got := p.TrackTitles(); len(got) != 1 || got[0] != "Game" {
		t.Errorf("titles = %v", got)
	}
	// no audio at all
	p.Audio = nil
	if j := strings.Join(p.Args(), " "); strings.Contains(j, "-c:a") {
		t.Error("no audio sources: no audio codec")
	}
}

func TestOutSizeOddScreens(t *testing.T) {
	p := Plan{SrcW: 3440, SrcH: 1440, Height: 1080}
	if w, h, s := p.outSize(); !s || w != 2580 || h != 1080 {
		t.Errorf("ultrawide to 1080: %dx%d %v", w, h, s)
	}
	p = Plan{SrcW: 1920, SrcH: 1080, Height: 1440}
	if _, _, s := p.outSize(); s {
		t.Error("never upscale")
	}
}

func TestFinishAndChapters(t *testing.T) {
	a := strings.Join(FinishArgs(`C:\x\a.mkv`, true, `C:\x\ch.txt`, `C:\x\a.mp4`, true, []string{"Mix", "Game"}), " ")
	for _, want := range []string{"-i C:\\x\\a.mkv", "-f ffmetadata -i C:\\x\\ch.txt -map_chapters 1", "-map 0 -c copy",
		"-tag:v hvc1", "-metadata:s:a:1 handler_name=Game", "-movflags +faststart"} {
		if !strings.Contains(a, want) {
			t.Errorf("missing %q in %s", want, a)
		}
	}
	if a := strings.Join(FinishArgs("list.txt", false, "", "o.mp4", false, nil), " "); !strings.Contains(a, "-f concat -safe 0 -i list.txt") || strings.Contains(a, "hvc1") {
		t.Errorf("concat: %s", a)
	}
	c := ChaptersFile([]float64{12.5, 70}, 100)
	if !strings.Contains(c, "START=0\nEND=12500\ntitle=Start") {
		t.Errorf("a Start chapter must come before the first marker:\n%s", c)
	}
	if !strings.HasPrefix(c, ";FFMETADATA1\n") || !strings.Contains(c, "START=12500\nEND=70000\ntitle=Marker 1") || !strings.Contains(c, "START=70000\nEND=100000\ntitle=Marker 2") {
		t.Errorf("chapters:\n%s", c)
	}
	if ChaptersFile(nil, 10) != "" {
		t.Error("no markers, no chapters file")
	}
	if l := ConcatList([]string{`C:\it's\a.mkv`}); l != "file 'C:\\it'\\''s\\a.mkv'\n" {
		t.Errorf("concat escaping: %q", l)
	}
}

func TestSoftScale(t *testing.T) {
	p := Plan{SrcW: 2560, SrcH: 1440, Height: 1080, FPS: 60, Encoder: "hevc_nvenc", Quality: "balanced"}
	if !p.NeedsSoftScale() {
		t.Fatal("NVENC + scaling should scale on the CPU")
	}
	p.SoftScale = true
	g, _, _ := p.filterGraph()
	if strings.Contains(g, "scale_d3d11") || !strings.Contains(g, "hwdownload,format=bgra,scale=1920:1080") || !strings.Contains(g, "format=nv12,setparams=") {
		t.Errorf("soft graph: %s", g)
	}
	q := Plan{SrcW: 2560, SrcH: 1440, Height: 0, FPS: 60, Encoder: "hevc_nvenc"}
	if q.NeedsSoftScale() {
		t.Error("no scaling: NVENC takes the GPU frames directly")
	}
	if g, _, _ := q.filterGraph(); strings.Contains(g, "hwdownload") || strings.Contains(g, "scale") {
		t.Errorf("native graph: %s", g)
	}
	a := Plan{SrcW: 2560, SrcH: 1440, Height: 1080, FPS: 60, Encoder: "hevc_amf"}
	if a.NeedsSoftScale() {
		t.Error("AMD keeps the GPU scaler")
	}
}

func TestErrorSummary(t *testing.T) {
	log := "[hwcontext] Could not create the texture (80070057)\nsome info\n[fc#0] Terminating thread with return code -1313558101 (Unknown error occurred)\n[aac] Could not open encoder before EOF\nfine line\n[out#0] Nothing was written into output file"
	s := ErrorSummary(log)
	if !strings.HasPrefix(s, "[hwcontext] Could not create the texture") || strings.Contains(s, "fine line") {
		t.Errorf("summary: %s", s)
	}
}

func TestAV1(t *testing.T) {
	a := strings.Join(VideoArgs("libsvtav1", "balanced", 60, 1080, false), " ")
	if !strings.Contains(a, "-c:v libsvtav1") || !strings.Contains(a, "-crf 32") || !strings.Contains(a, "-preset 10") {
		t.Errorf("svt-av1: %s", a)
	}
	if a := strings.Join(VideoArgs("libsvtav1", "high", 60, 1440, false), " "); !strings.Contains(a, "-preset 12") {
		t.Errorf("svt-av1 1440p uses the fastest preset: %s", a)
	}
	n := strings.Join(VideoArgs("av1_nvenc", "balanced", 60, 1440, false), " ")
	if !strings.Contains(n, "-c:v av1_nvenc") || !strings.Contains(n, "-cq 32") || !strings.Contains(n, "-profile:v main") {
		t.Errorf("av1_nvenc: %s", n)
	}
	p := Plan{SrcW: 2560, SrcH: 1440, Height: 1080, FPS: 60, Encoder: "libsvtav1", Quality: "balanced"}
	if g, _, _ := p.filterGraph(); !strings.Contains(g, "format=yuv420p") || strings.Contains(g, "format=nv12") {
		t.Errorf("svt-av1 needs yuv420p: %s", g)
	}
	if encoderOrder["av1"][len(encoderOrder["av1"])-1] != "libsvtav1" {
		t.Error("the processor is the last resort for AV1")
	}
}

func TestReplayArgs(t *testing.T) {
	p := basePlan()
	p.Segment, p.Wrap, p.Out = ReplaySegment, ReplayWrap(60), `C:\t\rp1_%03d.mkv`
	j := strings.Join(p.Args(), " ")
	if !strings.Contains(j, "-f segment -segment_time 4 -segment_format matroska -reset_timestamps 1 -segment_wrap 18 C:\\t\\rp1_%03d.mkv") || strings.Contains(j, "-f matroska") {
		t.Errorf("replay output: %s", j)
	}
	c := strings.Join(ReplayCutArgs("j.mkv", 60, "o.mp4", true, []string{"Mix", "Game"}), " ")
	if !strings.Contains(c, "-sseof -60 -i j.mkv -map 0 -c copy -tag:v hvc1") || !strings.HasSuffix(c, "-movflags +faststart o.mp4") {
		t.Errorf("replay cut: %s", c)
	}
}

func TestCamPlan(t *testing.T) {
	x, y, w, h := CamRect("br", 20, 1920, 1080)
	if w != 384 || h != 216 || x != 1920-384-38 || y != 1080-216-38 {
		t.Fatalf("br: %d %d %d %d", x, y, w, h)
	}
	if x, y, _, _ := CamRect("ml", 20, 1920, 1080); x != 38 || y != (1080-216)/2 {
		t.Fatalf("ml: %d %d", x, y)
	}
	p := Plan{T0: 100, LeadIn: 1, Output: 0, SrcW: 1920, SrcH: 1080, FPS: 60, Encoder: "hevc_nvenc", Quality: "balanced",
		Audio: []AudioIn{{Pipe: `\\.\pipe\a`, Title: "Game"}}, Cam: &CamIn{Device: "OBS Virtual Camera", X: 10, Y: 20, W: 384, H: 216}, Out: "x.mkv"}
	a := strings.Join(p.Args(), " ")
	for _, want := range []string{"-f dshow -rtbufsize 256M -i video=OBS Virtual Camera", "[2:v]trim=start=1.000000", "hwdownload,format=bgra[vs]",
		"[vs][cam]overlay=10:20", "format=nv12"} {
		if !strings.Contains(a, want) {
			t.Errorf("missing %q in\n%s", want, a)
		}
	}
}
