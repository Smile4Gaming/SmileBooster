package studio

import "strings"

// The preview of a heavy clip plays a light copy of it: small, and with a full
// picture every few frames, so moving the playhead lands at once. Saving always
// uses the original file.

// LightArgs are the engine's arguments for a light copy. With gpu the picture
// stays on an NVIDIA card from start to end, which is several times faster;
// the caller tries again without it when the card refuses the file.
func LightArgs(in, out, enc string, sound, gpu bool) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y"}
	scale := "scale=-2:'min(720,ih)',format=yuv420p"
	if gpu {
		a = append(a, "-hwaccel", "cuda", "-hwaccel_output_format", "cuda")
		scale = "scale_cuda=-2:'min(720,ih)':format=yuv420p"
	} else {
		a = append(a, "-hwaccel", "auto")
	}
	a = append(a, "-i", in, "-map", "0:v:0")
	if sound {
		a = append(a, "-map", "0:a:0?", "-c:a", "aac", "-b:a", "128k")
	} else {
		a = append(a, "-an")
	}
	a = append(a, "-vf", scale, "-c:v", enc)
	if strings.HasSuffix(enc, "_nvenc") {
		a = append(a, "-preset", "p1", "-rc", "vbr", "-cq", "28", "-b:v", "0", "-maxrate", "16M", "-bufsize", "16M")
	} else {
		a = append(a, "-b:v", "8M")
	}
	return append(a, "-g", "10", "-bf", "0", "-movflags", "+faststart", out)
}

// LightRoom says whether the disk has room for a light copy of a video this
// long (at the most it can take), with 5 GB left over.
func LightRoom(free uint64, seconds float64) bool {
	return float64(free) > seconds*2.2e6+5e9
}
