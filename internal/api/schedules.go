package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"scopelite/internal/engine"
	"scopelite/internal/scheduler"
	"scopelite/internal/store"
)

type schedulePayload struct {
	Name          string `json:"name"`
	EnterpriseID  string `json:"enterpriseId"`
	TemplateID    string `json:"templateId"`
	Frequency     string `json:"frequency"`
	TimeOfDay     string `json:"timeOfDay"`
	Weekday       int    `json:"weekday"`
	IntervalHours int    `json:"intervalHours"`
	Enabled       *bool  `json:"enabled"`
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListSchedules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取计划任务失败")
		return
	}
	// Reflect current names in the UI even if an enterprise/template was renamed
	// after the plan was created.
	for i := range items {
		if ent, err := s.st.GetEnterpriseRoots(items[i].EnterpriseID); err == nil {
			items[i].EnterpriseName = ent.Name
		}
		if tpl, err := s.st.GetTemplate(items[i].TemplateID); err == nil {
			items[i].TemplateName = tpl.Name
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var p schedulePayload
	if err := decodeJSON(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := store.Now()
	it := &store.ScanSchedule{ID: store.NewID(), CreatedAt: now, UpdatedAt: now, Enabled: true}
	if err := s.applySchedulePayload(it, &p, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.st.CreateSchedule(it); err != nil {
		writeError(w, http.StatusInternalServerError, "创建计划任务失败")
		return
	}
	s.sched.Wake()
	writeJSON(w, http.StatusCreated, map[string]any{"item": it})
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	it, err := s.st.GetSchedule(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "计划任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取计划任务失败")
		return
	}
	var p schedulePayload
	if err := decodeJSON(w, r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.applySchedulePayload(it, &p, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	it.UpdatedAt = store.Now()
	if err := s.st.UpdateSchedule(it); err != nil {
		writeError(w, http.StatusInternalServerError, "保存计划任务失败")
		return
	}
	s.sched.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"item": it})
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteSchedule(r.PathValue("id")); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "计划任务不存在")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "删除计划任务失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleToggleSchedule(w http.ResponseWriter, r *http.Request) {
	it, err := s.st.GetSchedule(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "计划任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取计划任务失败")
		return
	}
	it.Enabled = !it.Enabled
	it.UpdatedAt = store.Now()
	if it.Enabled {
		next, nerr := scheduler.NextRun(it.Frequency, it.TimeOfDay, it.Weekday, it.IntervalHours, time.Now())
		if nerr != nil {
			writeError(w, http.StatusBadRequest, nerr.Error())
			return
		}
		it.NextRunAt = scheduler.FormatTime(next)
	} else {
		it.NextRunAt = ""
	}
	if err := s.st.UpdateSchedule(it); err != nil {
		writeError(w, http.StatusInternalServerError, "保存计划任务失败")
		return
	}
	s.sched.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"item": it})
}

func (s *Server) handleRunSchedule(w http.ResponseWriter, r *http.Request) {
	task, err := s.sched.RunNow(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "计划任务不存在")
		return
	}
	if errors.Is(err, scheduler.ErrScheduleBusy) {
		writeError(w, http.StatusConflict, "上一次计划任务仍在运行，请稍后再试")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"taskId": task.ID})
}

func (s *Server) applySchedulePayload(it *store.ScanSchedule, p *schedulePayload, creating bool) error {
	p.EnterpriseID = strings.TrimSpace(p.EnterpriseID)
	p.TemplateID = strings.TrimSpace(p.TemplateID)
	if p.EnterpriseID == "" {
		return fmt.Errorf("请选择扫描企业")
	}
	ent, err := s.st.GetEnterpriseRoots(p.EnterpriseID)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("所选企业不存在")
	}
	if err != nil {
		return fmt.Errorf("读取企业失败")
	}
	if len(ent.Roots) == 0 {
		return fmt.Errorf("企业「%s」还没有根域名，请先在「企业资产」中添加", ent.Name)
	}
	if p.TemplateID == "" {
		return fmt.Errorf("请选择扫描模板")
	}
	tpl, err := s.st.GetTemplate(p.TemplateID)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("所选模板不存在")
	}
	if err != nil {
		return fmt.Errorf("读取模板失败")
	}
	states, err := s.st.ToolStates()
	if err != nil {
		return fmt.Errorf("读取工具配置失败")
	}
	if len(engine.BuildSteps(tpl, states)) == 0 {
		return fmt.Errorf("该模板没有可用的工具步骤")
	}

	freq := strings.ToLower(strings.TrimSpace(p.Frequency))
	if freq == "" {
		freq = "daily"
	}
	if freq != "hourly" && freq != "daily" && freq != "weekly" {
		return fmt.Errorf("执行频率必须是 hourly / daily / weekly")
	}
	interval := p.IntervalHours
	if freq == "hourly" {
		if interval <= 0 {
			interval = 1
		}
		if interval > 168 {
			return fmt.Errorf("执行间隔不能超过 168 小时")
		}
	} else {
		interval = 24
	}
	timeOfDay := strings.TrimSpace(p.TimeOfDay)
	if timeOfDay == "" {
		timeOfDay = "02:00"
	}
	if _, err := time.Parse("15:04", timeOfDay); err != nil {
		return fmt.Errorf("执行时间格式应为 HH:MM")
	}
	weekday := p.Weekday
	if weekday < 0 || weekday > 6 {
		return fmt.Errorf("星期必须在 0-6 之间（0=周日）")
	}

	enabled := it.Enabled
	if creating {
		enabled = true
	}
	if p.Enabled != nil {
		enabled = *p.Enabled
	}

	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = "定时扫描 · " + ent.Name
	}
	if utf8.RuneCountInString(name) > 100 {
		name = string([]rune(name)[:100])
	}

	it.Name = name
	it.EnterpriseID = ent.ID
	it.EnterpriseName = ent.Name
	it.TemplateID = tpl.ID
	it.TemplateName = tpl.Name
	it.Frequency = freq
	it.TimeOfDay = timeOfDay
	it.Weekday = weekday
	it.IntervalHours = interval
	it.Enabled = enabled
	it.LastError = ""
	if enabled {
		next, err := scheduler.NextRun(freq, timeOfDay, weekday, interval, time.Now())
		if err != nil {
			return err
		}
		it.NextRunAt = scheduler.FormatTime(next)
	} else {
		it.NextRunAt = ""
	}
	return nil
}
