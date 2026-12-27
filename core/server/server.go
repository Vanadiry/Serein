// HTTP 服务：路由注册、启动、静态文件
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/httpx"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/progress"
	"github.com/vanadiry/serein/core/store"
	"github.com/vanadiry/serein/locales"
)

type Server struct {
	home         string
	config       store.Config
	allowedHosts map[string]struct{}
	mux          *http.ServeMux
	webFS        fs.FS
	ln           net.Listener
	actualAddr   string

	rulesMu sync.RWMutex
	rules   map[string]store.Rule
	rulesFP string

	// 检查结果缓存：按（工作区、Tracker 或 direct 的 type）分桶，内层按 app_id；随进程释放
	resultsMu sync.RWMutex
	results   map[checkBucketKey]map[string]checker.CheckResponse

	// 最近一次检查的失败应用集合：按（工作区、Tracker）分组；随进程释放，供刷新后恢复失败项
	failedMu sync.RWMutex
	failed   map[checkBucketKey]map[string]bool

	// 本轮进程内已经执行过检查的 Tracker（即使取消或没有产出结果）
	checkedTrackersMu sync.RWMutex
	checkedTrackers   map[checkBucketKey]bool

	// 本轮进程内是否完整执行过“检查全部”（按工作区，取消不算）
	allCheckedMu sync.Mutex
	allChecked   map[string]bool

	// 当前生效语言
	locale atomic.Value

	// 当前工作区 id，仅保存在进程内存
	workspaceMu      sync.RWMutex
	currentWorkspace string

	// userMu 保护 user/software.json（已确认的版本号）的读改写全过程
	// 读和写都要加锁，不只是防“后写覆盖先写”
	// LoadUserData 读到解析不了的文件会把它改名留档，这时另一个请求若正在往同一路径写
	// 数据会跟着进 .corrupt- 文件，正式路径反而空了
	userMu sync.RWMutex

	// syncRunning 保证同一时间只有一个规则同步任务，避免两个任务同时写规则目录
	syncRunning atomic.Bool

	// checkRunning 保证同一时间只有一个检查任务，避免重复请求上游
	checkRunning atomic.Bool

	// runPreRequests 便于测试替换，真实实现要联网
	// 测试里指向 127.0.0.1 的地址会被 SSRF 防护正确拦掉，没法构造“预请求失败”这个场景
	// 为 nil 时用 checker.RunPreRequests
	runPreRequests func(ctx context.Context, steps []store.PreRequestStep, client *http.Client) (checker.PreRequestResult, error)

	// 下载代理签名密钥；进程级随机，重启即失效
	proxySecret []byte

	// 运行时合并后的 profile，启动与同步后更新
	profile atomic.Pointer[store.Profile]
}

func (s *Server) setProfile(p store.Profile) {
	s.profile.Store(&p)
}

func (s *Server) getProfile() (store.Profile, bool) {
	p := s.profile.Load()
	if p == nil {
		return store.Profile{}, false
	}
	return *p, true
}

// goSafe 启动后台任务并兜住 panic
// net/http 只在“处理请求的那个 goroutine”上 recover
// handler 自己 spawn 出来的 goroutine 不在保护范围内，panic 一次就是整个进程静默退出
// 规则文件是远程拉来的不可信输入，解析器 panic 不该带走整个应用
// 兜住后要关闭进度，否则前端会一直转圈等一个永远不来的完成事件
func goSafe(name string, p *progress.Progress, fn func()) {
	goSafeWithLocale(name, p, locales.Default, fn)
}

func (s *Server) goSafe(name string, p *progress.Progress, fn func()) {
	goSafeWithLocale(name, p, s.currentLocale(), fn)
}

