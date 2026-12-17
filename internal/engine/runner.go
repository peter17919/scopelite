package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"scopelite/internal/store"
)

// ErrAlreadyRunning is returned when a task is already queued or executing.
var ErrAlreadyRunning = errors.New("task is already running")

// Manager runs scan tasks in-process with a concurrency cap.
type Manager struct {
	store   *store.Store
	max     int
	sem     chan struct{}
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

// NewManager creates a task manager. maxParallel must be >= 1.
func NewManager(st *store.Store, maxParallel int) *Manager {
	if maxParallel < 1 {
		maxParallel = 1
	}
	return &Manager{store: st, max: maxParallel, sem: make(chan struct{}, maxParallel), cancels: map[string]context.CancelFunc{}}
}

// IsRunning reports whether a task is queued/running in this process.
func (m *Manager) IsRunning(taskID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.cancels[taskID]
	return ok
}

// Start queues a task for execution. The task row must already exist.
func (m *Manager) Start(taskID string) error {
	if _, err := m.store.GetTask(taskID); err != nil {
		return err
	}
	m.mu.Lock()
	if _, exists := m.cancels[taskID]; exists {
		m.mu.Unlock()
		return ErrAlreadyRunning
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancels[taskID] = cancel
	m.mu.Unlock()

	go m.execute(ctx, taskID)
	return nil
}

// Stop cancels a queued/running task. It reports whether a live task was found.
func (m *Manager) Stop(taskID string) bool {
	m.mu.Lock()
	cancel, ok := m.cancels[taskID]
	m.mu.Unlock()
	if ok {
		cancel()
	}
	return ok
}

func (m *Manager) release(taskID string) {
	m.mu.Lock()
	delete(m.cancels, taskID)
	m.mu.Unlock()
}

func (m *Manager) markStoppedWhileQueued(taskID string) {
	task, err := m.store.GetTask(taskID)
	if err != nil {
		return
	}
	if task.Status == "pending" {
		task.Status = "stopped"
		task.Stage = "已停止"
		task.EndedAt = store.Now()
		task.Error = ""
		if len(task.Logs) < 300 {
			task.Logs = append(task.Logs, stamp("任务在排队时被停止"))
		}
		_ = m.store.UpdateTask(task)
	}
}

func (m *Manager) execute(ctx context.Context, taskID string) {
	select {
	case m.sem <- struct{}{}:
		defer func() { <-m.sem; m.release(taskID) }()
	case <-ctx.Done():
		m.markStoppedWhileQueued(taskID)
		m.release(taskID)
		return
	}
	if ctx.Err() != nil {
		m.markStoppedWhileQueued(taskID)
		return
	}
	m.run(ctx, taskID)
}

// BuildSteps turns a template into executable task steps using the current
// tool defaults and global tool parameters as the base for each step.
func BuildSteps(tpl *store.Template, states map[string]store.ToolState) []store.TaskStep {
	steps := make([]store.TaskStep, 0, len(tpl.Steps))
	for _, ts := range tpl.Steps {
		def, ok := GetTool(ts.Tool)
		if !ok {
			continue
		}
		params := def.DefaultParams()
		if st, ok := states[def.Key]; ok {
			for k, v := range st.Params {
				params[k] = v
			}
		}
		for k, v := range ts.Params {
			params[k] = v
		}
		normalized, err := def.NormalizeParams(params)
		if err != nil {
			normalized = def.DefaultParams()
		}
		// Canonicalise legacy dictionary references ("small"/"common").
		for _, p := range def.Params {
			if p.Type != "dict" {
				continue
			}
			if v, ok := normalized[p.Key]; ok {
				normalized[p.Key] = NormalizeDictID(dictParamKind(def.Key), fmt.Sprint(v))
			}
		}
		label := def.Name
		mode, path, args := "builtin", "", ""
		if st, found := states[def.Key]; found {
			if strings.TrimSpace(st.DisplayName) != "" {
				label = strings.TrimSpace(st.DisplayName)
			}
			if def.SupportsExternal && st.Mode == "external" && strings.TrimSpace(st.Path) != "" {
				mode = "external"
				path = strings.TrimSpace(st.Path)
				args = strings.TrimSpace(st.Args)
			}
		}
		steps = append(steps, store.TaskStep{
			Tool: def.Key, Module: def.Module, Label: label, Params: normalized, Status: "pending",
			Mode: mode, Path: path, Args: args,
		})
	}
	return steps
}

// ToolEnabled reads the global on/off switch for a tool.
func ToolEnabled(states map[string]store.ToolState, key string) bool {
	if st, ok := states[key]; ok {
		return st.Enabled
	}
	return true
}

func stamp(msg string) string {
	return time.Now().Format("15:04:05") + "  " + msg
}

type runState struct {
	mu        sync.Mutex
	st        *store.Store
	task      *store.Task
	stepIdx   int
	lastFlush time.Time
}

func (rs *runState) logf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.task.Logs = append(rs.task.Logs, stamp(msg))
	if len(rs.task.Logs) > 300 {
		rs.task.Logs = rs.task.Logs[len(rs.task.Logs)-300:]
	}
	rs.flushLocked(false)
}

func (rs *runState) flushLocked(force bool) {
	now := time.Now()
	if !force && now.Sub(rs.lastFlush) < 300*time.Millisecond {
		return
	}
	rs.lastFlush = now
	_ = rs.st.UpdateTask(rs.task)
}

func (rs *runState) flush(force bool) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.flushLocked(force)
}

