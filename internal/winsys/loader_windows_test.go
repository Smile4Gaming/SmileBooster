//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"

	"gamebooster/internal/sysdir"
)

// A WebView2Loader.dll in the current folder (the folder of a project file
// that was double-clicked) is never loaded.
func TestLoaderNotFromFolder(t *testing.T) {
	dir := t.TempDir()
	b, err := os.ReadFile(filepath.Join(sysdir.System(), "version.dll")) // a real library
	if err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "WebView2Loader.dll"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	v, err := webviewloader.GetInstalledVersion()
	t.Log("WebView2:", v, err)
	var h windows.Handle
	name, _ := windows.UTF16PtrFromString("WebView2Loader.dll")
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, name, &h) == nil && h != 0 {
		t.Fatal("the file in the folder was loaded")
	}
}
