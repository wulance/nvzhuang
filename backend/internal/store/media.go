package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type UserPortrait struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id"`
	Username  string `json:"username"`
	Label     string `json:"label"`
	ImageFile string `json:"image_file"`
	ImageURL  string `json:"image_url"`
	CreatedAt string `json:"created_at"`
}

type CustomGarment struct {
	ID        int64  `json:"id"`
	Code      string `json:"id_code"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Keywords  string `json:"keywords"`
	ImageFile string `json:"image_file"`
	ImageURL  string `json:"image_url"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) migrateExtended(ctx context.Context) error {
	// 安全增量迁移：为旧表补齐新字段（若已存在则忽略错误）
	alters := []string{
		`ALTER TABLE usage_logs ADD COLUMN garment_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE usage_logs ADD COLUMN refine_instruction TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE usage_logs ADD COLUMN image_file TEXT NOT NULL DEFAULT ''`,
	}
	for _, stmt := range alters {
		_, _ = s.db.ExecContext(ctx, stmt)
	}

	extraSchema := `
CREATE TABLE IF NOT EXISTS user_portraits (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL,
	label TEXT NOT NULL DEFAULT '',
	image_file TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_user_portraits_user ON user_portraits(user_id, id DESC);

CREATE TABLE IF NOT EXISTS custom_garments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	code TEXT NOT NULL UNIQUE,
	title TEXT NOT NULL,
	category TEXT NOT NULL,
	keywords TEXT NOT NULL DEFAULT '',
	image_file TEXT NOT NULL,
	created_at TEXT NOT NULL
);
`
	if _, err := s.db.ExecContext(ctx, extraSchema); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO system_settings(key, value) VALUES('hidden_categories', '[]')`)
	_, _ = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO system_settings(key, value) VALUES('hidden_databases', '[]')`)
	return s.migrateAnalytics(ctx)
}

func extForImageMIME(mime string) string {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}

func randomFileName(prefix, mime string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%d_%s%s", prefix, time.Now().Unix(), hex.EncodeToString(b), extForImageMIME(mime))
}