func goSafeWithLocale(name string, p *progress.Progress, lang string, fn func()) {
	go func() {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			log.LogfError("[%s] 后台任务 panic: %v\n%s", name, r, debug.Stack())
			events.Emit("error", "["+name+"]", locales.T(lang, "errors.taskPanic", map[string]any{"detail": fmt.Sprint(r)}))
			if p != nil {
				p.Close()
			}
		}()
		fn()
	}()
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Logf("[http] %s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func withCORS() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 用请求的 Host 作为允许来源，兼容 host=0.0.0.0
			w.Header().Set("Access-Control-Allow-Origin", "http://"+r.Host)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Serein-Token")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// normalizeHost 提取 Host 的主机部分并规范化，去掉端口、方括号、大小写与末尾点
func normalizeHost(raw string) string {
	h := strings.TrimSpace(raw)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	} else if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	}
	if i := strings.LastIndex(h, "%"); i >= 0 {
		h = h[:i]
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if h == "" {
		return ""
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return h
}

// addAllowedHost 加入 Host 白名单，通配监听地址不加入，避免白名单失效
func addAllowedHost(set map[string]struct{}, raw string) {
	h := normalizeHost(raw)
	if h == "" || h == "0.0.0.0" || h == "::" {
		return
	}
	set[h] = struct{}{}
}

// buildAllowedHosts 构造允许访问本服务的 Host 白名单
// 包含本机回环别名、配置的监听主机、本机网卡地址与本机主机名
// 不解析请求 Host，避免攻击者域名重新解析到本机后被误放行
func buildAllowedHosts(cfg store.Config) map[string]struct{} {
	set := make(map[string]struct{})
	for _, h := range []string{"127.0.0.1", "localhost", "::1"} {
		addAllowedHost(set, h)
	}
	host := normalizeHost(cfg.Serein.Host)
	if host != "" && host != "0.0.0.0" && host != "::" {
		addAllowedHost(set, host)
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			switch v := addr.(type) {
			case *net.IPNet:
				if !v.IP.IsUnspecified() {
					addAllowedHost(set, v.IP.String())
				}
			case *net.IPAddr:
				if !v.IP.IsUnspecified() {
					addAllowedHost(set, v.IP.String())
				}
			}
		}
	}
	if name, err := os.Hostname(); err == nil {
		addAllowedHost(set, name)
		short := strings.SplitN(name, ".", 2)[0]
		if short != "" {
			addAllowedHost(set, short)
			addAllowedHost(set, short+".local")
		}
	}
	return set
}

