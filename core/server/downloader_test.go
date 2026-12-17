package server

import (
	"testing"

	"github.com/vanadiry/serein/core/store"
)

func TestDownloaderDisplay(t *testing.T) {
	cases := []struct {
		dl   store.DownloaderList
		want string
	}{
		{nil, "浏览器"},
		{store.DownloaderList{"browser"}, "浏览器"},
		{store.DownloaderList{"ndm"}, "Neat Download Manager"},
		{store.DownloaderList{"aria2"}, "aria2"},
		{store.DownloaderList{"command"}, "自定义命令"},
		{store.DownloaderList{"aria2", "command"}, "aria2 → 自定义命令"},
	}
	for _, c := range cases {
		cfg := store.DownloadConfig{Downloader: c.dl}
		if got := formatDownloaderChain(cfg); got != c.want {
			t.Errorf("formatDownloaderChain(%v) = %q, want %q", c.dl, got, c.want)
		}
	}
}

func TestDownloaderType(t *testing.T) {
	cases := []struct {
		dl   store.DownloaderList
		want string
	}{
		{nil, "browser"},
		{store.DownloaderList{"browser"}, "browser"},
		{store.DownloaderList{"ndm"}, "downloader"},
		{store.DownloaderList{"aria2", "browser"}, "downloader"},
		{store.DownloaderList{"browser", "aria2"}, "browser"},
	}
	for _, c := range cases {
		cfg := store.DownloadConfig{Downloader: c.dl}
		if got := downloaderType(cfg); got != c.want {
			t.Errorf("downloaderType(%v) = %q, want %q", c.dl, got, c.want)
		}
	}
}

func TestDownloaderUses(t *testing.T) {
	cfg := store.DownloadConfig{Downloader: store.DownloaderList{"aria2", "command"}}
	if !downloaderUses(cfg, "aria2") || !downloaderUses(cfg, "command") || downloaderUses(cfg, "ndm") {
		t.Error("aria2 与 command 应视为使用中")
	}
	cfg.Downloader = store.DownloaderList{"browser", "aria2"}
	if downloaderUses(cfg, "aria2") {
		t.Error("浏览器之后的方法不会执行")
	}
}