func (rs *runState) onProgress(done, total int) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.stepIdx < 0 || rs.stepIdx >= len(rs.task.Steps) {
		return
	}
	n := len(rs.task.Steps)
	step := &rs.task.Steps[rs.stepIdx]
	step.Done, step.Total = done, total
	frac := 0.0
	if total > 0 {
		frac = float64(done) / float64(total)
		if frac > 1 {
			frac = 1
		}
	}
	if n > 0 {
		p := int(((float64(rs.stepIdx) + frac) / float64(n)) * 100)
		if p > 99 {
			p = 99
		}
		if p > rs.task.Progress {
			rs.task.Progress = p
		}
	}
	rs.task.Stage = step.Label
	rs.flushLocked(false)
}

func (m *Manager) run(ctx context.Context, taskID string) {
	task, err := m.store.GetTask(taskID)
	if err != nil {
		return
	}
	fail := func(msg string) {
		task.Status = "failed"
		task.Error = msg
		task.EndedAt = store.Now()
		task.Stage = "失败"
		_ = m.store.UpdateTask(task)
	}

	tpl, err := m.store.GetTemplate(task.TemplateID)
	if err != nil {
		fail("扫描模板不存在或已被删除")
		return
	}
	states, err := m.store.ToolStates()
	if err != nil {
		fail("读取工具配置失败")
		return
	}
	steps := BuildSteps(tpl, states)
	if len(steps) == 0 {
		fail("模板中没有可用的工具步骤")
		return
	}
	hosts, ips, urls, total := ParseTargets(task.Targets)

	task.Steps = steps
	task.Status = "running"
	task.Progress = 0
	task.Stage = "准备中"
	task.Error = ""
	task.StartedAt = store.Now()
	task.EndedAt = ""
	task.AssetCount = 0
	task.Logs = []string{}
	task.TargetCount = total
	task.TemplateName = tpl.Name
	if err := m.store.UpdateTask(task); err != nil {
		return
	}

	rs := &runState{st: m.store, task: task, stepIdx: -1}
	rs.logf("开始执行任务「%s」，模板「%s」，共 %d 个目标（%d 个域名 / %d 个 IP / %d 个 URL）",
		task.Name, tpl.Name, total, len(hosts), len(ips), len(urls))
	rs.flush(true)

	rc := NewRunContext(ctx, m.store, task.ID, task.Project, hosts, ips, urls)
	rc.SetCallbacks(rs.onProgress, func(msg string) { rs.logf("%s", msg) })

	beforeAssets, _ := m.store.CountTaskAssets(task.ID)

	for i := range rs.task.Steps {
		if ctx.Err() != nil {
			rs.markStopped(i)
			return
		}
		rs.mu.Lock()
		rs.stepIdx = i
		step := &rs.task.Steps[i]
		step.Status = "running"
		step.StartedAt = store.Now()
		step.Done, step.Total, step.Found = 0, 0, 0
		step.Message = ""
		rs.task.Stage = step.Label
		rs.flushLocked(true)
		rs.mu.Unlock()

		if !ToolEnabled(states, step.Tool) {
			rs.mu.Lock()
			step.Status = "skipped"
			step.Message = "工具已在工具配置中禁用"
			step.EndedAt = store.Now()
			rs.flushLocked(true)
			rs.mu.Unlock()
			rs.logf("跳过 %s（工具已禁用）", step.Label)
			continue
		}

		rs.logf("▶ %s", step.Label)
		def, ok := GetTool(step.Tool)
		if !ok {
			rs.mu.Lock()
			step.Status = "failed"
			step.Message = "未知的工具"
			step.EndedAt = store.Now()
			rs.task.Status = "failed"
			rs.task.Error = "未知的工具：" + step.Tool
			rs.task.EndedAt = store.Now()
			rs.task.Stage = "失败"
			rs.flushLocked(true)
			rs.mu.Unlock()
			return
		}
		rc.Params = step.Params
		var runErr error
		if step.Mode == "external" {
			runErr = runExternalTool(rc, step)
		} else {
			runErr = def.Run(rc, step.Params)
		}

		if ctx.Err() != nil {
			rs.markStopped(i)
			return
		}
		if runErr != nil {
			rs.mu.Lock()
			step.Status = "failed"
			step.Message = runErr.Error()
			step.EndedAt = store.Now()
			rs.task.Status = "failed"
			rs.task.Error = fmt.Sprintf("%s 执行失败：%v", step.Label, runErr)
			rs.task.EndedAt = store.Now()
			rs.task.Stage = "失败"
			rs.flushLocked(true)
			rs.mu.Unlock()
			rs.logf("✖ %s 执行失败：%v", step.Label, runErr)
			return
		}
		afterAssets, _ := m.store.CountTaskAssets(task.ID)
		rs.mu.Lock()
		step.Status = "done"
		step.EndedAt = store.Now()
		step.Found = afterAssets - beforeAssets
		if step.Total > 0 {
			step.Done = step.Total
		}
		rs.task.AssetCount = afterAssets
		rs.flushLocked(true)
		rs.mu.Unlock()
		beforeAssets = afterAssets
	}

	rs.mu.Lock()
	if rs.task.Status != "stopped" && rs.task.Status != "failed" {
		rs.task.Status = "done"
		rs.task.Progress = 100
		rs.task.Stage = "完成"
		rs.task.EndedAt = store.Now()
		rs.flushLocked(true)
	}
	count := rs.task.AssetCount
	rs.mu.Unlock()
	rs.logf("任务完成，共关联 %d 个资产", count)
	rs.flush(true)
}