// hostGuard 校验 Host 白名单，防止 DNS rebinding 借浏览器访问本机接口
func (s *Server) hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed := s.allowedHosts
		if allowed == nil {
			allowed = buildAllowedHosts(s.config)
		}
		h := normalizeHost(r.Host)
		if _, ok := allowed[h]; !ok || h == "" {
			writeError(w, http.StatusForbidden, s.t("errors.hostNotAllowed", nil))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOriginGuard CSRF
func (s *Server) sameOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			switch r.Header.Get("Sec-Fetch-Site") {
			case "cross-site", "same-site":
				writeError(w, http.StatusForbidden, s.t("errors.crossSiteBlocked", nil))
				return
			}
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
					writeError(w, http.StatusForbidden, s.t("errors.originNotAllowed", nil))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /api/call/browser", s.handleCallBrowser)
	s.mux.HandleFunc("POST /api/call/downloader", s.handleCallDownloader)
	s.mux.HandleFunc("GET /api/file", s.handleFile)

	s.mux.HandleFunc("GET /api/workspaces", s.handleWorkspaces)
	s.mux.HandleFunc("POST /api/workspaces/select", s.handleWorkspaceSelect)

	s.mux.HandleFunc("GET /api/tracker/list/all", s.handleTrackerListAll)
	s.mux.HandleFunc("GET /api/tracker/list/{tracker_id}", s.handleTrackerListByID)
	s.mux.HandleFunc("POST /api/tracker/new", s.handleTrackerNew)
	s.mux.HandleFunc("POST /api/tracker/add", s.handleTrackerAdd)
	s.mux.HandleFunc("GET /api/tracker/apps", s.handleTrackerApps)

	s.mux.HandleFunc("POST /api/check", s.handleCheck)
	s.mux.HandleFunc("POST /api/check/confirm", s.handleCheckConfirm)
	s.mux.HandleFunc("POST /api/check/edit", s.handleCheckEdit)
	s.mux.HandleFunc("GET /api/check/result/{tracker_id}", s.handleCheckResult)
	s.mux.HandleFunc("GET /api/check/state", s.handleCheckState)
	s.mux.HandleFunc("GET /api/progress/{task_id}", handleProgressSSE)
	s.mux.HandleFunc("POST /api/progress/cancel/{task_id}", handleProgressCancel)
	s.mux.HandleFunc("GET /api/events", handleEvents)
	s.mux.HandleFunc("GET /api/config", s.handleConfig)
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("GET /api/settings", s.handleSettingsGet)
	s.mux.HandleFunc("POST /api/settings", s.handleSettingsPost)
	s.mux.HandleFunc("POST /api/sync", s.handleSync)

	s.mux.HandleFunc("GET /api/rules", s.handleRules)
	s.mux.HandleFunc("POST /api/rules/check", s.handleRulesCheck)
	s.mux.HandleFunc("GET /api/search", s.handleSearch)

	s.mux.Handle("GET /locales/", http.StripPrefix("/locales/", http.FileServer(http.FS(locales.FS))))

	if s.webFS != nil {
		fileServer := http.FileServer(http.FS(s.webFS))
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.Path, ".") {
				htmlPath := strings.TrimSuffix(r.URL.Path, "/") + ".html"
				if _, err := fs.Stat(s.webFS, strings.TrimPrefix(htmlPath, "/")); err == nil {
					r.URL.Path = htmlPath
				}
			}
			if s.serveAppJS(w, r.URL.Path) {
				return
			}
			if s.serveThemeJS(w, r.URL.Path) {
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

// serveAppJS 处理 /assets/app.min.js：注入下载器描述、类型与本地 API 令牌；返回是否已处理
func (s *Server) serveAppJS(w http.ResponseWriter, path string) bool {
	if path != "/assets/app.min.js" {
		return false
	}
	data, err := fs.ReadFile(s.webFS, "assets/app.min.js")
	if err != nil {
		return false
	}
	dlDesc, _ := json.Marshal(s.formatDownloaderChain(s.config.Downloader))
	dlType, _ := json.Marshal(downloaderType(s.config.Downloader))
	token, _ := json.Marshal(s.config.Serein.APIToken)
	prefix := append([]byte("window.SEREIN_API_TOKEN="), token...)
	prefix = append(prefix, ';', '\n')
	data = bytes.Replace(data, []byte(`"__DL__"`), dlDesc, 1)
	data = bytes.Replace(data, []byte(`"__DL_TYPE__"`), dlType, 1)
	data = append(prefix, data...)
	w.Header().Set("Content-Type", "application/javascript")
	w.Write(data)
	return true
}

// serveThemeJS 在 theme.min.js 前注入偏好，供首屏主题初始化使用
func (s *Server) serveThemeJS(w http.ResponseWriter, path string) bool {
	if path != "/assets/theme.min.js" {
		return false
	}
	data, err := fs.ReadFile(s.webFS, "assets/theme.min.js")
	if err != nil {
		return false
	}
	prefs, _ := json.Marshal(store.BuildPreferencesKV(s.home))
	locale, _ := json.Marshal(s.currentLocale())
	prefix := append([]byte("window.SEREIN_PREFS="), prefs...)
	prefix = append(prefix, ';', '\n')
	prefix = append(prefix, "window.SEREIN_LOCALE="...)
	prefix = append(prefix, locale...)
	prefix = append(prefix, ';', '\n')
	data = append(prefix, data...)
	w.Header().Set("Content-Type", "application/javascript")
	w.Write(data)
	return true
}

func downloaderLabel(method string) string {
	return (&Server{}).downloaderLabel(method)
}

func (s *Server) downloaderLabel(method string) string {
	switch method {
	case "browser":
		return s.t("download.browserLabel", nil)
	case "ndm":
		return "Neat Download Manager"
	case "aria2":
		return "aria2"
	case "command":
		return s.t("download.commandLabel", nil)
	default:
		return method
	}
}

func formatDownloaderChain(cfg store.DownloaderConfig) string {
	return (&Server{}).formatDownloaderChain(cfg)
}

func (s *Server) formatDownloaderChain(cfg store.DownloaderConfig) string {
	methods := cfg.EffectiveDownloaders()
	labels := make([]string, 0, len(methods))
	for _, method := range methods {
		labels = append(labels, s.downloaderLabel(method))
	}
	return strings.Join(labels, " → ")
}

// downloaderUses 报告下载器是否在首个 browser 之前的实际尝试顺序中
func downloaderUses(cfg store.DownloaderConfig, target string) bool {
	for _, method := range cfg.EffectiveDownloaders() {
		if method == "browser" {
			return target == "browser"
		}
		if method == target {
			return true
		}
	}
	return false
}

func downloaderType(cfg store.DownloaderConfig) string {
	methods := cfg.EffectiveDownloaders()
	if len(methods) == 0 {
		return "browser"
	}
	switch methods[0] {
	case "ndm", "aria2", "command":
		return "downloader"
	default:
		return "browser"
	}
}

func New(home string, webFS fs.FS) (*Server, error) {
	pref, prefErr := store.LoadPreferences(home)
	if prefErr != nil {
		log.LogfWarn("[preferences] %v", prefErr)
	} else if pref != nil {
		locales.SetCurrent(locales.Resolve(pref.Language))
	}
	cfg, err := store.LoadConfig(home)
	if err != nil {
		return nil, err
	}
	if errs := cfg.Validate(); len(errs) > 0 {
		return nil, &store.ValidationError{Errors: errs}
	}
	if cfg.Serein.APIToken == "" {
		key := "store.warnAPITokenLoopback"
		if !isLoopbackHost(cfg.Serein.Host) {
			key = "store.warnAPITokenLAN"
		}
		log.LogfWarn("[config] %s", locales.Get(key, nil))
	}
	proxy := cfg.ProxyURL()
	httpx.SetProxy(proxy)
	httpx.SetAllowPrivate(cfg.Serein.AllowPrivate)
	// 所有发往 api.github.com 的请求自动带 token.github
	var authTargets []httpx.AuthTarget
	if cfg.Access.Token.Github != "" {
		authTargets = append(authTargets, httpx.AuthTarget{Host: "api.github.com", Token: cfg.Access.Token.Github})
	}
	httpx.SetAuthTargets(authTargets)
	profile, profileErr := store.LoadProfile(home)
	if profileErr == nil {
		checker.SetVersionPrefixes(profile.VersionPrefixes)
		checker.SetVersionSuffixes(profile.VersionSuffixes)
	} else {
		log.LogfWarn("[profile] %v", profileErr)
	}
	s := &Server{
		home:         home,
		config:       cfg,
		allowedHosts: buildAllowedHosts(cfg),
		mux:          http.NewServeMux(),
		webFS:        webFS,
		rules:        make(map[string]store.Rule),
		results:      make(map[checkBucketKey]map[string]checker.CheckResponse),
	}
	if profileErr == nil {
		s.setProfile(profile)
	}
	secret, err := newProxySecret()
	if err != nil {
		return nil, err
	}
	s.proxySecret = secret
	s.setLocaleFromPrefs()
	s.reloadRules()
	s.registerRoutes()
	return s, nil
}

// loadRules 重新解析并缓存全部规则。report 为真时把解析发现的问题上报到事件总线
func (s *Server) loadRules(report bool) []store.RuleIssue {
	rules, issues, err := store.LoadRules(s.home)
	if err != nil {
		events.Emit("error", "[rules]", s.t("errors.rulesLoadFailed", map[string]any{"detail": err}))
		return issues
	}
	s.rulesMu.Lock()
	s.rules = rules
	s.rulesFP = store.RulesFingerprint(s.home)
	s.rulesMu.Unlock()
	if report && len(issues) > 0 {
		// 聚合成一条，避免一次性弹出大量 toast（前端可滚动查看全部）
		errs, warns := 0, 0
		lines := make([]string, 0, len(issues))
		for _, is := range issues {
			if is.Level == "error" {
				errs++
			} else {
				warns++
			}
			lines = append(lines, fmt.Sprintf("[%s] %s", is.Level, is.Message))
		}
		level := "warn"
		if errs > 0 {
			level = "error"
		}
		// 常驻：规则校验汇总需要用户逐条看完再关掉
		events.EmitSticky(level, "[rules]", s.t("errors.rulesValidation", map[string]any{
			"errors":   errs,
			"warnings": warns,
			"lines":    strings.Join(lines, "\n"),
		}))
	}
	return issues
}

// reloadRules 启动/拉取规则后调用：重新解析并上报问题
func (s *Server) reloadRules() {
	s.loadRules(true)
}

// getRules 返回规则表。rules/ 目录有变化时自动重新解析，否则用缓存
func (s *Server) getRules() map[string]store.Rule {
	fp := store.RulesFingerprint(s.home)
	s.rulesMu.RLock()
	if s.rules != nil && fp == s.rulesFP {
		rules := s.rules
		s.rulesMu.RUnlock()
		return rules
	}
	s.rulesMu.RUnlock()

	// 变化则重新解析，但不在读路径上报问题
	s.loadRules(false)
	s.rulesMu.RLock()
	rules := s.rules
	s.rulesMu.RUnlock()
	return rules
}

func (s *Server) Addr() string {
	if s.actualAddr != "" {
		return s.actualAddr
	}
	return fmt.Sprintf("%s:%d", s.config.Serein.Host, s.config.Serein.Port)
}

// Listen 绑定端口，并向Tauri报告实际监听地址
func (s *Server) Listen() error {
	addr := fmt.Sprintf("%s:%d", s.config.Serein.Host, s.config.Serein.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	s.ln = ln
	s.actualAddr = ln.Addr().String()
	fmt.Fprintf(os.Stdout, "SEREIN_ADDR=%s\n", s.actualAddr)
	return nil
}

// 服务端连接级超时。零值 http.Server 的 ReadHeaderTimeout / ReadTimeout 都是
// “无限制”，IdleTimeout 为 0 时回落到 ReadTimeout（同样是 0），于是三者全无限制
// 慢速滴灌 header 的连接可永久占用一个 goroutine 与 fd，而本服务无鉴权
// 可被本机任意进程访问，没有限流手段可用
// WriteTimeout 刻意不设：/api/events 与 /api/progress/{id} 是长连接 SSE
// 任何写超时都会把它们掐断。声明为 var 以便测试缩短
var (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	idleTimeout       = 120 * time.Second
	// maxHeaderBytes 与 Go 的 DefaultMaxHeaderBytes 一致，写明以免默认值变化后
	// 悄悄放宽。请求体另有 limitBody 的 1MB 上限，与此无关
	maxHeaderBytes = 1 << 20
)

// newHTTPServer 构造带连接级超时的 http.Server
func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		// WriteTimeout 留空：SSE 长连接不能有写超时
	}
}

// Serve 在已绑定的监听器上提供服务，直到收到退出信号
func (s *Server) Serve() error {
	if s.ln == nil {
		if err := s.Listen(); err != nil {
			return err
		}
	}
	srv := newHTTPServer(s.hostGuard(withCORS()(s.sameOriginGuard(s.withAPIToken(loggingMiddleware(s.mux))))))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Logf("listening on %s", s.actualAddr)
		if err := srv.Serve(s.ln); err != nil && err != http.ErrServerClosed {
			log.LogfError("server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func limitBody(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
}

// isLoopback 判断请求是否来自本机（127.0.0.0/8 或 ::1）
func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isLoopbackHost 判断监听主机是否只绑定本机
func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
