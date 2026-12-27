package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/vanadiry/serein/core/events"
	"github.com/vanadiry/serein/core/httpx"
	"github.com/vanadiry/serein/core/log"
	"github.com/vanadiry/serein/core/progress"

	"github.com/vanadiry/serein/locales"
)

// 单次抓取的体积上限（每个文件各自计算）
const maxFetchBytes = 8 << 20 // 8MB

// 规则同步的总量闸门。manifest 里的文件数与体积都由远程决定，不设上限时
// 一份声明 20 万条目的 _source.json 就能让进程 OOM（#35）
// 峰值内存 ≈ 一个顶层源内所有“本轮有变更”的源之和，所以预算按源计
// 声明为 var 而非 const，便于测试覆盖
var (
	// 单个源允许声明的文件数上限
	maxFilesPerSource = 20000
	// 单个源本轮允许下载的字节上限
	maxSourceBytes int64 = 64 << 20
)

// 提交阶段等待跨进程锁的参数：重试间隔与最长等待
// 取得锁后临界区只有毫秒级的 rename，超时给得宽是为了容忍另一个实例正在跑完整同步
const (
	commitLockRetry   = 100 * time.Millisecond
	commitLockTimeout = 30 * time.Second
)

// syncErrorText 返回给用户看的失败原因，去掉 net/http 自动加的 Get "url": 前缀
func syncErrorText(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return err.Error()
}

// getHTTP GET 一个 URL，校验状态码并限长读取
func getHTTP(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := httpx.CheckStatus(resp); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// readURLOrFile 读取内容：http(s) 走网络（带 ctx / 状态码校验 / 大小上限），否则读本地文件
func readURLOrFile(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		path, err := expandHome(rawURL)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(path)
	}
	return getHTTP(ctx, rawURL, limit)
}

