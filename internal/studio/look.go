package studio

import (
	"fmt"
	"math"
	"strings"
)

// The pictures on the timeline are one sheet: small frames in rows, evenly
// spread over the video. Only full pictures are decoded for it (every video
// has one every few seconds), so an hour takes seconds, not minutes.

// sheetCols is how many frames a row holds (6400 pixels: any graphics card
// can draw it; one long row of a long video was too wide to show).
const sheetCols = 40

// sheetCount is how many frames a video of this length gets.
func sheetCount(seconds float64) int {
	return int(math.Min(600, math.Max(12, math.Round(seconds/2))))
}

// sheetArgs make the sheet. With all set every picture is decoded, for the
// rare file that can't be read the quick way.
func sheetArgs(in, out string, seconds float64, count, cols int, all bool) []string {
	a := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if !all {
		a = append(a, "-skip_frame", "nokey")
	}
	rows := (count + cols - 1) / cols
	return append(a, "-i", in, "-map", "0:v:0", "-an", "-sn",
		"-vf", fmt.Sprintf("setpts=PTS-STARTPTS,fps=%.6f,scale=160:90:force_original_aspect_ratio=increase,crop=160:90,setsar=1,tpad=stop=-1:stop_mode=clone,trim=end_frame=%d,tile=%dx%d",
			float64(count)/math.Max(seconds, 0.1), count, min(cols, count), rows),
		"-frames:v", "1", "-q:v", "5", out)
}

// loudness turns decoded sound (16-bit, 2000 a second) into its height 50
// times a second (0..255).
func loudness(raw []byte) []byte {
	const step = 40 * 2
	out := make([]byte, 0, len(raw)/step)
	for i := 0; i+step <= len(raw); i += step {
		peak := 0
		for j := i; j < i+step; j += 2 {
			v := int(int16(uint16(raw[j]) | uint16(raw[j+1])<<8))
			peak = max(peak, v, -v)
		}
		out = append(out, byte(math.Min(255, math.Sqrt(float64(peak)/32768)*255)))
	}
	return out
}

// plainTitle drops the names programs give a sound track by themselves
// ("Mainconcept MP4 Sound Media Handler").
func plainTitle(t string) string {
	if strings.Contains(strings.ToLower(t), "handler") {
		return ""
	}
	return t
}
