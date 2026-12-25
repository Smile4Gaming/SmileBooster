package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func isArabic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Arabic, r) || r == '،' || r == '؟' {
			return true
		}
	}
	return false
}

// notText are Arabic strings in the code that are not shown to the user.
var notText = map[string]bool{
	"٫": true, // the Arabic decimal sign, used when parsing numbers
	// words matched in track names (the studio guesses which track is the mic)
	"مايك": true, "دسكورد": true, "لعب": true,
}

// TestEveryArabicTextHasEnglish fails when a string in the Go code has no English
// in en.json, or when the English drops or reorders a fmt verb.
func TestEveryArabicTextHasEnglish(t *testing.T) {
	verbs := regexp.MustCompile(`%[-+# 0]*\d*(?:\.\d+)?[a-zA-Z%]`)
	root := filepath.Join("..", "..")
	n := 0
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && (info.Name() == "third_party" || info.Name() == "build" || info.Name() == "dist" || info.Name() == "tools" || info.Name() == "server") { // the server writes to the owner only
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(node ast.Node) bool {
			bl, ok := node.(*ast.BasicLit)
			if !ok || bl.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(bl.Value)
			if err != nil || !isArabic(s) || notText[s] {
				return true
			}
			n++
			en, ok := Dict()[s]
			if !ok {
				t.Errorf("%s: no English for %q", p, s)
				return true
			}
			if strings.Join(verbs.FindAllString(s, -1), " ") != strings.Join(verbs.FindAllString(en, -1), " ") {
				t.Errorf("%s: fmt verbs differ:\n  ar %q\n  en %q", p, s, en)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 300 {
		t.Fatalf("only %d Arabic strings found — is the walk broken?", n)
	}
}

func TestSwitch(t *testing.T) {
	defer SetLang("en")
	SetLang("ar")
	if T("تم ✓") != "تم ✓" || Lang() != "ar" {
		t.Fatal("Arabic should return the Arabic text")
	}
	SetLang("en")
	if T("تم ✓") != "Done ✓" || !English() {
		t.Fatalf("English: got %q", T("تم ✓"))
	}
	if T("not in the table") != "not in the table" {
		t.Fatal("unknown text should come back unchanged")
	}
	if Normalize("fr") != "en" || Normalize("ar") != "ar" {
		t.Fatal("normalize")
	}
}