// fetchSourceInfo 抓取并解析一个 _source.json，顺带剔除结构不合法的 files 条目
// 结构问题以 warn 事件上报而非报错：上游一个笔误不该挡住整个源
func fetchSourceInfo(ctx context.Context, url string) (*SourceInfo, []byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	body, err := readURLOrFile(ctx, url, maxFetchBytes)
	if err != nil {
		return nil, nil, err
	}

	var s SourceInfo
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", locales.Get("store.syncParsePrefix", map[string]any{"file": sourceFileName}), err)
	}
	if s.ID == "" {
		return nil, nil, fmt.Errorf("%s", locales.Get("store.syncMissingSourceId", map[string]any{"file": sourceFileName}))
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]+$`).MatchString(s.ID) {
		return nil, nil, fmt.Errorf("%s", locales.Get("store.syncInvalidSourceId", map[string]any{"id": fmt.Sprintf("%q", s.ID)}))
	}
	issues, rejected := validateSourceFiles(&s)
	for _, is := range issues {
		level := "warn"
		if is.Level == "error" {
			level = "error"
		}
		events.Emit(level, "[sync]", is.Message)
		log.LogfWarn("[sync] %s", is.Message)
	}
	if rejected {
		return nil, nil, fmt.Errorf("%s", locales.Get("store.syncSourceRejected", map[string]any{"detail": issues[len(issues)-1].Message}))
	}
	return &s, body, nil
}

// loadLocalFileTokens 读取本地已落盘的 marker，返回该源上次接受的 token 表
// 这就是比对基线，不需要额外的索引文件：本地 marker 天然记录了上次接受什么
// 读取失败（不存在 / 解析失败 / 格式不符）返回 nil 表示“无可信基线”
// 后果仅是本轮多下一些文件，不会损坏数据
func loadLocalFileTokens(dir string) map[string]string {
	data, err := os.ReadFile(filepath.Join(dir, sourceFileName))
	if err != nil {
		return nil
	}
	var s SourceInfo
	if json.Unmarshal(data, &s) != nil {
		return nil
	}
	return s.Files
}

// safeRelPath 校验源内相对路径
func safeRelPath(base, rel string) (string, bool) {
	if rel == "" || filepath.IsAbs(rel) {
		return "", false
	}
	cleaned := filepath.Clean(rel)
	if cleaned == "." {
		return "", false
	}
	target := filepath.Join(base, cleaned)
	r, err := filepath.Rel(base, target)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return cleaned, true
}

// readLeafFile 读取规则子源的一个文件内容：web 源走网络，本地源读文件
func readLeafFile(ctx context.Context, base string, isWeb bool, rel string) ([]byte, error) {
	if !isWeb {
		return os.ReadFile(filepath.Join(base, rel))
	}
	url := strings.TrimSuffix(base, "/") + "/" + filepath.ToSlash(rel)
	body, err := getHTTP(ctx, url, maxFetchBytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("store.syncDownloadPrefix", map[string]any{"url": url}), err)
	}
	return body, nil
}

// 异步同步（带进度）

type leafSrc struct {
	id      string
	rawBody []byte
	destDir string
	baseURL string
	files   map[string]string // 远端 manifest 全量条目，键为文件名、值为 token
	need    map[string]string // 本次需要下载并写入的条目（files 的子集）
	isWeb   bool
}

// queueMissingFiles 把“token 未变但文件已不在盘上”的条目退回待下载集合
// token 记录为已接受而文件却不见了（上次同步被中断、手工删除、清理脚本误删）
// 不补写就会留下一个永久缺失的规则，而下次同步的 token 比对会认为它已是最新
// 只做存在性检查，不把未变的内容读进内存：原地写只写变化的文件
// 未变的本来就在盘上
func queueMissingFiles(rulesDir string, l *leafSrc) {
	dir := filepath.Join(rulesDir, l.destDir)
	for name, token := range l.files {
		if _, queued := l.need[name]; queued {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			l.need[name] = token
		}
	}
}

// syncFailure 一次同步中某个规则文件失败的信息
type syncFailure struct {
	Source string `json:"source"`
	File   string `json:"file"`
	Error  string `json:"error"`
}

// syncStats 汇总一次同步的计数与失败明细
type syncStats struct {
	total    int
	skipped  int
	updated  int
	failed   int
	files    int
	fileErrs int
	failures []syncFailure
}

// progState 跨顶层源累计的进度。done/total 单调递增
// 否则第二个顶层源会把进度条清零（前端在收到 start 时会重置为 0）
type progState struct {
	done      int
	total     int
	started   bool
	sendStart func(done, total int)
}

// SyncAllSourcesAsync 同步规则源
// 顶层源之间串行，ID 认领按配置顺序，结果与 goroutine 调度无关
// 顶层源内部走树并行，最后统一剪枝、下载、提交
// onDone 在同步完成后（进度关闭后）调用，可用于重载规则缓存
func SyncAllSourcesAsync(home string, sources []string, concurrency int, p *progress.Progress, onDone func()) {
	reload := false
	defer func() {
		p.Close()
		if reload && onDone != nil {
			onDone()
		}
	}()

	ctx := p.Context()
	rulesDir := filepath.Join(home, "rules")

	st := &syncStats{}
	claimed := &idClaimer{ids: make(map[string]bool)}
	pg := &progState{sendStart: func(done, total int) { p.Send("start", "", done, total) }}

	for _, src := range sources {
		if ctx.Err() != nil {
			break
		}
		info, raw, err := fetchSourceInfo(ctx, src)
		if err != nil {
			p.Send("error", src, 0, 0)
			log.LogfWarn("[sync] fetch %s failed: %v", src, err)
			st.total++
			st.failed++
			st.failures = append(st.failures, syncFailure{Source: src, Error: syncErrorText(err)})
			continue
		}
		// ID 已被更靠前的源认领：计入总数但不算失败
		if !claimed.claim(info.ID) {
			st.total++
			continue
		}
		p.Send("list", info.ID, 0, 0)

		// 路径树先行：先把整棵树抓完，再决定要拉哪些文件
		root, fails := walkSource(ctx, info, raw, src, info.ID, concurrency, claimed, p)
		st.failures = append(st.failures, fails...)
		leaves := flattenLeaves(root)
		// 抓取失败的规则子源既不在 leaves 里也不计入 failed 的话
		// sources_total 与 sources_failed 都是 0 时前端把 hasError 判成 false
		// 随后用绿色“同步完成”渲染，被拒绝的源看起来像成功了
		st.total += len(leaves) + len(fails)
		st.failed += len(fails)
		if len(leaves) == 0 {
			continue
		}
		if syncLeaves(ctx, rulesDir, home, root, leaves, len(fails) > 0, concurrency, p, st, pg) {
			reload = true
		}
	}

	if st.updated > 0 {
		reload = true
	}
	// 结束事件由 Close 发出，见 progress.SetFinalEvent
	// 自行先发一条 done 会与 Close 的收尾 done 重复，客户端只会取到其中一条
	p.SetFinalEvent(map[string]any{
		"sources_total":   st.total,
		"sources_skipped": st.skipped,
		"sources_updated": st.updated,
		"sources_failed":  st.failed,
		"files":           st.files,
		"file_errors":     st.fileErrs,
		"failures":        st.failures,
	})
}

// sourceNode 源树的一个节点。list 型是中间层，rules 型是叶子
type sourceNode struct {
	info     *SourceInfo
	rawBody  []byte
	baseURL  string
	isWeb    bool
	destRel  string // 相对 rules/ 的目录
	children []*sourceNode
}

// idClaimer 源 ID 认领器。并发走树时同一 ID 可能被多个兄弟同时看到
type idClaimer struct {
	mu  sync.Mutex
	ids map[string]bool
}

func (c *idClaimer) claim(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ids[id] {
		return false
	}
	c.ids[id] = true
	return true
}

// walkSource 抓取一个源的规则子源 marker 并递归展开，返回树节点
// 同一层的兄弟并行抓取，9 个规则子源串行就是 9 个往返，且全部发生在任何规则文件
// 下载开始之前
func walkSource(ctx context.Context, s *SourceInfo, rawBody []byte, sourceURL, destRel string, conc int, claimed *idClaimer, p *progress.Progress) (*sourceNode, []syncFailure) {
	isLocal := !strings.HasPrefix(sourceURL, "http://") && !strings.HasPrefix(sourceURL, "https://")
	if isLocal {
		// 本地源路径可能以 ~ 开头，后续拼接子源和规则文件路径需要先展开
		if expanded, err := expandHome(sourceURL); err == nil {
			sourceURL = expanded
		}
	}
	baseURL := s.BaseURL
	if baseURL == "" {
		baseURL = filepath.Dir(sourceURL)
		if !isLocal {
			if idx := strings.LastIndex(sourceURL, "/"); idx >= 0 {
				baseURL = sourceURL[:idx]
			}
		}
	} else if isLocal {
		if expanded, err := expandHome(baseURL); err == nil {
			baseURL = expanded
		}
	}
	node := &sourceNode{info: s, rawBody: rawBody, baseURL: baseURL, isWeb: !isLocal, destRel: destRel}
	if !s.IsList() {
		return node, nil
	}

	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
	results := make([]*sourceNode, len(s.SubSources))
	resultFails := make([][]syncFailure, len(s.SubSources))

	for i, f := range s.SubSources {
		wg.Add(1)
		go func(i int, f string) {
			defer wg.Done()
			select {
			case <-ctx.Done():
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()

			subDir := filepath.Dir(f)
			var subURL string
			if isLocal {
				subURL = filepath.Join(baseURL, f)
			} else {
				subURL = strings.TrimSuffix(baseURL, "/") + "/" + f
			}
			subInfo, subRaw, err := fetchSourceInfo(ctx, subURL)
			if err != nil {
				p.Send("error", subURL, 0, 0)
				log.LogfWarn("[sync] fetch %s failed: %v", subURL, err)
				resultFails[i] = []syncFailure{{Source: subURL, Error: syncErrorText(err)}}
				return
			}
			// 目录名即该规则子源的 ID，不一致则无法确定落盘位置
			if subInfo.ID != subDir {
				msg := locales.Get("store.syncSubSourceIdMismatch", map[string]any{"url": subURL, "id": subInfo.ID, "dir": subDir})
				log.LogfWarn("[sync] %s", msg)
				resultFails[i] = []syncFailure{{Source: subURL, Error: msg}}
				return
			}
			if !claimed.claim(subInfo.ID) {
				return
			}
			p.Send("list", subInfo.ID, 0, 0)
			n, fails := walkSource(ctx, subInfo, subRaw, subURL, filepath.Join(destRel, subDir), conc, claimed, p)
			results[i] = n
			resultFails[i] = fails
		}(i, f)
	}
	wg.Wait()

	var failures []syncFailure
	for i := range results {
		failures = append(failures, resultFails[i]...)
		if results[i] != nil {
			node.children = append(node.children, results[i])
		}
	}
	return node, failures
}

// flattenLeaves 深度优先展开出全部叶子（rules 型源），顺序按 files 声明稳定
func flattenLeaves(n *sourceNode) []leafSrc {
	if n == nil {
		return nil
	}
	if len(n.children) == 0 {
		if n.info.IsList() {
			// list 型但规则子源全都没抓到，不作为叶子
			return nil
		}
		return []leafSrc{{
			id:      n.info.ID,
			rawBody: n.rawBody,
			destDir: n.destRel,
			baseURL: n.baseURL,
			files:   n.info.Files,
			isWeb:   n.isWeb,
		}}
	}
	var out []leafSrc
	for _, c := range n.children {
		out = append(out, flattenLeaves(c)...)
	}
	return out
}

// dirHasRuleFiles 报告目录下是否还有规则文件
func dirHasRuleFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".toml" {
			return true
		}
	}
	return false
}

// syncLeaves 处理一个顶层源下的全部叶子：先逐文件剪枝，再并发下载，最后加锁提交
// 返回本次是否更新了规则（需要重载缓存）
func syncLeaves(ctx context.Context, rulesDir, home string, root *sourceNode, leaves []leafSrc, walkFailed bool, concurrency int, p *progress.Progress, st *syncStats, pg *progState) bool {
	// 逐文件比对 token：本地 marker 即上次接受的基线
	// 整源无差异则完全跳过；有差异时把 token 未变的条目读进 carry 一并提交（提交是整树换入，只带变化的文件会把未变的旧文件一起清掉）
	var fresh []leafSrc
	skipped := 0
	for _, l := range leaves {
		dest := filepath.Join(rulesDir, l.destDir)
		// #3 保护：manifest 为空而本地已有规则文件时拒绝提交
		// 上游返回截断的 manifest、临时故障、正在重建的站点都会走到这里
		// 提交等于用空树替换整棵目录，规则会被静默清光。保留旧规则并报错损失更小
		if len(l.files) == 0 && dirHasRuleFiles(dest) {
			msg := locales.Get("store.syncEmptyManifest", nil)
			log.LogfWarn("[sync] %s %s", l.id, msg)
			st.failures = append(st.failures, syncFailure{Source: l.id, Error: msg})
			st.failed++
			continue
		}
		local := loadLocalFileTokens(dest)
		l.need = make(map[string]string, len(l.files))
		for name, token := range l.files {
			if local[name] != token {
				l.need[name] = token
			}
		}
		// 本地有、远端已删除的条目也算需要处理：否则“上游只做了删除”时
		// 本源 token 全部匹配而被整体跳过，陈旧文件永远留在盘上
		stale := false
		for name := range local {
			if _, listed := l.files[name]; !listed {
				stale = true
				break
			}
		}
		if len(l.need) == 0 && !stale && local != nil {
			// local != nil 表示有可信基线，即 marker 存在且可解析
			// 没有基线时即使无差异也要走一次提交把源物化出来，否则 marker 永不落盘
			// 该源在界面上不可见，且每次同步都被当成“已是最新”
			p.SendMap(map[string]any{"step": "skip", "name": l.id, "files": len(l.files)})
			skipped++
			continue
		}
		queueMissingFiles(rulesDir, &l)
		fresh = append(fresh, l)
	}
	st.skipped += skipped
	if len(fresh) == 0 {
		return false
	}
	leaves = fresh

	total := 0
	for _, l := range leaves {
		total += len(l.need)
	}
	st.files += total
	pg.total += total
	if !pg.started {
		pg.started = true
		pg.sendStart(pg.done, pg.total)
	}
	for _, l := range leaves {
		p.SendMap(map[string]any{"step": "source", "name": l.id, "files": len(l.need)})
	}

	contents, leafFailed, dlFailures, dlErrors := downloadLeaves(ctx, rulesDir, leaves, concurrency, p, pg)
	st.failures = append(st.failures, dlFailures...)
	st.fileErrs += dlErrors
	// 单文件下载失败仍提交其余成功文件，但该源计入失败并保留失败文件的旧 token
	incomplete := make([]bool, len(leaves))
	for i := range leaves {
		incomplete[i] = leafFailed[i] || len(contents[i]) < len(leaves[i].need)
	}
	// 取消时不提交
	if ctx.Err() != nil {
		return false
	}
	// 临界区是整个 rules/ 树的写入
	// 跨进程互斥，两个实例并发写同一棵树会交错出“文件已删而 marker 声称最新”的永久缺失，见 lock.go
	// 拿不到锁就整体放弃本次提交，不做任何修改
	lock, err := AcquireFileLock(ctx, home, commitLockTimeout, commitLockRetry)
	if err != nil {
		st.failed += len(leaves)
		st.failures = append(st.failures, syncFailure{Source: locales.Get("store.syncFileLock", nil), Error: err.Error()})
		return false
	}
	defer lock.Release()
	updated, removedFiles, commitFailures, commitFailed := commitLeaves(rulesDir, leaves, contents, leafFailed)
	st.updated += updated
	st.failures = append(st.failures, commitFailures...)
	for i := range leaves {
		if incomplete[i] || commitFailed[i] {
			st.failed++
		}
	}
	// 不变量 C 加门禁 1：本轮有任何规则子源没抓成功，就无法区分“上游删掉了它”与“这次没抓到”
	// 此时一律不动目录，误删的代价远大于留下一个陈旧目录
	if walkFailed {
		emitRemovalSummary(removedFiles, nil)
		if root != nil {
			log.LogfWarn("[sync] %s 有规则子源未抓取成功，跳过孤立规则子源清理", root.destRel)
		}
		return updated > 0
	}
	p.SendMap(map[string]any{"step": "write", "name": locales.Get("store.syncWritingSources", map[string]any{"count": len(leaves)})})
	var removedDirs []string
	if root != nil {
		removedDirs = pruneOrphanSubSources(rulesDir, root)
	}
	emitRemovalSummary(removedFiles, removedDirs)
	return updated > 0
}

// downloadTask 一个待下载的规则文件
type downloadTask struct {
	leaf  int    // 对应 leaves 的下标
	id    string // 源 ID（失败归属）
	base  string // 该源目录的绝对路径
	isWeb bool
	rel   string // 源内相对文件名
}

// downloadLeaves 并发下载各规则子源的文件（内存暂存）；返回失败标记、失败明细与文件错误数
// 用固定数量的 worker 从带缓冲 channel 取任务。每个文件起一个 goroutine 的话
// 10000 条规则就是 10000 个 goroutine 与闭包，只为并发跑 concurrency 个
func downloadLeaves(ctx context.Context, rulesDir string, leaves []leafSrc, concurrency int, p *progress.Progress, pg *progState) ([]map[string][]byte, []bool, []syncFailure, int) {
	workers := concurrency
	if workers < 1 {
		workers = 1
	}

	contents := make([]map[string][]byte, len(leaves))
	leafFailed := make([]bool, len(leaves))
	total := 0
	for i := range leaves {
		// 只装本轮下载到的文件：原地写只写变化的文件，未变的已在盘上
		contents[i] = make(map[string][]byte, len(leaves[i].need))
		total += len(leaves[i].need)
	}
	// 任务数不足并发数时不必起更多 worker
	if total < workers {
		workers = total
	}
	if workers == 0 {
		return contents, leafFailed, nil, 0
	}

	fileErrors := 0
	var failures []syncFailure
	var mu sync.Mutex
	// 每源已下载字节数：超预算即放弃该源（不变量 D）。manifest 只给 token不给体积
	// 体积只能边下边量。放弃后派发端不再为它排队，避免继续消耗带宽
	downloaded := make([]int64, len(leaves))
	overBudget := make([]bool, len(leaves))

	queue := make(chan downloadTask, workers*2)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range queue {
				body, err := readLeafFile(ctx, task.base, task.isWeb, task.rel)
				mu.Lock()
				pg.done++
				name := task.rel
				switch {
				case err != nil:
					// 单文件失败不放弃整个源：其余文件照常提交，marker 只推进成功项
					fileErrors++
					failures = append(failures, syncFailure{Source: task.id, File: task.rel, Error: syncErrorText(err)})
					name += locales.Get("store.syncFileFailedSuffix", nil)
				case overBudget[task.leaf]:
					// 已在别处判定超预算，这里不再保留内容
				default:
					downloaded[task.leaf] += int64(len(body))
					if downloaded[task.leaf] > maxSourceBytes {
						overBudget[task.leaf] = true
						leafFailed[task.leaf] = true
						fileErrors++
						msg := locales.Get("store.syncSourceBudgetExceeded", map[string]any{"limit": maxSourceBytes})
						failures = append(failures, syncFailure{Source: task.id, Error: msg})
						events.Emit("warn", "[sync]", msg)
						log.LogfWarn("[sync] %s: %s", task.id, msg)
					} else {
						contents[task.leaf][task.rel] = body
					}
				}
				p.Send("file", name, pg.done, pg.total)
				mu.Unlock()
			}
		}()
	}

	// 派发：非法路径就地记失败，不进队列
	for i := range leaves {
		l := leaves[i]
		base := filepath.Join(rulesDir, l.destDir)
		for f := range l.need {
			rel, ok := safeRelPath(base, f)
			if !ok {
				events.Emit("warn", "[sync]", locales.Get("store.syncSkipInvalidPath", map[string]any{"file": fmt.Sprintf("%q", f), "source": l.id}))
				mu.Lock()
				leafFailed[i] = true
				fileErrors++
				failures = append(failures, syncFailure{Source: l.id, File: f, Error: locales.Get("store.syncInvalidFilePath", nil)})
				mu.Unlock()
				continue
			}
			mu.Lock()
			skip := overBudget[i]
			mu.Unlock()
			if skip {
				continue // 该源已超预算，不再为它排队
			}
			select {
			case <-ctx.Done():
				// 取消：关闭队列让 worker 退出，剩余任务不下载
				close(queue)
				wg.Wait()
				return contents, leafFailed, failures, fileErrors
			case queue <- downloadTask{leaf: i, id: l.id, base: l.baseURL, isWeb: l.isWeb, rel: rel}:
			}
		}
	}
	close(queue)
	wg.Wait()
	return contents, leafFailed, failures, fileErrors
}

// commitLeaves 原地提交
// 每个规则子源分三步，顺序不可调换
// (1) 写入全部规则文件
// (2) 删除 manifest 未列出的 .toml（不变量 B）
// (3) 写入版本标记（不变量 A）
// marker 必须最后写，它是下次同步唯一的跳过判据
// 先写标记再落文件，中途崩溃会留下“标记声称最新、内容却缺失”的状态
// 下次同步据此跳过，该规则文件永久缺失。放在两步之后则退化成“标记未推进”，可自愈
// 任一文件写失败即放弃本源剩余步骤：目标目录可能已写入部分新内容，但标记不推进
// 下次同步会重做本源。不返回“整树换入”那种“旧内容原样保留”的更强保证。原地写拿不到那个保证，代价是崩溃后需要一次重拉而非零成本回滚
// 单文件下载失败时其余文件照常写入，marker 对成功项用新 token、对失败项保留旧 token
// 下次同步只重试失败项，也不会把缺失文件误判为已是最新
// 返回每个叶子是否提交失败，供调用方统一计数（避免与下载失败重复）
func commitLeaves(rulesDir string, leaves []leafSrc, contents []map[string][]byte, leafFailed []bool) (int, []string, []syncFailure, []bool) {
	updated := 0
	var removed []string
	var failures []syncFailure
	commitFailed := make([]bool, len(leaves))
	for i := range leaves {
		if leafFailed[i] {
			continue
		}
		l := leaves[i]
		partial := len(contents[i]) < len(l.need)
		if partial && len(contents[i]) == 0 {
			// 待下载文件全失败：没有可落盘的新内容，保留原目录等待下次重试
			continue
		}
		dest := filepath.Join(rulesDir, l.destDir)
		markerBody := l.rawBody
		if partial {
			var err error
			markerBody, err = partialMarkerBody(l, loadLocalFileTokens(dest), contents[i])
			if err != nil {
				events.Emit("error", "[sync]", locales.Get("store.syncCommitFailed", map[string]any{"id": l.id, "detail": err}))
				log.LogfWarn("[sync] commit %s failed: %v", l.id, err)
				failures = append(failures, syncFailure{Source: l.id, Error: err.Error()})
				commitFailed[i] = true
				continue
			}
		}
		leafRemoved, err := commitLeafInPlaceTracked(dest, contents[i], l.files, markerBody)
		if err != nil {
			events.Emit("error", "[sync]", locales.Get("store.syncCommitFailed", map[string]any{"id": l.id, "detail": err}))
			log.LogfWarn("[sync] commit %s failed: %v", l.id, err)
			failures = append(failures, syncFailure{Source: l.id, Error: err.Error()})
			commitFailed[i] = true
			continue
		}
		updated++
		removed = append(removed, leafRemoved...)
	}
	return updated, removed, failures, commitFailed
}

// partialMarkerBody 为部分成功的规则子源生成 marker：
// 成功下载的条目用远端新 token，未下载的条目沿用本地旧 token，新增但未下成的条目省略
// 下次同步据此只重试失败项，避免整源重下，也避免把缺失文件误判为已是最新
func partialMarkerBody(l leafSrc, local map[string]string, downloaded map[string][]byte) ([]byte, error) {
	var info SourceInfo
	if err := json.Unmarshal(l.rawBody, &info); err != nil {
		return nil, err
	}
	merged := make(map[string]string, len(l.files))
	for name, token := range l.files {
		if _, ok := downloaded[name]; ok {
			merged[name] = token
			continue
		}
		if old, ok := local[name]; ok {
			merged[name] = old
		}
	}
	info.Files = merged
	return json.Marshal(info)
}

func commitLeafInPlace(dest string, files map[string][]byte, manifest map[string]string, rawBody []byte) error {
	_, err := commitLeafInPlaceTracked(dest, files, manifest, rawBody)
	return err
}

func commitLeafInPlaceTracked(dest string, files map[string][]byte, manifest map[string]string, rawBody []byte) ([]string, error) {
	if err := os.MkdirAll(dest, 0755); err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("store.syncCreateDirPrefix", map[string]any{"path": dest}), err)
	}
	// 1. 规则文件
	for name, body := range files {
		if err := writeFileSync(filepath.Join(dest, name), body, 0644); err != nil {
			return nil, fmt.Errorf("%s: %w", locales.Get("store.syncWritePrefix", map[string]any{"path": name}), err)
		}
	}
	// 2. 删除 manifest 未列出的规则文件（只删文件，不碰子目录，子目录归不变量 C 管）
	entries, err := os.ReadDir(dest)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("store.syncReadDirPrefix", map[string]any{"path": dest}), err)
	}
	var removed []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		if _, listed := manifest[e.Name()]; listed {
			continue
		}
		if err := os.Remove(filepath.Join(dest, e.Name())); err != nil {
			return nil, fmt.Errorf("%s: %w", locales.Get("store.syncDeletePrefix", map[string]any{"name": e.Name()}), err)
		}
		log.Logf("[sync] 删除 %s/%s，因为上游已不再列出", l2a(dest), e.Name())
		removed = append(removed, e.Name())
	}
	// 3. 版本标记最后写
	if err := writeFileSync(filepath.Join(dest, sourceFileName), rawBody, 0644); err != nil {
		return nil, fmt.Errorf("%s: %w", locales.Get("store.syncWritePrefix", map[string]any{"path": sourceFileName}), err)
	}
	return removed, nil
}

// l2a 把目录绝对路径缩成便于日志阅读的形式
func l2a(dir string) string { return filepath.ToSlash(dir) }

// pruneOrphanSubSources 递归删除“本地存在但本轮未声明”的规则子源目录（不变量 C）
// 逐层进行：每个 list 型节点的目录下，一级子目录必须与本轮声明的规则子源一一对应
// 只删含合法 _source.json 的目录（门禁 2），用户手动放置的目录一律不动
func pruneOrphanSubSources(rulesDir string, n *sourceNode) []string {
	if n == nil {
		return nil
	}
	var removed []string
	if n.info.IsList() {
		declared := make(map[string]bool, len(n.children))
		for _, c := range n.children {
			declared[filepath.Base(c.destRel)] = true
		}
		dir := filepath.Join(rulesDir, n.destRel)
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() || declared[e.Name()] {
					continue
				}
				child := filepath.Join(dir, e.Name())
				if !hasValidMarker(child) {
					continue // 门禁 2：无 marker 的目录是用户放置的，不动
				}
				if err := os.RemoveAll(child); err != nil {
					log.LogfWarn("[sync] 删除孤立规则子源 %s 失败: %v", child, err)
					continue
				}
				log.Logf("[sync] 删除孤立规则子源 %s，因为上游已不再列出", l2a(child))
				removed = append(removed, e.Name())
			}
		}
	}
	for _, c := range n.children {
		removed = append(removed, pruneOrphanSubSources(rulesDir, c)...)
	}
	return removed
}

// emitRemovalSummary 将本轮因上游移除的文件与孤儿子源合并为一条警告
func emitRemovalSummary(files, dirs []string) {
	files = dedupePreserveOrder(files)
	dirs = dedupePreserveOrder(dirs)
	if len(files) == 0 && len(dirs) == 0 {
		return
	}
	if len(dirs) == 0 {
		if len(files) == 1 {
			events.Emit("warn", "[sync]", locales.Get("store.syncRemovedFile", map[string]any{"file": files[0]}))
			return
		}
		events.Emit("warn", "[sync]", locales.Get("store.syncRemovedFiles", map[string]any{"count": len(files), "files": strings.Join(files, locales.Get("common.listSeparator", nil))}))
		return
	}
	if len(files) == 0 {
		if len(dirs) == 1 {
			events.Emit("warn", "[sync]", locales.Get("store.syncRemovedSubSource", map[string]any{"dir": dirs[0]}))
			return
		}
		events.Emit("warn", "[sync]", locales.Get("store.syncRemovedSubSources", map[string]any{"count": len(dirs), "dirs": strings.Join(dirs, locales.Get("common.listSeparator", nil))}))
		return
	}
	events.Emit("warn", "[sync]", locales.Get("store.syncRemovedSummary", map[string]any{
		"count": len(files) + len(dirs),
		"files": strings.Join(files, locales.Get("common.listSeparator", nil)),
		"dirs":  strings.Join(dirs, locales.Get("common.listSeparator", nil)),
	}))
}

func dedupePreserveOrder(items []string) []string {
	if len(items) < 2 {
		return items
	}
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, it := range items {
		if seen[it] {
			continue
		}
		seen[it] = true
		out = append(out, it)
	}
	return out
}

// hasValidMarker 报告目录是否含可解析的 _source.json
func hasValidMarker(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, sourceFileName))
	if err != nil {
		return false
	}
	var s SourceInfo
	return json.Unmarshal(data, &s) == nil
}

func writeFileSync(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// syncDir fsync 目录本身，使其中的文件名增删落盘（POSIX 语义；Windows 上会失败，忽略）
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	d.Close()
}
