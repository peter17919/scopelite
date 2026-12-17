package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"scopelite/internal/engine"
	"scopelite/internal/store"
)

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "all" {
		status = ""
	}
	items, err := s.st.ListTasks(status, 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询任务失败")
		return
	}
	counts, err := s.st.TaskStatusCounts()
	if err != nil {
		counts = map[string]int{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "statusCounts": counts})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string `json:"name"`
		Targets      string `json:"targets"`
		TemplateID   string `json:"templateId"`
		Project      string `json:"project"`
		EnterpriseID string `json:"enterpriseId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.TemplateID = strings.TrimSpace(req.TemplateID)
	req.EnterpriseID = strings.TrimSpace(req.EnterpriseID)
	targets := strings.TrimSpace(req.Targets)
	enterpriseName := ""
	if req.EnterpriseID != "" {
		// Enterprise-scoped task: the root domains registered under the
		// enterprise are the target list, regardless of what the client sent.
		ent, err := s.st.GetEnterpriseRoots(req.EnterpriseID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "所选企业不存在")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取企业信息失败")
			return
		}
		if len(ent.Roots) == 0 {
			writeError(w, http.StatusBadRequest, "该企业还没有根域名，请先在「企业资产」中添加根域名")
			return
		}
		roots := make([]string, 0, len(ent.Roots))
		for _, root := range ent.Roots {
			roots = append(roots, root.RootDomain)
		}
		targets = strings.Join(roots, "\n")
		enterpriseName = ent.Name
	}
	if targets == "" {
		writeError(w, http.StatusBadRequest, "请输入扫描目标（域名、IP 或 URL），或选择一个已配置根域名的企业")
		return
	}
	tpl, err := s.st.GetTemplate(req.TemplateID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择有效的扫描模板")
		return
	}
	_, _, _, total := engine.ParseTargets(targets)
	if total == 0 {
		writeError(w, http.StatusBadRequest, "无法解析扫描目标，请检查输入格式")
		return
	}
	states, err := s.st.ToolStates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取工具配置失败")
		return
	}
	steps := engine.BuildSteps(tpl, states)
	if len(steps) == 0 {
		writeError(w, http.StatusBadRequest, "该模板没有可用的工具步骤")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "扫描任务 · " + time.Now().Format("01-02 15:04")
	}
	if len([]rune(name)) > 100 {
		name = string([]rune(name)[:100])
	}
	task := &store.Task{
		ID: store.NewID(), Name: name, Targets: targets,
		Project: strings.TrimSpace(req.Project), EnterpriseID: req.EnterpriseID, EnterpriseName: enterpriseName,
		TemplateID: tpl.ID, TemplateName: tpl.Name,
		Status: "pending", Stage: "排队中", TargetCount: total, Steps: steps,
		Logs: []string{}, CreatedAt: store.Now(),
	}
	if err := s.st.CreateTask(task); err != nil {
		writeError(w, http.StatusInternalServerError, "创建任务失败")
		return
	}
	if err := s.mgr.Start(task.ID); err != nil && !errors.Is(err, engine.ErrAlreadyRunning) {
		writeJSON(w, http.StatusCreated, map[string]any{"id": task.ID, "warning": "任务已创建，但启动失败"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": task.ID})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, err := s.st.GetTask(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询任务失败")
		return
	}
	if task.Logs == nil {
		task.Logs = []string{}
	}
	assets, _ := s.st.TaskAssets(id, 100)
	if assets == nil {
		assets = []store.Asset{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task, "assets": assets, "running": s.mgr.IsRunning(id)})
}

func (s *Server) handleStopTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, err := s.st.GetTask(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询任务失败")
		return
	}
	if s.mgr.Stop(id) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if task.Status == "running" || task.Status == "pending" {
		task.Status = "stopped"
		task.Stage = "已停止"
		task.EndedAt = store.Now()
		_ = s.st.UpdateTask(task)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	writeError(w, http.StatusConflict, "任务当前未在运行")
}

func (s *Server) handleRestartTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	task, err := s.st.GetTask(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询任务失败")
		return
	}
	if s.mgr.IsRunning(id) {
		writeError(w, http.StatusConflict, "任务正在运行，请先停止")
		return
	}
	tpl, err := s.st.GetTemplate(task.TemplateID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "任务使用的扫描模板已不存在，无法重跑")
		return
	}
	states, err := s.st.ToolStates()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取工具配置失败")
		return
	}
	steps := engine.BuildSteps(tpl, states)
	if len(steps) == 0 {
		writeError(w, http.StatusBadRequest, "该模板没有可用的工具步骤")
		return
	}
	_, _, _, total := engine.ParseTargets(task.Targets)
	task.Steps = steps
	task.TemplateName = tpl.Name
	task.TargetCount = total
	task.Status = "pending"
	task.Progress = 0
	task.Stage = "排队中"
	task.Error = ""
	task.AssetCount = 0
	task.StartedAt = ""
	task.EndedAt = ""
	task.Logs = []string{}
	if err := s.st.UpdateTask(task); err != nil {
		writeError(w, http.StatusInternalServerError, "重置任务失败")
		return
	}
	if err := s.mgr.Start(id); err != nil {
		writeError(w, http.StatusConflict, "任务启动失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mgr.Stop(id)
	err := s.st.DeleteTask(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "任务不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除任务失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
