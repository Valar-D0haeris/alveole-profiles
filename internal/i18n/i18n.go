// Package i18n holds the texts, shared by the program and its page.
package i18n

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed *.json
var files embed.FS

// Texts returns the texts of a language; English for any other than French.
func Texts(language string) map[string]string {
	name := "en.json"
	if strings.HasPrefix(strings.ToLower(language), "fr") {
		name = "fr.json"
	}
	b, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	t := map[string]string{}
	if err := json.Unmarshal(b, &t); err != nil {
		panic(err)
	}
	return t
}

// T returns one text.
func T(language, key, arg string) string {
	return strings.ReplaceAll(Texts(language)[key], "{0}", arg)
}
