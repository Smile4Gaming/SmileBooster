package booster

import (
	"fmt"
	"gamebooster/internal/i18n"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CleanTarget is one group of temp folders.
type CleanTarget struct {
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Note       string   `json:"note"`
	DefaultOn  bool     `json:"default_on"`
	NeedsAdmin bool     `json:"needs_admin"`
	Special    string   `json:"special"` // "recycle"
	Paths      []string `json:"-"`
	Size       int64    `json:"size"`
	Files      int      `json:"files"`
	Scanned    bool     `json:"scanned"`
}

// CleanResult sums what was removed.
type CleanResult struct {
	Deleted int   `json:"deleted"`
	Freed   int64 `json:"freed"`
	Skipped int   `json:"skipped"`
}

// RecycleBin functions are provided by the Windows layer.
var (
	RecycleBinSize  = func() (int64, int) { return 0, 0 }
	EmptyRecycleBin = func() bool { return false }
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// BuildTargets returns every cleanable location. Prefetch is not included on
// purpose: Windows uses it to start programs faster.
func BuildTargets() []*CleanTarget {
	home, _ := os.UserHomeDir()
	local := env("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	localLow := filepath.Join(filepath.Dir(local), "LocalLow")
	windir := env("SystemRoot", `C:\Windows`)
	programData := env("ProgramData", `C:\ProgramData`)
	systemDrive := env("SystemDrive", "C:")
	userTemp := env("TEMP", filepath.Join(local, "Temp"))

	var otherTemps []string
	matches, _ := filepath.Glob(filepath.Join(systemDrive+`\`, "Users", "*", "AppData", "Local", "Temp"))
	for _, m := range matches {
		if !strings.EqualFold(filepath.Clean(m), filepath.Clean(userTemp)) {
			otherTemps = append(otherTemps, m)
		}
	}
	wer := filepath.Join(programData, "Microsoft", "Windows", "WER")

	// browser caches: the Cache / Code Cache / GPUCache folders only — never
	// cookies, history or passwords. Chromium-family browsers share the
	// "User Data\<profile>" layout; Firefox keeps cache2 per profile.
	var browserCache []string
	chromium := []string{
		filepath.Join(local, "Google", "Chrome", "User Data"),
		filepath.Join(local, "Microsoft", "Edge", "User Data"),
		filepath.Join(local, "BraveSoftware", "Brave-Browser", "User Data"),
		filepath.Join(local, "Vivaldi", "User Data"),
	}
	for _, base := range chromium {
		for _, sub := range []string{"Cache", "Code Cache", "GPUCache"} {
			browserCache = append(browserCache, expandGlob(filepath.Join(base, "*", sub))...)
		}
	}
	browserCache = append(browserCache, expandGlob(filepath.Join(local, "Mozilla", "Firefox", "Profiles", "*", "cache2"))...)
	browserCache = append(browserCache, expandGlob(filepath.Join(filepath.Dir(local), "Roaming", "Opera Software", "Opera Stable", "Cache"))...)

	thumbs := filepath.Join(local, "Microsoft", "Windows", "Explorer")

	return []*CleanTarget{
		{Key: "user_temp", Title: i18n.T("ملفات مؤقتة للمستخدم الحالي (%TEMP%)"), DefaultOn: true,
			Paths: []string{userTemp}},
		{Key: "all_users_temp", Title: i18n.T("ملفات مؤقتة لكل المستخدمين بالجهاز"), DefaultOn: true,
			NeedsAdmin: true, Paths: otherTemps},
		{Key: "windows_temp", Title: i18n.T(`ملفات ويندوز المؤقتة (Windows\Temp)`), DefaultOn: true,
			NeedsAdmin: true, Paths: []string{filepath.Join(windir, "Temp")}},
		{Key: "crash_reports", Title: i18n.T("تقارير الأعطال (WER و CrashDumps)"), DefaultOn: true, NeedsAdmin: true,
			Paths: []string{filepath.Join(local, "CrashDumps"), filepath.Join(wer, "ReportArchive"),
				filepath.Join(wer, "ReportQueue"), filepath.Join(wer, "Temp")}},
		{Key: "wu_cache", Title: i18n.T("ملفات تحديثات ويندوز المحمّلة"), NeedsAdmin: true,
			Note:  i18n.T("آمن، ويندوز يحمّلها من جديد إذا احتاجها"),
			Paths: []string{filepath.Join(windir, "SoftwareDistribution", "Download")}},
		{Key: "delivery_opt", Title: i18n.T("كاش Delivery Optimization"), NeedsAdmin: true,
			Paths: []string{filepath.Join(windir, "ServiceProfiles", "NetworkService", "AppData", "Local",
				"Microsoft", "Windows", "DeliveryOptimization", "Cache")}},
		{Key: "memory_dumps", Title: i18n.T("ملفات Minidump (الشاشة الزرقاء)"), NeedsAdmin: true,
			Note:  i18n.T("خلها إذا تحاول تحل مشكلة شاشة زرقاء"),
			Paths: []string{filepath.Join(windir, "Minidump"), filepath.Join(windir, "LiveKernelReports")}},
		{Key: "shader_cache", Title: i18n.T("كاش الشيدرز (DirectX و NVIDIA و AMD و Intel)"),
			Note: i18n.T("⚠ أول تشغيل للعبة بعدها يكون أبطأ وفيه تقطيع لين ينبني الكاش. امسحه بس إذا عندك مشكلة رسوم أو بعد تحديث التعريف"),
			Paths: []string{filepath.Join(local, "D3DSCache"), filepath.Join(local, "NVIDIA", "DXCache"),
				filepath.Join(local, "NVIDIA", "GLCache"),
				filepath.Join(localLow, "NVIDIA", "PerDriverVersion", "DXCache"),
				filepath.Join(localLow, "NVIDIA", "PerDriverVersion", "GLCache"),
				filepath.Join(local, "AMD", "DxCache"), filepath.Join(local, "AMD", "DxcCache"),
				filepath.Join(local, "AMD", "VkCache"), filepath.Join(local, "AMD", "GLCache"),
				filepath.Join(localLow, "Intel", "ShaderCache")}},
		{Key: "browser_cache", Title: i18n.T("كاش المتصفحات (Chrome و Edge و Brave و Firefox…)"),
			Note:  i18n.T("ما يحذف كلمات المرور ولا السجل ولا الكوكيز — بس أول فتح للمواقع يكون أبطأ شوي"),
			Paths: browserCache},
		{Key: "thumbnail_cache", Title: i18n.T("كاش الصور المصغّرة والأيقونات"),
			Note:  i18n.T("ويندوز يبنيها من جديد تلقائياً"),
			Paths: []string{thumbs}},
		{Key: "gpu_installers", Title: i18n.T("ملفات تثبيت تعريفات كرت الشاشة القديمة (NVIDIA و AMD)"), NeedsAdmin: true,
			Note: i18n.T("ملفات انفكّت أو تحمّلت وقت تثبيت التعريف. تعريفك الحالي ما يتأثر"),
			Paths: append([]string{filepath.Join(systemDrive+`\`, "NVIDIA", "DisplayDriver"), filepath.Join(programData, "NVIDIA Corporation", "Downloader")},
				expandGlob(filepath.Join(systemDrive+`\`, "AMD", "*"))...)},
		{Key: "windows_logs", Title: i18n.T("سجلات ويندوز القديمة (CBS و DISM والتحديثات)"), NeedsAdmin: true,
			Note: i18n.T("سجلات قديمة لأدوات الإصلاح والتحديث، ويندوز يكتب غيرها"),
			Paths: []string{filepath.Join(windir, "Logs", "CBS"), filepath.Join(windir, "Logs", "DISM"), filepath.Join(windir, "Logs", "MoSetup"),
				filepath.Join(windir, "Logs", "WindowsUpdate"), filepath.Join(windir, "Logs", "MeasuredBoot")}},
		{Key: "recycle_bin", Title: i18n.T("سلة المحذوفات"), Special: "recycle",
			Note: i18n.T("⚠ حذف نهائي، ما تقدر ترجع الملفات بعدها")},
	}
}

// expandGlob returns the directories matching pattern (empty when none).
func expandGlob(pattern string) []string {
	m, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	return m
}

// safeRoot refuses drive roots and top-level folders (except a top-level Temp folder).
func safeRoot(path string) bool {
	if path == "" {
		return false
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() || isReparse(fi) {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	vol := filepath.VolumeName(abs)
	rest := strings.ReplaceAll(abs[len(vol):], "/", `\`)
	var parts []string
	for _, p := range strings.Split(rest, `\`) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) >= 2 {
		return true
	}
	return len(parts) == 1 && (strings.EqualFold(parts[0], "temp") || strings.EqualFold(parts[0], "tmp"))
}

type fileItem struct {
	path  string
	size  int64
	mtime time.Time
}

// walkFiles lists regular files under root, never following links or junctions.
func walkFiles(root string, fn func(fileItem) bool) {
	stack := []string{root}
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			full := filepath.Join(dir, e.Name())
			fi, err := os.Lstat(full)
			if err != nil || isReparse(fi) {
				continue
			}
			if fi.IsDir() {
				stack = append(stack, full)
			} else if fi.Mode().IsRegular() {
				if !fn(fileItem{full, fi.Size(), fi.ModTime()}) {
					return
				}
			}
		}
	}
}

// removeEmptyDirs deletes empty sub-folders bottom-up (never the root, never links).
func removeEmptyDirs(root string, depth int) {
	if depth > 64 {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		full := filepath.Join(root, e.Name())
		fi, err := os.Lstat(full)
		if err != nil || isReparse(fi) || !fi.IsDir() {
			continue
		}
		removeEmptyDirs(full, depth+1)
		_ = os.Remove(full) // fails unless empty
	}
}

// Scan measures what would be removed.
func (t *CleanTarget) Scan(minAgeHours float64) {
	t.Size, t.Files = 0, 0
	if t.Special == "recycle" {
		t.Size, t.Files = RecycleBinSize()
		t.Scanned = true
		return
	}
	cutoff := time.Now().Add(-time.Duration(minAgeHours * float64(time.Hour)))
	for _, root := range t.Paths {
		if !safeRoot(root) {
			continue
		}
		walkFiles(root, func(f fileItem) bool {
			if !f.mtime.After(cutoff) {
				t.Size += f.size
				t.Files++
			}
			return true
		})
	}
	t.Scanned = true
}

// Clean deletes the old files. Files in use are skipped.
func (t *CleanTarget) Clean(minAgeHours float64, progress func(string)) CleanResult {
	var r CleanResult
	if t.Special == "recycle" {
		size, items := RecycleBinSize()
		if EmptyRecycleBin() {
			r.Deleted, r.Freed = items, size
		} else {
			r.Skipped = items
		}
		return r
	}
	cutoff := time.Now().Add(-time.Duration(minAgeHours * float64(time.Hour)))
	for _, root := range t.Paths {
		if !safeRoot(root) {
			continue
		}
		var files []fileItem
		walkFiles(root, func(f fileItem) bool {
			if !f.mtime.After(cutoff) {
				files = append(files, f)
			}
			return true
		})
		for _, f := range files {
			_ = os.Chmod(f.path, 0o666) // clear read-only
			if err := os.Remove(f.path); err != nil {
				r.Skipped++
				continue
			}
			r.Deleted++
			r.Freed += f.size
			if progress != nil && r.Deleted%300 == 0 {
				progress(fmt.Sprintf(i18n.T("%s: تم حذف %d ملف..."), t.Title, r.Deleted))
			}
		}
		removeEmptyDirs(root, 0)
	}
	return r
}

// HumanSize formats bytes.
func HumanSize(n int64) string {
	f := float64(n)
	switch {
	case f < 1024:
		return fmt.Sprintf("%.0f B", f)
	case f < 1024*1024:
		return fmt.Sprintf("%.0f KB", f/1024)
	case f < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", f/1024/1024)
	default:
		return fmt.Sprintf("%.1f GB", f/1024/1024/1024)
	}
}
