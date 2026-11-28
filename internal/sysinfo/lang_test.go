package sysinfo

import (
	"os"
	"testing"

	"gamebooster/internal/i18n"
)

// These tests check the Arabic labels, so the package runs in Arabic.
func TestMain(m *testing.M) {
	i18n.SetLang("ar")
	os.Exit(m.Run())
}
