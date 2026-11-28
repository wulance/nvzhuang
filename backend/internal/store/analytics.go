package store

import (
	"context"
	"strings"
	"time"
)

type VisitorEvent struct {
	ID          int64  `json:"id"`
	VisitorID   string `json:"visitor_id"`
	UserID      int64  `json:"user_id"`
	Username    string `json:"username"`
	IP          string `json:"ip"`
	DeviceType  string `json:"device_type"`
	DeviceModel string `json:"device_model"`
	OS          string `json:"os"`
	Browser     string `json:"browser"`
	Screen      string `json:"screen"`
	UserAgent   string `json:"user_agent"`
	Event       string `json:"event"`
	Target      string `json:"target"`
	Detail      string `json:"detail"`
	PagePath    string `json:"page_path"`
	CreatedAt   string `json:"created_at"`
}

type EventCount struct {
	Event string `json:"event"`
	Count int    `json:"count"`
}

type IPStat struct {
	IP          string `json:"ip"`
	Username    string `json:"username"`
	DeviceModel string `json:"device_model"`
	OS          string `json:"os"`
	Count       int    `json:"count"`
	LastSeen    string `json:"last_seen"`
}

type AnalyticsSummary struct {
	TodayPV     int          `json:"today_pv"`
	TodayUV     int          `json:"today_uv"`
	TodayEvents int          `json:"today_events"`
	TotalEvents int          `json:"total_events"`
	MobileCount int          `json:"mobile_count"`
	TopEvents   []EventCount `json:"top_events"`
	TopIPs      []IPStat     `json:"top_ips"`
}

func (s *Store) migrateAnalytics(ctx context.Context) error {
	schema := `
CREATE TABLE IF NOT EXISTS visitor_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	visitor_id TEXT NOT NULL DEFAULT '',
	user_id INTEGER NOT NULL DEFAULT 0,
	username TEXT NOT NULL DEFAULT '',
	ip TEXT NOT NULL DEFAULT '',
	device_type TEXT NOT NULL DEFAULT '',
	device_model TEXT NOT NULL DEFAULT '',
	os TEXT NOT NULL DEFAULT '',
	browser TEXT NOT NULL DEFAULT '',
	screen TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	event TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT '',
	page_path TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_visitor_events_created ON visitor_events(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_visitor_events_ip ON visitor_events(ip);
CREATE INDEX IF NOT EXISTS idx_visitor_events_event ON visitor_events(event);
`
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *Store) RecordVisitorEvent(ctx context.Context, ev VisitorEvent) error {
	if strings.TrimSpace(ev.Event) == "" {
		return nil
	}
	if ev.CreatedAt == "" {
		ev.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO visitor_events(
	visitor_id, user_id, username, ip, device_type, device_model, os, browser,
	screen, user_agent, event, target, detail, page_path, created_at
) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.VisitorID, ev.UserID, ev.Username, ev.IP, ev.DeviceType, ev.DeviceModel,
		ev.OS, ev.Browser, ev.Screen, ev.UserAgent, ev.Event, ev.Target, ev.Detail,
		ev.PagePath, ev.CreatedAt,
	)
	if err != nil {
		return err
	}
	// 自动保留最近 50000 条记录，防止 SQLite 体积无限增长
	_, _ = s.db.ExecContext(ctx, `DELETE FROM visitor_events WHERE id <= (SELECT MAX(id) - 50000 FROM visitor_events)`)
	return nil
}

func (s *Store) ListVisitorEvents(ctx context.Context, eventFilter, keyword string, limit int) ([]VisitorEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 150
	}
	var conds []string
	var args []interface{}
	if ef := strings.TrimSpace(eventFilter); ef != "" {
		conds = append(conds, `event = ?`)
		args = append(args, ef)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		conds = append(conds, `(ip LIKE ? OR username LIKE ? OR target LIKE ? OR detail LIKE ? OR device_model LIKE ? OR os LIKE ? OR browser LIKE ?)`)
		args = append(args, like, like, like, like, like, like, like)
	}
	query := `SELECT id, visitor_id, user_id, username, ip, device_type, device_model, os, browser, screen, user_agent, event, target, detail, page_path, created_at FROM visitor_events`
	if len(conds) > 0 {
		query += ` WHERE ` + strings.Join(conds, ` AND `)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]VisitorEvent, 0, limit)
	for rows.Next() {
		var ev VisitorEvent
		if err := rows.Scan(
			&ev.ID, &ev.VisitorID, &ev.UserID, &ev.Username, &ev.IP, &ev.DeviceType,
			&ev.DeviceModel, &ev.OS, &ev.Browser, &ev.Screen, &ev.UserAgent,
			&ev.Event, &ev.Target, &ev.Detail, &ev.PagePath, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) GetAnalyticsSummary(ctx context.Context) (*AnalyticsSummary, error) {
	sum := &AnalyticsSummary{
		TopEvents: []EventCount{},
		TopIPs:    []IPStat{},
	}
	dayStart := time.Now().UTC().Truncate(24 * time.Hour).Format(time.RFC3339)

	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM visitor_events`).Scan(&sum.TotalEvents)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM visitor_events WHERE created_at >= ?`, dayStart).Scan(&sum.TodayEvents)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM visitor_events WHERE event = 'page_view' AND created_at >= ?`, dayStart).Scan(&sum.TodayPV)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT ip) FROM visitor_events WHERE created_at >= ? AND ip != ''`, dayStart).Scan(&sum.TodayUV)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM visitor_events WHERE device_type = 'mobile'`).Scan(&sum.MobileCount)

	if rows, err := s.db.QueryContext(ctx, `SELECT event, COUNT(1) AS c FROM visitor_events GROUP BY event ORDER BY c DESC LIMIT 8`); err == nil {
		for rows.Next() {
			var ec EventCount
			if rows.Scan(&ec.Event, &ec.Count) == nil {
				sum.TopEvents = append(sum.TopEvents, ec)
			}
		}
		_ = rows.Close()
	}

	if rows, err := s.db.QueryContext(ctx, `
SELECT ip, MAX(username) AS uname, MAX(device_model) AS dm, MAX(os) AS os, COUNT(1) AS c, MAX(created_at) AS last_seen
FROM visitor_events
WHERE ip != ''
GROUP BY ip
ORDER BY last_seen DESC
LIMIT 12`); err == nil {
		for rows.Next() {
			var st IPStat
			if rows.Scan(&st.IP, &st.Username, &st.DeviceModel, &st.OS, &st.Count, &st.LastSeen) == nil {
				sum.TopIPs = append(sum.TopIPs, st)
			}
		}
		_ = rows.Close()
	}
	return sum, nil
}

func (s *Store) ClearVisitorEvents(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM visitor_events`)
	return err
}
