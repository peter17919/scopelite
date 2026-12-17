package store

import (
	"database/sql"
	"errors"
)

// ScanSchedule is a recurring enterprise-scoped scan plan. The target list is
// resolved from the enterprise's registered roots at trigger time, so adding a
// new root later automatically widens the next scheduled scan.
type ScanSchedule struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	EnterpriseID   string `json:"enterpriseId"`
	EnterpriseName string `json:"enterpriseName,omitempty"`
	TemplateID     string `json:"templateId"`
	TemplateName   string `json:"templateName,omitempty"`
	Frequency      string `json:"frequency"` // hourly | daily | weekly
	TimeOfDay      string `json:"timeOfDay"` // HH:MM for daily/weekly
	Weekday        int    `json:"weekday"`   // 0=Sunday … 6=Saturday, for weekly
	IntervalHours  int    `json:"intervalHours"`
	Enabled        bool   `json:"enabled"`
	NextRunAt      string `json:"nextRunAt,omitempty"`
	LastRunAt      string `json:"lastRunAt,omitempty"`
	LastStatus     string `json:"lastStatus,omitempty"`
	LastError      string `json:"lastError,omitempty"`
	LastTaskID     string `json:"lastTaskId,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

const scheduleColumns = `id, name, enterprise_id, enterprise_name, template_id, template_name,
 frequency, time_of_day, weekday, interval_hours, enabled, next_run_at, last_run_at,
 last_status, last_error, last_task_id, created_at, updated_at`

func scanSchedule(r rowScanner) (ScanSchedule, error) {
	var s ScanSchedule
	var enabled int
	err := r.Scan(&s.ID, &s.Name, &s.EnterpriseID, &s.EnterpriseName, &s.TemplateID, &s.TemplateName,
		&s.Frequency, &s.TimeOfDay, &s.Weekday, &s.IntervalHours, &enabled, &s.NextRunAt, &s.LastRunAt,
		&s.LastStatus, &s.LastError, &s.LastTaskID, &s.CreatedAt, &s.UpdatedAt)
	s.Enabled = enabled == 1
	return s, err
}

// ListSchedules returns all schedules newest first.
func (s *Store) ListSchedules() ([]ScanSchedule, error) {
	rows, err := s.db.Query("SELECT " + scheduleColumns + " FROM scan_schedules ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScanSchedule{}
	for rows.Next() {
		it, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetSchedule fetches one schedule by id.
func (s *Store) GetSchedule(id string) (*ScanSchedule, error) {
	it, err := scanSchedule(s.db.QueryRow("SELECT "+scheduleColumns+" FROM scan_schedules WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}

// CreateSchedule inserts a new schedule.
func (s *Store) CreateSchedule(it *ScanSchedule) error {
	_, err := s.db.Exec(`INSERT INTO scan_schedules (`+scheduleColumns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		it.ID, it.Name, it.EnterpriseID, it.EnterpriseName, it.TemplateID, it.TemplateName,
		it.Frequency, it.TimeOfDay, it.Weekday, it.IntervalHours, boolInt(it.Enabled), it.NextRunAt,
		it.LastRunAt, it.LastStatus, it.LastError, it.LastTaskID, it.CreatedAt, it.UpdatedAt)
	return err
}

// UpdateSchedule persists mutable schedule fields.
func (s *Store) UpdateSchedule(it *ScanSchedule) error {
	res, err := s.db.Exec(`UPDATE scan_schedules SET name=?, enterprise_id=?, enterprise_name=?, template_id=?, template_name=?,
 frequency=?, time_of_day=?, weekday=?, interval_hours=?, enabled=?, next_run_at=?, last_run_at=?,
 last_status=?, last_error=?, last_task_id=?, updated_at=? WHERE id=?`,
		it.Name, it.EnterpriseID, it.EnterpriseName, it.TemplateID, it.TemplateName,
		it.Frequency, it.TimeOfDay, it.Weekday, it.IntervalHours, boolInt(it.Enabled), it.NextRunAt,
		it.LastRunAt, it.LastStatus, it.LastError, it.LastTaskID, it.UpdatedAt, it.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSchedule removes one schedule. Already-created tasks are untouched.
func (s *Store) DeleteSchedule(id string) error {
	res, err := s.db.Exec("DELETE FROM scan_schedules WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DueSchedules returns enabled schedules whose next run is at or before now.
func (s *Store) DueSchedules(now string) ([]ScanSchedule, error) {
	rows, err := s.db.Query("SELECT "+scheduleColumns+` FROM scan_schedules
 WHERE enabled = 1 AND next_run_at <> '' AND next_run_at <= ? ORDER BY next_run_at ASC LIMIT 20`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScanSchedule{}
	for rows.Next() {
		it, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