func sanitizeMediaFileName(name string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(name))
	if clean == "" || clean == "." || clean == ".." || strings.ContainsAny(clean, `/\`) || clean != strings.TrimSpace(name) {
		return "", errors.New("非法文件名")
	}
	return clean, nil
}

func (s *Store) SaveMediaFile(subdir, prefix, mime string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errors.New("图片内容为空")
	}
	dir := filepath.Join(s.dataDir, subdir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	fname := randomFileName(prefix, mime)
	fullPath := filepath.Join(dir, fname)
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return "", err
	}
	return fname, nil
}

func (s *Store) ReadMediaFile(subdir, fileName string) ([]byte, string, error) {
	clean, err := sanitizeMediaFileName(fileName)
	if err != nil {
		return nil, "", err
	}
	fullPath := filepath.Join(s.dataDir, subdir, clean)
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, "", err
	}
	mime := "image/png"
	switch strings.ToLower(filepath.Ext(clean)) {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	}
	return raw, mime, nil
}

func (s *Store) removeMediaFile(subdir, fileName string) {
	if clean, err := sanitizeMediaFileName(fileName); err == nil {
		_ = os.Remove(filepath.Join(s.dataDir, subdir, clean))
	}
}

// ===== 生成记录（含图片）=====

func (s *Store) RecordUsageWithImage(ctx context.Context, userID int64, username, modelAlias, modelName, garmentID, refineInst, status string, durationMs int64, errSummary, imageFile string) int64 {
	if len(errSummary) > 300 {
		errSummary = errSummary[:300]
	}
	if len(refineInst) > 500 {
		refineInst = refineInst[:500]
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO usage_logs(user_id, username, model_alias, model_name, garment_id, refine_instruction, image_file, status, duration_ms, error_summary, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, username, modelAlias, modelName, garmentID, refineInst, imageFile, status, durationMs, errSummary, now,
	)
	if err != nil {
		return 0
	}
	id, _ := res.LastInsertId()
	return id
}

func (s *Store) ListUsageLogsFiltered(ctx context.Context, userID int64, username string, onlyWithImage bool, limit int) ([]UsageLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	where := []string{"1=1"}
	var args []interface{}
	if userID > 0 {
		where = append(where, "user_id = ?")
		args = append(args, userID)
	}
	if strings.TrimSpace(username) != "" {
		where = append(where, "username = ?")
		args = append(args, strings.TrimSpace(username))
	}
	if onlyWithImage {
		where = append(where, "image_file != ''")
	}
	args = append(args, limit)

	q := fmt.Sprintf(`SELECT id, user_id, username, model_alias, model_name, garment_id, refine_instruction, image_file, status, duration_ms, error_summary, created_at
		FROM usage_logs WHERE %s ORDER BY id DESC LIMIT ?`, strings.Join(where, " AND "))
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UsageLog
	for rows.Next() {
		var l UsageLog
		if err := rows.Scan(&l.ID, &l.UserID, &l.Username, &l.ModelAlias, &l.ModelName, &l.GarmentID, &l.RefineInstruction, &l.ImageFile, &l.Status, &l.DurationMs, &l.ErrorSummary, &l.CreatedAt); err != nil {
			return nil, err
		}
		if l.ImageFile != "" {
			l.ImageURL = "/api/v1/media/generations/" + l.ImageFile
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *Store) DeleteUsageLog(ctx context.Context, id, requesterID int64, isAdmin bool) error {
	var ownerID int64
	var imageFile string
	if err := s.db.QueryRowContext(ctx, `SELECT user_id, image_file FROM usage_logs WHERE id = ?`, id).Scan(&ownerID, &imageFile); err != nil {
		return errors.New("记录不存在")
	}
	if !isAdmin && ownerID != requesterID {
		return errors.New("无权删除他人记录")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM usage_logs WHERE id = ?`, id); err != nil {
		return err
	}
	if imageFile != "" {
		s.removeMediaFile("generations", imageFile)
	}
	return nil
}

func (s *Store) CanAccessGenerationFile(ctx context.Context, fileName string, userID int64, isAdmin bool) bool {
	clean, err := sanitizeMediaFileName(fileName)
	if err != nil {
		return false
	}
	if isAdmin {
		return true
	}
	var ownerID int64
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM usage_logs WHERE image_file = ? LIMIT 1`, clean).Scan(&ownerID); err != nil {
		return false
	}
	return ownerID == userID
}

// ===== 我的常用人像（不限数量）=====

func (s *Store) CreateUserPortrait(ctx context.Context, userID int64, username, label, mime string, imgBytes []byte) (*UserPortrait, error) {
	fname, err := s.SaveMediaFile("portraits", fmt.Sprintf("u%d", userID), mime, imgBytes)
	if err != nil {
		return nil, err
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = "常用人像 " + time.Now().Format("01-02 15:04")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO user_portraits(user_id, username, label, image_file, created_at) VALUES(?, ?, ?, ?, ?)`,
		userID, username, label, fname, now,
	)
	if err != nil {
		s.removeMediaFile("portraits", fname)
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &UserPortrait{
		ID:        id,
		UserID:    userID,
		Username:  username,
		Label:     label,
		ImageFile: fname,
		ImageURL:  "/api/v1/media/portraits/" + fname,
		CreatedAt: now,
	}, nil
}

