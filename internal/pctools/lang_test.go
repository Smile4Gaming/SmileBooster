package pctools

import (
	"os"
	"strings"
	"testing"

	"gamebooster/internal/i18n"
)

// The older tests check the Arabic wording, so the package runs in Arabic;
// TestEnglishOutput switches to English for its own checks.
func TestMain(m *testing.M) {
	i18n.SetLang("ar")
	os.Exit(m.Run())
}

func TestEnglishOutput(t *testing.T) {
	i18n.SetLang("en")
	defer i18n.SetLang("ar")
	if m := netActionMessage("restore", "", "RESULT: NOTHING", true); strings.ContainsAny(m, "ابتثجحخدذرزسشصضطظعغفقكلمنهوي") {
		t.Errorf("restore message still Arabic: %q", m)
	}
	r := parseRestoreResult([]byte(`{"Results":[{"What":"","Ok":true}],"Already":true}`))
	if r.Message != "This fix was already undone." {
		t.Errorf("restore result: %q", r.Message)
	}
}
