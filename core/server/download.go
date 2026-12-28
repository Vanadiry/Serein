package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/store"
)

// openBrowser 便于测试替换浏览器的最终回落
var openBrowser = OpenBrowser

var (
	downloadEventMu    sync.Mutex
	downloadEventState = map[string]string{}
)

func emitDownloadEvent(kind, level, msg string) {
	downloadEventMu.Lock()
	if msg == "" {
		delete(downloadEventState, kind)
		downloadEventMu.Unlock()
		return
	}
	if downloadEventState[kind] == msg {
		downloadEventMu.Unlock()
		return
	}
	downloadEventState[kind] = msg
	downloadEventMu.Unlock()
	events.Emit(level, "[download]", msg)
}

func (s *Server) handleCallDownloader(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r) {
		writeError(w, http.StatusForbidden, s.t("errors.onlyLocal", nil))
		return
	}
	limitBody(w, r)
	var body struct {
		URL         string `json:"url"`
		WorkspaceID string `json:"workspace_id"`
		TrackerID   string `json:"tracker_id"`
		AppID       string `json:"app_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
		writeError(w, http.StatusBadRequest, s.t("errors.missingUrl", nil))
		return
	}
	u, err := parseHTTPURL(body.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	body.URL = u
	dir, warnings, ctxErr := s.resolveDownloadDir(body.WorkspaceID, body.TrackerID, body.AppID)
	emitDownloadEvent("dir", "warn", strings.Join(warnings, "\n"))
	emitDownloadEvent("context", "error", ctxErr)
	log.Logf("[download] %s (downloader=%q, dir=%q)", body.URL, s.config.Downloader.EffectiveDownloaders(), dir)
	status, message := s.dispatchDownload(body.URL, dir)
	writeJSON(w, http.StatusOK, map[string]string{"status": status, "message": message})
}

// resolveDownloadDir 解析下载目录；上下文缺失或解析失败时回退到全局目录并返回错误文本
func (s *Server) resolveDownloadDir(workspaceID, trackerID, appID string) (string, []string, string) {
	fallback := func(reason string) (string, []string, string) {
		dir, warnings := store.ResolveDownloadDir(store.DownloadDirLayers{
			DownloaderDir: s.config.Downloader.DownloadDir,
		})
		return dir, warnings, reason
	}
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(trackerID) == "" || strings.TrimSpace(appID) == "" {
		return fallback(s.t("download.contextMissing", nil))
	}
	ws, base, err := s.workspaceByID(workspaceID)
	if err != nil {
		return fallback(s.t("download.contextResolveFailed", map[string]any{"detail": s.workspaceErrorText(err)}))
	}
	if !store.ValidTrackerName(trackerID) {
		return fallback(s.t("download.contextResolveFailed", map[string]any{"detail": s.t("errors.invalidTrackerId", map[string]any{"id": trackerID})}))
	}
	trackerDir, entryDir, err := store.LoadTrackerDownloadDirs(base, trackerID, appID)
	if err != nil {
		return fallback(s.t("download.contextResolveFailed", map[string]any{"detail": err.Error()}))
	}
	dir, warnings := store.ResolveDownloadDir(store.DownloadDirLayers{
		DownloaderDir: s.config.Downloader.DownloadDir,
		WorkspaceDir:  ws.DownloadDir,
		TrackerDir:    trackerDir,
		EntryDir:      entryDir,
	})
	return dir, warnings, ""
}

// dispatchDownload 按配置顺序尝试下载器，全部失败后回落到浏览器
func (s *Server) dispatchDownload(targetURL, dir string) (string, string) {
	var failures []string
	for _, method := range s.config.Downloader.EffectiveDownloaders() {
		switch method {
		case "browser":
			openBrowser(targetURL)
			return "ok", s.t("download.openedInBrowser", nil)

		case "aria2":
			if err := s.sendToAria2(s.config.Downloader.Aria2, targetURL, dir); err != nil {
				log.LogfWarn("[download] aria2: %v", err)
				failures = append(failures, s.t("download.aria2Failed", nil))
				continue
			}
			return "ok", s.t("download.sentAria2", nil)

		case "command":
			program, err := s.runDownloadCommand(s.config.Downloader.Command, targetURL, dir)
			if err != nil {
				log.LogfWarn("[download] command: %v", err)
				failures = append(failures, err.Error())
				continue
			}
			return "ok", s.t("download.commandInvoked", map[string]any{"program": program})

		default:
			log.LogfWarn("[download] unknown downloader %q", method)
			failures = append(failures, s.t("download.unknownDownloader", map[string]any{"method": method}))
		}
	}
	openBrowser(targetURL)
	if len(failures) > 0 {
		return "ok", s.t("download.fallback", map[string]any{
			"failures": strings.Join(failures, s.t("common.failureSeparator", nil)),
		})
	}
	return "ok", s.t("download.openedInBrowser", nil)
}

func renderDownloadCommandArgs(raw []string, targetURL, dir string) []string {
	args := append([]string(nil), raw...)
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "{url}", targetURL)
		args[i] = strings.ReplaceAll(args[i], "{dir}", dir)
	}
	return args
}

func runDownloadCommand(cfg store.CommandDownloadConfig, targetURL, dir string) (string, error) {
	return (&Server{}).runDownloadCommand(cfg, targetURL, dir)
}

func (s *Server) runDownloadCommand(cfg store.CommandDownloadConfig, targetURL, dir string) (string, error) {
	if len(cfg.Args) == 0 {
		return "", errors.New(s.t("download.commandEmpty", nil))
	}
	args := renderDownloadCommandArgs(cfg.Args, targetURL, dir)
	program := args[0]
	if _, err := exec.LookPath(program); err != nil {
		return "", errors.New(s.t("download.programNotFound", map[string]any{"program": program}))
	}
	if err := startDetached(exec.Command(program, args[1:]...)); err != nil {
		log.LogfWarn("[download] 启动 %s 失败: %v", program, err)
		return "", errors.New(s.t("download.programStartFailed", map[string]any{"program": program}))
	}
	return program, nil
}

func sendToAria2(cfg store.Aria2DownloadConfig, targetURL, dir string) error {
	return (&Server{}).sendToAria2(cfg, targetURL, dir)
}

func (s *Server) sendToAria2(cfg store.Aria2DownloadConfig, targetURL, dir string) error {
	endpoint := cfg.EffectiveEndpoint()
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New(s.t("download.aria2EndpointInvalid", nil))
	}
	options := map[string]any{}
	if dir != "" {
		options["dir"] = dir
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      "serein",
		"method":  "aria2.addUri",
		"params":  []any{"token:" + cfg.Secret, []string{targetURL}, options},
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post(endpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", s.t("download.aria2ConnectPrefix", nil), err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("%s: %w", s.t("download.aria2ReadPrefix", nil), err)
	}
	var result struct {
		Result string `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return errors.New(s.t("download.aria2InvalidResponse", nil))
	}
	if result.Error != nil {
		return errors.New(s.t("download.aria2RpcError", map[string]any{"detail": result.Error.Message}))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if strings.TrimSpace(result.Result) == "" {
		return errors.New(s.t("download.aria2MissingResult", nil))
	}
	return nil
}
