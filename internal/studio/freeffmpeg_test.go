package studio

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The FFmpeg that comes with the program is the free (LGPL) build. These
// filters and encoders are only in the GPL one, which is what test machines
// usually have: using one works here and fails on every user's PC.
func TestOnlyFreeFFmpeg(t *testing.T) {
	missing := strings.Fields(`blackframe boxblur boxblur_opencl colormatrix cover_rect cropdetect delogo eq find_rect frei0r
		fspp histeq hqdn3d interlace kerndeint mcdeint mpdecimate nnedi owdenoise perspective phase pp7 pullup repeatfields
		rubberband sab signature smartblur spp stereo3d super2xsai tinterlace uspp vaguedenoiser vidstabdetect vidstabtransform`)
	use := regexp.MustCompile(`["\],; ](` + strings.Join(missing, "|") + `)=`)
	enc := regexp.MustCompile(`"(libx264|libx265|libxvid|libfdk_aac)"`)
	for _, dir := range []string{".", "../recorder", "../ui"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range strings.Split(string(b), "\n") {
				if c := strings.TrimSpace(line); strings.HasPrefix(c, "//") {
					continue
				}
				if m := use.FindString(line) + enc.FindString(line); m != "" {
					t.Errorf("%s:%d uses %s, which the program's FFmpeg does not have", f, i+1, m)
				}
			}
		}
	}
}
