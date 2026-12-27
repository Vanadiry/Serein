// 服务端当前语言解析
package server

import (
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/store"
	"github.com/vanadiry/serein/locales"
)

func (s *Server) currentLocale() string {
	if v, ok := s.locale.Load().(string); ok && v != "" {
		return locales.Normalize(v)
	}
	return locales.Default
}

func (s *Server) setLocaleFromPrefs() {
	pref, err := store.LoadPreferences(s.home)
	if err != nil {
		log.LogfWarn("[preferences] %v", err)
	}
	lang := "auto"
	if err == nil && pref != nil {
		lang = pref.Language
	}
	resolved := locales.Resolve(lang)
	s.locale.Store(resolved)
	locales.SetCurrent(resolved)
}

func (s *Server) t(key string, params map[string]any) string {
	return locales.T(s.currentLocale(), key, params)
}

func tListSeparator(lang string) string {
	return locales.T(lang, "common.listSeparator", nil)
}
