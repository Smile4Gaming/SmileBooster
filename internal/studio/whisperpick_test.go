package studio

import (
	"encoding/json"
	"testing"
)

func asset(tag, name string) ghAsset {
	return ghAsset{Name: name, Size: 100, URL: whisperDownloads + tag + "/" + name}
}

// The layout whisper.cpp uses since late 2026: the vX.Y.Z release is empty
// and the programs sit in a "bNNNN" pre-release, under new names.
func TestPickWhisperNewLayout(t *testing.T) {
	rels := []ghRelease{
		{Tag: "v1.9.6"},
		{Tag: "b5907", Assets: []ghAsset{
			asset("b5907", "whisper-bin-ubuntu-x64.tar.gz"),
			asset("b5907", "whisper-bin-win-cuda-11.8.0-x64.zip"),
			asset("b5907", "whisper-bin-win-cuda-12.4.0-x64.zip"),
			asset("b5907", "whisper-bin-win-cuda-13.5-arm64.zip"),
			asset("b5907", "whisper-bin-Win32.zip"),
			asset("b5907", "whisper-bin-x64.zip"),
			asset("b5907", "whisper-blas-bin-x64.zip"),
		}},
		{Tag: "b5454", Assets: []ghAsset{asset("b5454", "whisper-bin-x64.zip")}},
	}
	a, gpu := pickWhisper(rels, true)
	if a == nil || !gpu || a.Name != "whisper-bin-win-cuda-12.4.0-x64.zip" {
		t.Fatalf("gpu: got %+v %v", a, gpu)
	}
	a, gpu = pickWhisper(rels, false)
	if a == nil || gpu || a.Name != "whisper-bin-x64.zip" || a.URL != whisperDownloads+"b5907/whisper-bin-x64.zip" {
		t.Fatalf("cpu: got %+v %v", a, gpu)
	}
}

func TestPickWhisperOldNames(t *testing.T) {
	rels := []ghRelease{{Tag: "b5130", Assets: []ghAsset{
		asset("b5130", "whisper-cublas-11.8.0-bin-x64.zip"),
		asset("b5130", "whisper-cublas-12.4.0-bin-x64.zip"),
		asset("b5130", "whisper-bin-x64.zip"),
	}}}
	if a, gpu := pickWhisper(rels, true); a == nil || !gpu || a.Name != "whisper-cublas-12.4.0-bin-x64.zip" {
		t.Fatalf("got %+v %v", a, gpu)
	}
}

func TestPickWhisperFallsBackToProcessor(t *testing.T) {
	rels := []ghRelease{{Tag: "b1", Assets: []ghAsset{asset("b1", "whisper-bin-x64.zip")}}}
	if a, gpu := pickWhisper(rels, true); a == nil || gpu {
		t.Fatalf("got %+v %v", a, gpu)
	}
	// Nothing usable: drafts, other hosts, empty files.
	bad := []ghRelease{
		{Tag: "b2", Draft: true, Assets: []ghAsset{asset("b2", "whisper-bin-x64.zip")}},
		{Tag: "b3", Assets: []ghAsset{{Name: "whisper-bin-x64.zip", Size: 1, URL: "https://example.com/whisper-bin-x64.zip"}}},
		{Tag: "b4", Assets: []ghAsset{{Name: "whisper-bin-x64.zip", URL: whisperDownloads + "b4/whisper-bin-x64.zip"}}},
	}
	if a, _ := pickWhisper(bad, true); a != nil {
		t.Fatalf("got %+v", a)
	}
}

func TestPickWhisperParsesGitHub(t *testing.T) {
	const js = `[{"tag_name":"v1.9.6","draft":false,"assets":[]},
	{"tag_name":"b5907","draft":false,"prerelease":true,"assets":[{"name":"whisper-bin-x64.zip","size":9168428,
	"browser_download_url":"https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-x64.zip",
	"digest":"sha256:ecca07b277d94"}]}]`
	var rels []ghRelease
	if err := json.Unmarshal([]byte(js), &rels); err != nil {
		t.Fatal(err)
	}
	a, _ := pickWhisper(rels, true)
	if a == nil || a.Size != 9168428 || a.Digest != "sha256:ecca07b277d94" {
		t.Fatalf("got %+v", a)
	}
}
