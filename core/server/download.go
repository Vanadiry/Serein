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
	"time"

	"github.com/gorilla/websocket"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/store"
)

// openBrowser 便于测试替换浏览器的最终回落
var openBrowser = OpenBrowser

func (s *Server) handleCallDownloader(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r) {
		writeError(w, http.StatusForbidden, s.t("errors.onlyLocal", nil))
		return
	}
	limitBody(w, r)
	var body struct {
		URL string `json:"url"`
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
	log.Logf("[download] %s (downloader=%q)", body.URL, s.config.Downloader.EffectiveDownloaders())
	status, message := s.dispatchDownload(body.URL)
	writeJSON(w, http.StatusOK, map[string]string{"status": status, "message": message})
}

// dispatchDownload 按配置顺序尝试下载器，全部失败后回落到浏览器
func (s *Server) dispatchDownload(targetURL string) (string, string) {
	var failures []string
	for _, method := range s.config.Downloader.EffectiveDownloaders() {
		switch method {
		case "browser":
			openBrowser(targetURL)
			return "ok", s.t("download.openedInBrowser", nil)

		case "ndm":
			if err := sendToNDM(targetURL); err != nil {
				log.LogfWarn("[download] ndm: %v", err)
				failures = append(failures, s.t("download.ndmNotRunning", nil))
				continue
			}
			return "ok", s.t("download.sentNdm", nil)

		case "aria2":
			if err := s.sendToAria2(s.config.Downloader.Aria2, targetURL); err != nil {
				log.LogfWarn("[download] aria2: %v", err)
				failures = append(failures, s.t("download.aria2Failed", nil))
				continue
			}
			return "ok", s.t("download.sentAria2", nil)

		case "command":
			program, err := s.runDownloadCommand(s.config.Downloader.Command, targetURL)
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

func runDownloadCommand(cfg store.CommandDownloadConfig, targetURL string) (string, error) {
	return (&Server{}).runDownloadCommand(cfg, targetURL)
}

func (s *Server) runDownloadCommand(cfg store.CommandDownloadConfig, targetURL string) (string, error) {
	if len(cfg.Args) == 0 {
		return "", errors.New(s.t("download.commandEmpty", nil))
	}
	args := append([]string(nil), cfg.Args...)
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "{url}", targetURL)
	}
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

func sendToAria2(cfg store.Aria2DownloadConfig, targetURL string) error {
	return (&Server{}).sendToAria2(cfg, targetURL)
}

func (s *Server) sendToAria2(cfg store.Aria2DownloadConfig, targetURL string) error {
	endpoint := cfg.EffectiveEndpoint()
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New(s.t("download.aria2EndpointInvalid", nil))
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      "serein",
		"method":  "aria2.addUri",
		"params":  []any{"token:" + cfg.Secret, []string{targetURL}, map[string]any{}},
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

func sendToNDM(url string) error {
	dialer := websocket.Dialer{
		Subprotocols:     []string{"neatextension.v1"},
		HandshakeTimeout: 5 * time.Second,
	}
	conn, _, err := dialer.Dial("ws://127.0.0.1:10007/download", nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	msg := fmt.Sprintf("1:GET\r\n2:%s\r\n6:normal\r\nReferer: %s\r\n", url, url)
	return conn.WriteMessage(websocket.TextMessage, []byte(msg))
}
