package main

import (
	"regexp"
	"strings"
	"testing"
)

var verbRe = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)

func verbs(s string) string {
	var out []string
	for _, v := range verbRe.FindAllString(s, -1) {
		if v != "%%" {
			out = append(out, v)
		}
	}
	return strings.Join(out, " ")
}

// Every text must exist in all four languages with identical format verbs.
func TestAllLanguagesComplete(t *testing.T) {
	for key, row := range table {
		for i, s := range row {
			if strings.TrimSpace(s) == "" {
				t.Errorf("key %q: language %s is empty", key, langs[i].Code)
			}
			if verbs(s) != verbs(row[0]) {
				t.Errorf("key %q: language %s has format verbs %q, English has %q", key, langs[i].Code, verbs(s), verbs(row[0]))
			}
		}
	}
	if len(langs) != 4 {
		t.Fatal("expected 4 languages")
	}
}

func TestTranslate(t *testing.T) {
	if T("en", "tab_home") != "HOME" || T("hu", "tab_home") != "FŐOLDAL" || T("de", "tab_settings") != "EINSTELLUNGEN" || T("pl", "btn_play") != "GRAJ" {
		t.Fatal("basic lookups")
	}
	if T("xx", "tab_home") != "HOME" {
		t.Fatal("unknown language must fall back to English")
	}
	if T("de", "l_avail", "v1.2.0") != "Update verfügbar: v1.2.0" {
		t.Fatal("args")
	}
	setLang("pl")
	defer setLang("en")
	if tr("tab_home") != "START" || getLang() != "pl" {
		t.Fatal("tr/setLang")
	}
	setLang("zz")
	if getLang() != "en" {
		t.Fatal("setLang fallback")
	}
}

func TestKeyedErr(t *testing.T) {
	err := kerr("err_dl_http", 404)
	if err.Error() != "Download failed: HTTP 404" {
		t.Fatalf("english text: %q", err.Error())
	}
	setLang("hu")
	defer setLang("en")
	if errText(err) != "A letöltés sikertelen: HTTP 404" {
		t.Fatalf("hu text: %q", errText(err))
	}
}

// Every key used in the code must exist in the table.
func TestUsedKeysExist(t *testing.T) {
	for _, f := range []string{"logic.go", "main_windows.go"} {
		src := readFileT(t, f)
		for _, m := range regexp.MustCompile(`(?:tr|kerr|T)\((?:"\w+", )?"([a-z_]+)"`).FindAllStringSubmatch(src, -1) {
			if _, ok := table[m[1]]; !ok {
				t.Errorf("%s uses unknown translation key %q", f, m[1])
			}
		}
	}
}