func (s *Store) ListUserPortraits(ctx context.Context, userID int64, username string) ([]UserPortrait, error) {
	where := []string{"1=1"}
	var args []interface{}
	if userID > 0 {
		where = append(where, "user_id = ?")
		args = append(args, userID)
	}
	if strings.TrimSpace(username) != "" {
		where = append(where, "username = ?")
		args = append(args, strings.TrimSpace(username))
	}
	q := fmt.Sprintf(`SELECT id, user_id, username, label, image_file, created_at FROM user_portraits WHERE %s ORDER BY id DESC`, strings.Join(where, " AND "))
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []UserPortrait
	for rows.Next() {
		var p UserPortrait
		if err := rows.Scan(&p.ID, &p.UserID, &p.Username, &p.Label, &p.ImageFile, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.ImageURL = "/api/v1/media/portraits/" + p.ImageFile
		list = append(list, p)
	}
	return list, nil
}

func (s *Store) DeleteUserPortrait(ctx context.Context, id, requesterID int64, isAdmin bool) error {
	var ownerID int64
	var imageFile string
	if err := s.db.QueryRowContext(ctx, `SELECT user_id, image_file FROM user_portraits WHERE id = ?`, id).Scan(&ownerID, &imageFile); err != nil {
		return errors.New("人像不存在")
	}
	if !isAdmin && ownerID != requesterID {
		return errors.New("无权删除他人人像")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM user_portraits WHERE id = ?`, id); err != nil {
		return err
	}
	s.removeMediaFile("portraits", imageFile)
	return nil
}

func (s *Store) CanAccessPortraitFile(ctx context.Context, fileName string, userID int64, isAdmin bool) bool {
	clean, err := sanitizeMediaFileName(fileName)
	if err != nil {
		return false
	}
	if isAdmin {
		return true
	}
	var ownerID int64
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM user_portraits WHERE image_file = ? LIMIT 1`, clean).Scan(&ownerID); err != nil {
		return false
	}
	return ownerID == userID
}

// ===== 管理员自定义公共服装图库 =====

func (s *Store) CreateCustomGarment(ctx context.Context, title, category, keywords, mime string, imgBytes []byte) (*CustomGarment, error) {
	title = strings.TrimSpace(title)
	category = strings.TrimSpace(category)
	if title == "" {
		return nil, errors.New("服装名称不能为空")
	}
	if category == "" {
		category = "春"
	}
	fname, err := s.SaveMediaFile("garments", "garment", mime, imgBytes)
	if err != nil {
		return nil, err
	}
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	code := "CUS-" + strings.ToUpper(hex.EncodeToString(b))
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO custom_garments(code, title, category, keywords, image_file, created_at) VALUES(?, ?, ?, ?, ?, ?)`,
		code, title, category, strings.TrimSpace(keywords), fname, now,
	)
	if err != nil {
		s.removeMediaFile("garments", fname)
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &CustomGarment{
		ID:        id,
		Code:      code,
		Title:     title,
		Category:  category,
		Keywords:  strings.TrimSpace(keywords),
		ImageFile: fname,
		ImageURL:  "/api/v1/media/garments/" + fname,
		CreatedAt: now,
	}, nil
}

func (s *Store) ListCustomGarments(ctx context.Context) ([]CustomGarment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, code, title, category, keywords, image_file, created_at FROM custom_garments ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []CustomGarment
	for rows.Next() {
		var g CustomGarment
		if err := rows.Scan(&g.ID, &g.Code, &g.Title, &g.Category, &g.Keywords, &g.ImageFile, &g.CreatedAt); err != nil {
			return nil, err
		}
		g.ImageURL = "/api/v1/media/garments/" + g.ImageFile
		list = append(list, g)
	}
	return list, nil
}

func (s *Store) DeleteCustomGarment(ctx context.Context, id int64) error {
	var imageFile string
	if err := s.db.QueryRowContext(ctx, `SELECT image_file FROM custom_garments WHERE id = ?`, id).Scan(&imageFile); err != nil {
		return errors.New("服装不存在")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM custom_garments WHERE id = ?`, id); err != nil {
		return err
	}
	s.removeMediaFile("garments", imageFile)
	return nil
}

func parseJSONStringSlice(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func marshalJSONStringSlice(items []string) string {
	if items == nil {
		items = []string{}
	}
	b, _ := json.Marshal(items)
	return string(b)
}

// Keep sql imported cleanly
var _ = sql.ErrNoRows
