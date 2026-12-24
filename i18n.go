package main

// Languages for the words the app shows outside its window: the tray menu,
// its tooltip and notifications, and the words it makes for you, like the
// ready-made profiles. They come from the same locales/*.js files the window
// uses, so every translation lives in one place. Shared by Legend Presence
// and Legend Optimizer.

import (
	"encoding/json"
	"io/fs"
	"strings"
	"sync"
)

var langs = map[string]bool{"en": true, "ar": true, "es": true, "fr": true, "pt": true, "de": true, "tr": true}

var i18n struct {
	mu    sync.RWMutex
	fsys  fs.FS
	lang  string
	cache map[string]map[string]string // code -> English sentence (with {0}) -> translation
}

// localeFile reads one locales/<code>.js file: an object of id -> words.
func localeFile(fsys fs.FS, code string) map[string]string {
	b, err := fs.ReadFile(fsys, "ui/locales/"+code+".js")
	if err != nil {
		return nil
	}
	// The object starts on its own line: "= {" and a line break.
	s := string(b)
	i, j := strings.Index(s, "{\n"), strings.LastIndexByte(s, '}')
	if i < 0 || j < i {
		return nil
	}
	m := map[string]string{}
	if json.Unmarshal([]byte(s[i:j+1]), &m) != nil {
		return nil
	}
	return m
}

// setLang picks the language. Unknown codes fall back to English.
func setLang(fsys fs.FS, code string) {
	if !langs[code] {
		code = "en"
	}
	i18n.mu.Lock()
	if i18n.fsys != fsys {
		i18n.cache = nil
	}
	i18n.fsys, i18n.lang = fsys, code
	i18n.mu.Unlock()
}

// words is the table for one language, read once.
func words(code string) map[string]string {
	if code == "" || code == "en" || !langs[code] {
		return nil
	}
	i18n.mu.RLock()
	m, ok := i18n.cache[code]
	fsys := i18n.fsys
	i18n.mu.RUnlock()
	if ok || fsys == nil {
		return m
	}
	en, out := localeFile(fsys, "en"), localeFile(fsys, code)
	m = make(map[string]string, len(out))
	for id, t := range out {
		if e := en[id]; e != "" && t != "" {
			m[e] = t
		}
	}
	i18n.mu.Lock()
	if i18n.cache == nil {
		i18n.cache = map[string]map[string]string{}
	}
	i18n.cache[code] = m
	i18n.mu.Unlock()
	return m
}

// trIn gives the words in one language. en is the English sentence as
// locales/en.js has it, with {0}, {1} where args go. Words without a
// translation stay in English.
func trIn(code, en string, args ...string) string {
	out, ok := words(code)[en]
	if !ok {
		out = en
	}
	if len(args) == 0 {
		return out
	}
	pairs := make([]string, 0, 2*len(args))
	for i, a := range args {
		pairs = append(pairs, "{"+string(rune('0'+i))+"}", a)
	}
	return strings.NewReplacer(pairs...).Replace(out)
}

// tr gives the words in the language picked now.
func tr(en string, args ...string) string { return trIn(curLang(), en, args...) }

// curLang is the language picked now.
func curLang() string {
	i18n.mu.RLock()
	defer i18n.mu.RUnlock()
	if i18n.lang == "" {
		return "en"
	}
	return i18n.lang
}