func (rs *runState) markStopped(stepIdx int) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if stepIdx >= 0 && stepIdx < len(rs.task.Steps) && rs.task.Steps[stepIdx].Status == "running" {
		rs.task.Steps[stepIdx].Status = "stopped"
		rs.task.Steps[stepIdx].EndedAt = store.Now()
		rs.task.Steps[stepIdx].Message = "已手动停止"
	}
	rs.task.Status = "stopped"
	rs.task.Stage = "已停止"
	rs.task.EndedAt = store.Now()
	rs.flushLocked(true)
	rs.task.Logs = append(rs.task.Logs, stamp("任务已手动停止"))
	_ = rs.st.UpdateTask(rs.task)
}

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9_\-.]*[a-z0-9])?$`)

// ParseTargets accepts a free-form target list: newline/comma/space separated
// hostnames, IPs and http(s) URLs. It returns de-duplicated buckets.
func ParseTargets(raw string) (hosts, ips, urls []string, total int) {
	hostSet, ipSet, urlSet := map[string]bool{}, map[string]bool{}, map[string]bool{}
	addHost := func(h string) {
		h = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
		h = strings.TrimPrefix(h, "*.")
		if h == "" {
			return
		}
		if isIP(h) {
			ipSet[h] = true
			return
		}
		if hostRe.MatchString(h) {
			hostSet[h] = true
		}
	}
	for _, line := range strings.Split(raw, "\n") {
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		tokens := strings.FieldsFunc(line, func(r rune) bool {
			return r == '\r' || r == ',' || r == ';' || unicode.IsSpace(r)
		})
		for _, tok := range tokens {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			if strings.HasPrefix(tok, "http://") || strings.HasPrefix(tok, "https://") {
				u, err := url.Parse(tok)
				if err != nil || u.Hostname() == "" {
					continue
				}
				urlSet[tok] = true
				addHost(u.Hostname())
				continue
			}
			if isIP(tok) {
				ipSet[tok] = true
				continue
			}
			host := tok
			if h, _, err := net.SplitHostPort(tok); err == nil {
				host = h
			}
			addHost(host)
		}
	}
	for h := range hostSet {
		hosts = append(hosts, h)
	}
	for ip := range ipSet {
		ips = append(ips, ip)
	}
	for u := range urlSet {
		urls = append(urls, u)
	}
	// Deterministic ordering keeps tests and logs stable.
	sortStrings(hosts)
	sortStrings(ips)
	sortStrings(urls)
	total = len(hosts) + len(ips) + len(urls)
	return
}

func sortStrings(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}
