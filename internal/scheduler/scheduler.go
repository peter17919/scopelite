package scheduler

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

// ErrScheduleBusy means the schedule's previous task is still running.
var ErrScheduleBusy = errors.New("schedule is busy")

// Scheduler runs enterprise-scoped scan schedules in-process.
type Scheduler struct {
	st   *store.Store
	mgr  *engine.Manager
	wake chan struct{}

	mu    sync.Mutex
	runMu sync.Mutex
}

// New creates a scheduler. Call Start to begin background polling.
func New(st *store.Store, mgr *engine.Manager) *Scheduler {
	return &Scheduler{st: st, mgr: mgr, wake: make(chan struct{}, 1)}
}

// Start launches the background loop exactly once.
func (s *Scheduler) Start() {
	go s.loop()
}

// Wake asks the scheduler to check due plans immediately (used after API edits).
func (s *Scheduler) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Scheduler) loop() {
	// Run an initial check shortly after startup, then poll periodically.
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-timer.C:
			s.runDue()
		case <-ticker.C:
			s.runDue()
		case <-s.wake:
			s.runDue()
		}
	}
}

func (s *Scheduler) runDue() {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	now := time.Now()
	due, err := s.st.DueSchedules(FormatTime(now))
	if err != nil {
		log.Printf("[scheduler] 读取计划任务失败: %v", err)
		return
	}
	for i := range due {
		it := due[i]
		if _, err := s.trigger(&it, true); err != nil {
			if errors.Is(err, ErrScheduleBusy) {
				continue
			}
			log.Printf("[scheduler] 计划任务 %s 执行失败: %v", it.Name, err)
		}
	}
}

// RunNow triggers a plan immediately without shifting its next scheduled run.
func (s *Scheduler) RunNow(id string) (*store.Task, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	it, err := s.st.GetSchedule(id)
	if err != nil {
		return nil, err
	}
	return s.trigger(it, false)
}

func (s *Scheduler) trigger(it *store.ScanSchedule, due bool) (*store.Task, error) {
	if due && !it.Enabled {
		return nil, fmt.Errorf("计划任务已停用")
	}
	// Do not pile up tasks if the previous scheduled run is still active.
	if it.LastTaskID != "" {
		if prev, err := s.st.GetTask(it.LastTaskID); err == nil {
			if prev.Status == "pending" || prev.Status == "running" {
				if due {
					s.markSkipped(it, "上一次计划任务仍在运行，本次触发已跳过")
				}
				return nil, ErrScheduleBusy
			}
		}
	}

	task, err := s.createTask(it, time.Now())
	if err != nil {
		s.markFailed(it, err.Error(), due)
		return nil, err
	}
	now := time.Now()
	it.LastRunAt = FormatTime(now)
	it.LastTaskID = task.ID
	it.LastStatus = "triggered"
	it.LastError = ""
	if due {
		next, nerr := NextRun(it.Frequency, it.TimeOfDay, it.Weekday, it.IntervalHours, now)
		if nerr != nil {
			it.Enabled = false
			it.NextRunAt = ""
			it.LastError = "计算下次执行时间失败: " + nerr.Error()
		} else {
			it.NextRunAt = FormatTime(next)
		}
	}
	it.UpdatedAt = store.Now()
	if err := s.st.UpdateSchedule(it); err != nil {
		log.Printf("[scheduler] 保存计划任务状态失败 %s: %v", it.Name, err)
	}
	s.Wake()
	return task, nil
}

func (s *Scheduler) markSkipped(it *store.ScanSchedule, msg string) {
	it.LastStatus = "skipped"
	it.LastError = msg
	it.UpdatedAt = store.Now()
	if next, err := NextRun(it.Frequency, it.TimeOfDay, it.Weekday, it.IntervalHours, time.Now()); err == nil {
		it.NextRunAt = FormatTime(next)
	}
	if err := s.st.UpdateSchedule(it); err != nil {
		log.Printf("[scheduler] 保存计划任务跳过状态失败 %s: %v", it.Name, err)
	}
}

