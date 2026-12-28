package i18n

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestLanguagesMatch(t *testing.T) {
	en, fr := Texts("de-DE"), Texts("fr-SN")
	for k, v := range en {
		if fr[k] == "" || strings.Contains(v, "{0}") != strings.Contains(fr[k], "{0}") {
			t.Errorf("%s differs in French", k)
		}
	}
	if len(en) != len(fr) {
		t.Errorf("%d texts in English, %d in French", len(en), len(fr))
	}
}

func TestEveryKeyExists(t *testing.T) {
	en := Texts("en")
	key := regexp.MustCompile(`data-(?:t|hint)="([\w.]+)"|\bt\("([\w.]+)"|"(err\.\w+)"`)
	for _, f := range []string{"../ui/page/index.html", "../ui/page/app.js", "../app/app.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range key.FindAllStringSubmatch(string(b), -1) {
			if k := m[1] + m[2] + m[3]; en[k] == "" {
				t.Errorf("%s: no text for %s", f, k)
			}
		}
	}
}
