package studio

import (
	"regexp"
	"strings"
)

// whisper.cpp keeps its Windows programs in its "bNNNN" pre-releases (the
// vX.Y.Z releases carry none), and has renamed them before, so the program
// looks through the recent releases and knows the old and new names.
const whisperReleases = "https://api.github.com/repos/ggml-org/whisper.cpp/releases?per_page=20"

const whisperDownloads = "https://github.com/ggml-org/whisper.cpp/releases/download/"

var (
	// NVIDIA build (CUDA 12): "whisper-bin-win-cuda-12.4.0-x64.zip", formerly
	// "whisper-cublas-12.4.0-bin-x64.zip".
	reWhisperGPU = regexp.MustCompile(`(?i)^whisper-(?:bin-win-cuda-12[\d.]*-x64|cublas-12[\d.]*-bin-x64)\.zip$`)
	// Processor build.
	reWhisperCPU = regexp.MustCompile(`(?i)^whisper-bin-x64\.zip$`)
)

type ghAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"` // "sha256:..." on newer releases
}

type ghRelease struct {
	Tag    string    `json:"tag_name"`
	Draft  bool      `json:"draft"`
	Assets []ghAsset `json:"assets"`
}

// pickWhisper finds the Windows program in the newest release that has one
// (GitHub lists the newest first). When the graphics-card build is wanted but
// missing, it settles for the processor build; gpu says which one it found.
func pickWhisper(rels []ghRelease, wantGPU bool) (asset *ghAsset, gpu bool) {
	find := func(rx *regexp.Regexp) *ghAsset {
		for _, r := range rels {
			if r.Draft {
				continue
			}
			for i := range r.Assets {
				a := &r.Assets[i]
				if rx.MatchString(a.Name) && a.Size > 0 && strings.HasPrefix(a.URL, whisperDownloads) {
					return a
				}
			}
		}
		return nil
	}
	if wantGPU {
		if a := find(reWhisperGPU); a != nil {
			return a, true
		}
	}
	return find(reWhisperCPU), false
}