func (s *Scheduler) markFailed(it *store.ScanSchedule, msg string, advance bool) {
	it.LastStatus = "failed"
	it.LastError = msg
	it.UpdatedAt = store.Now()
	if advance {
		if next, err := NextRun(it.Frequency, it.TimeOfDay, it.Weekday, it.IntervalHours, time.Now()); err == nil {
			it.NextRunAt = FormatTime(next)
		}
	}
	if err := s.st.UpdateSchedule(it); err != nil {
		log.Printf("[scheduler] 保存计划任务失败状态失败 %s: %v", it.Name, err)
	}
}

func (s *Scheduler) createTask(it *store.ScanSchedule, now time.Time) (*store.Task, error) {
	ent, err := s.st.GetEnterpriseRoots(it.EnterpriseID)
	if err != nil {
		return nil, fmt.Errorf("企业不存在或已被删除")
	}
	if len(ent.Roots) == 0 {
		return nil, fmt.Errorf("企业「%s」还没有根域名", ent.Name)
	}
	roots := make([]string, 0, len(ent.Roots))
	for _, r := range ent.Roots {
		roots = append(roots, r.RootDomain)
	}
	targets := strings.Join(roots, "\n")
	_, _, _, total := engine.ParseTargets(targets)
	if total == 0 {
		return nil, fmt.Errorf("企业根域名无法解析为扫描目标")
	}
	tpl, err := s.st.GetTemplate(it.TemplateID)
	if err != nil {
		return nil, fmt.Errorf("扫描模板不存在或已被删除")
	}
	states, err := s.st.ToolStates()
	if err != nil {
		return nil, err
	}
	steps := engine.BuildSteps(tpl, states)
	if len(steps) == 0 {
		return nil, fmt.Errorf("扫描模板没有可用的工具步骤")
	}
	task := &store.Task{
		ID: store.NewID(), Name: "定时扫描 · " + ent.Name + " · " + now.Format("01-02 15:04"),
		Targets: targets, EnterpriseID: ent.ID, EnterpriseName: ent.Name,
		TemplateID: tpl.ID, TemplateName: tpl.Name,
		Status: "pending", Stage: "排队中", TargetCount: total, Steps: steps,
		Logs: []string{}, CreatedAt: store.Now(),
	}
	if err := s.st.CreateTask(task); err != nil {
		return nil, fmt.Errorf("创建扫描任务失败: %w", err)
	}
	if err := s.mgr.Start(task.ID); err != nil && !errors.Is(err, engine.ErrAlreadyRunning) {
		return nil, fmt.Errorf("启动扫描任务失败: %w", err)
	}
	log.Printf("[scheduler] 计划任务「%s」已创建扫描任务 %s（企业 %s）", it.Name, task.ID, ent.Name)
	return task, nil
}

// FormatTime returns the canonical UTC timestamp string used by the store.
func FormatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// NextRun computes the next trigger time in the server's local timezone.
func NextRun(frequency, timeOfDay string, weekday, intervalHours int, now time.Time) (time.Time, error) {
	frequency = strings.ToLower(strings.TrimSpace(frequency))
	switch frequency {
	case "hourly":
		if intervalHours <= 0 {
			intervalHours = 1
		}
		return now.Add(time.Duration(intervalHours) * time.Hour), nil
	case "daily", "weekly":
		hh, mm, err := parseClock(timeOfDay)
		if err != nil {
			return time.Time{}, err
		}
		loc := now.Location()
		base := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, loc)
		if frequency == "daily" {
			if !base.After(now) {
				base = base.AddDate(0, 0, 1)
			}
			return base, nil
		}
		if weekday < 0 || weekday > 6 {
			return time.Time{}, fmt.Errorf("星期必须在 0-6 之间")
		}
		days := (weekday - int(now.Weekday()) + 7) % 7
		candidate := base.AddDate(0, 0, days)
		if !candidate.After(now) {
			candidate = candidate.AddDate(0, 0, 7)
		}
		return candidate, nil
	default:
		return time.Time{}, fmt.Errorf("不支持的执行频率 %q（hourly / daily / weekly）", frequency)
	}
}

func parseClock(v string) (int, int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(v))
	if err != nil {
		return 0, 0, fmt.Errorf("时间格式应为 HH:MM")
	}
	return t.Hour(), t.Minute(), nil
}
