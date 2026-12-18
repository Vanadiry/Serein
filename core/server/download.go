package server

import (
	"bytes"
	"encoding/json"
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
		writeError(w, http.StatusForbidden, "仅本机可用")
		return
	}
	limitBody(w, r)
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
		writeError(w, http.StatusBadRequest, "missing url")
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
			return "ok", "已在浏览器中打开"

		case "ndm":
			if err := sendToNDM(targetURL); err != nil {
				log.LogfWarn("[download] ndm: %v", err)
				failures = append(failures, "Neat Download Manager 未运行")
				continue
			}
			return "ok", "已发送到 Neat Download Manager"

		case "aria2":
			if err := sendToAria2(s.config.Downloader.Aria2, targetURL); err != nil {
				log.LogfWarn("[download] aria2: %v", err)
				failures = append(failures, "aria2 RPC 调用失败")
				continue
			}
			return "ok", "已发送到 aria2"

		case "command":
			program, err := runDownloadCommand(s.config.Downloader.Command, targetURL)
			if err != nil {
				log.LogfWarn("[download] command: %v", err)
				failures = append(failures, err.Error())
				continue
			}
			return "ok", "已调用 " + program

		default:
			log.LogfWarn("[download] unknown downloader %q", method)
			failures = append(failures, fmt.Sprintf("未识别下载器 %q", method))
		}
	}
	openBrowser(targetURL)
	if len(failures) > 0 {
		return "ok", strings.Join(failures, "；") + "，已在浏览器中打开"
	}
	return "ok", "已在浏览器中打开"
}

func runDownloadCommand(cfg store.CommandDownloadConfig, targetURL string) (string, error) {
	if len(cfg.Args) == 0 {
		return "", fmt.Errorf("下载器命令为空")
	}
	args := append([]string(nil), cfg.Args...)
	for i := range args {
		args[i] = strings.ReplaceAll(args[i], "{url}", targetURL)
	}
	program := args[0]
	if _, err := exec.LookPath(program); err != nil {
		return "", fmt.Errorf("%s 未找到", program)
	}
	if err := startDetached(exec.Command(program, args[1:]...)); err != nil {
		log.LogfWarn("[download] 启动 %s 失败: %v", program, err)
		return "", fmt.Errorf("无法启动 %s", program)
	}
	return program, nil
}

func sendToAria2(cfg store.Aria2DownloadConfig, targetURL string) error {
	endpoint := cfg.EffectiveEndpoint()
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("downloader.aria2.endpoint 不合法")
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
		return fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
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
		return fmt.Errorf("响应不合法")
	}
	if result.Error != nil {
		return fmt.Errorf("RPC 错误：%s", result.Error.Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if strings.TrimSpace(result.Result) == "" {
		return fmt.Errorf("响应缺少 result")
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
