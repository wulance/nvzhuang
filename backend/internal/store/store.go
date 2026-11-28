package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

const (
	RoleAdmin = "admin"
	RoleUser  = "user"

	StatusActive   = "active"
	StatusDisabled = "disabled"
)

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	DailyQuota   int    `json:"daily_quota"` // -1 表示不限
	TokenVersion int    `json:"-"`
	CreatedAt    string `json:"created_at"`
	LastLoginAt  string `json:"last_login_at,omitempty"`
	TodayUsed    int    `json:"today_used"`
	TotalUsed    int    `json:"total_used"`
}

type ModelChannel struct {
	ID          int64  `json:"id"`
	Alias       string `json:"alias"`
	DisplayName string `json:"display_name"`
	Provider    string `json:"provider"`
	BaseURL     string `json:"base_url"`
	APIKeyEnc   string `json:"-"`
	APIKeyMask  string `json:"api_key_masked"`
	HasAPIKey   bool   `json:"has_api_key"`
	ModelName   string `json:"model_name"`
	Enabled     bool   `json:"enabled"`
	IsDefault   bool   `json:"is_default"`
	SortOrder   int    `json:"sort_order"`
	UpdatedAt   string `json:"updated_at"`
}

type PublicModel struct {
	Alias       string `json:"alias"`
	DisplayName string `json:"display_name"`
	Provider    string `json:"provider"`
	IsDefault   bool   `json:"is_default"`
}

type SystemSettings struct {
	AllowRegister       bool     `json:"allow_register"`
	DefaultDailyQuota   int      `json:"default_daily_quota"`
	TryonPromptOverride string   `json:"tryon_prompt_override"`
	SiteNotice          string   `json:"site_notice"`
	SiteTitle           string   `json:"site_title"`
	SiteSubtitle        string   `json:"site_subtitle"`
	HiddenCategories    []string `json:"hidden_categories"`
	HiddenDatabases     []string `json:"hidden_databases"`
}

type UsageLog struct {
	ID                int64  `json:"id"`
	UserID            int64  `json:"user_id"`
	Username          string `json:"username"`
	ModelAlias        string `json:"model_alias"`
	ModelName         string `json:"model_name"`
	GarmentID         string `json:"garment_id,omitempty"`
	RefineInstruction string `json:"refine_instruction,omitempty"`
	ImageFile         string `json:"-"`
	ImageURL          string `json:"image_url,omitempty"`
	Status            string `json:"status"`
	DurationMs        int64  `json:"duration_ms"`
	ErrorSummary      string `json:"error_summary,omitempty"`
	CreatedAt         string `json:"created_at"`
}

type DashboardStats struct {
	TotalUsers      int `json:"total_users"`
	ActiveUsers     int `json:"active_users"`
	EnabledModels   int `json:"enabled_models"`
	TodayRequests   int `json:"today_requests"`
	TodaySuccess    int `json:"today_success"`
	TotalRequests   int `json:"total_requests"`
	TotalSuccess    int `json:"total_success"`
}

type Store struct {
	db      *sql.DB
	secret  []byte
	dataDir string
}

var (
	globalMu    sync.RWMutex
	globalStore *Store
)

func Global() *Store {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalStore
}

func SetGlobal(s *Store) {
	globalMu.Lock()
	defer globalMu.Unlock()
	globalStore = s
}

func InitGlobal(ctx context.Context, dataDir string) (*Store, error) {
	s, err := Open(ctx, dataDir)
	if err != nil {
		return nil, err
	}
	SetGlobal(s)
	return s, nil
}

func Open(ctx context.Context, dataDir string) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = strings.TrimSpace(os.Getenv("NVZHUANG_DATA_DIR"))
	}
	if dataDir == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	secret, err := LoadOrCreateSecretKey(dataDir)
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "nvzhuang.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite 单写连接避免 SQLITE_BUSY
	if _, err := db.ExecContext(ctx, `PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Store{db: db, secret: secret, dataDir: dataDir}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.migrateExtended(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.bootstrap(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Secret() []byte {
	return s.secret
}

func (s *Store) migrate(ctx context.Context) error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'user',
	status TEXT NOT NULL DEFAULT 'active',
	daily_quota INTEGER NOT NULL DEFAULT 20,
	token_version INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	last_login_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS model_channels (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	alias TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL,
	provider TEXT NOT NULL,
	base_url TEXT NOT NULL DEFAULT '',
	api_key_enc TEXT NOT NULL DEFAULT '',
	model_name TEXT NOT NULL,
	enabled INTEGER NOT NULL DEFAULT 1,
	is_default INTEGER NOT NULL DEFAULT 0,
	sort_order INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS system_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS usage_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	username TEXT NOT NULL,
	model_alias TEXT NOT NULL,
	model_name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	duration_ms INTEGER NOT NULL DEFAULT 0,
	error_summary TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_usage_logs_user_created ON usage_logs(user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_usage_logs_created ON usage_logs(created_at);
`
	_, err := s.db.ExecContext(ctx, schema)
	return err
}

func (s *Store) bootstrap(ctx context.Context) error {
	// 1. 默认系统设置
	defaults := map[string]string{
		"allow_register":        "false",
		"default_daily_quota":   "-1",
		"tryon_prompt_override": "",
		"site_notice":           "",
		"site_title":            "LookStudio · 穿搭工坊",
		"site_subtitle":         "精选穿搭图库与 AI 高保真虚拟试衣间",
		"hidden_categories":     "[]",
		"hidden_databases":      "[]",
	}
	for k, v := range defaults {
		_, _ = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO system_settings(key, value) VALUES(?, ?)`, k, v)
	}

	// 2. 初始化管理员账号（仅当 users 表为空时）
	var userCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&userCount); err != nil {
		return err
	}
	if userCount == 0 {
		adminUser := strings.TrimSpace(os.Getenv("NVZHUANG_ADMIN_USERNAME"))
		if adminUser == "" {
			adminUser = "admin"
		}
		adminPass := strings.TrimSpace(os.Getenv("NVZHUANG_ADMIN_PASSWORD"))
		generated := false
		if adminPass == "" {
			adminPass = generateRandomPassword(14)
			generated = true
		}
		if _, err := s.CreateUser(ctx, adminUser, adminPass, RoleAdmin, -1); err != nil {
			return fmt.Errorf("初始化管理员失败: %w", err)
		}
		if generated {
			g.Log().Warningf(ctx, "==========================================================")
			g.Log().Warningf(ctx, "首次启动已自动创建管理员账号: %s", adminUser)
			g.Log().Warningf(ctx, "初始随机密码（仅显示一次，请登录后立即修改）: %s", adminPass)
			g.Log().Warningf(ctx, "==========================================================")
		} else {
			g.Log().Infof(ctx, "已根据环境变量初始化管理员账号: %s", adminUser)
		}
	}

	// 3. 首次启动导入现有环境变量中的模型配置（仅当 model_channels 表为空时）
	var modelCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM model_channels`).Scan(&modelCount); err != nil {
		return err
	}
	if modelCount == 0 {
		s.seedInitialModels(ctx)
	}
	return nil
}

func (s *Store) seedInitialModels(ctx context.Context) {
	type seedSpec struct {
		alias       string
		displayName string
		provider    string
		baseURL     string
		apiKey      string
		modelName   string
		sortOrder   int
	}
	var seeds []seedSpec

	if key := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")); key != "" {
		baseURL := strings.TrimSpace(os.Getenv("NVZHUANG_LLM_MODELS_GPT_IMAGE_BASE_URL"))
		if baseURL == "" {
			baseURL = "https://api.openai.com/v1"
		}
		modelName := strings.TrimSpace(os.Getenv("NVZHUANG_LLM_MODELS_GPT_IMAGE_MODEL"))
		if modelName == "" {
			modelName = "gpt-image-2"
		}
		seeds = append(seeds, seedSpec{
			alias:       "gpt-image",
			displayName: "GPT Image (" + modelName + ")",
			provider:    "openai",
			baseURL:     baseURL,
			apiKey:      key,
			modelName:   modelName,
			sortOrder:   10,
		})
	}
	if key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); key != "" {
		baseURL := strings.TrimSpace(os.Getenv("NVZHUANG_LLM_MODELS_GEMINI_BASE_URL"))
		if baseURL == "" {
			baseURL = "https://generativelanguage.googleapis.com/v1beta"
		}
		modelName := strings.TrimSpace(os.Getenv("NVZHUANG_LLM_MODELS_GEMINI_MODEL"))
		if modelName == "" {
			modelName = "gemini-3.1-flash-image"
		}
		seeds = append(seeds, seedSpec{
			alias:       "gemini",
			displayName: "Nano Banana 2 (" + modelName + ")",
			provider:    "gemini",
			baseURL:     baseURL,
			apiKey:      key,
			modelName:   modelName,
			sortOrder:   20,
		})
	}
	if key := strings.TrimSpace(os.Getenv("ARK_API_KEY")); key != "" {
		baseURL := strings.TrimSpace(os.Getenv("NVZHUANG_LLM_MODELS_DOUBAO_BASE_URL"))
		if baseURL == "" {
			baseURL = "https://ark.cn-beijing.volces.com/api/v3"
		}
		modelName := strings.TrimSpace(os.Getenv("NVZHUANG_LLM_MODELS_DOUBAO_MODEL"))
		if modelName == "" {
			modelName = "doubao-seedream-3-0-t2i-250415"
		}
		seeds = append(seeds, seedSpec{
			alias:       "doubao",
			displayName: "豆包 Seedream",
			provider:    "doubao",
			baseURL:     baseURL,
			apiKey:      key,
			modelName:   modelName,
			sortOrder:   30,
		})
	}

	for i, item := range seeds {
		_, _ = s.CreateModel(ctx, &ModelChannel{
			Alias:       item.alias,
			DisplayName: item.displayName,
			Provider:    item.provider,
			BaseURL:     item.baseURL,
			ModelName:   item.modelName,
			Enabled:     true,
			IsDefault:   i == 0,
			SortOrder:   item.sortOrder,
		}, item.apiKey)
	}
}

// ===== 用户管理 =====

func (s *Store) CreateUser(ctx context.Context, username, password, role string, dailyQuota int) (*User, error) {
	username = strings.TrimSpace(username)
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if len(password) < 6 || len(password) > 128 {
		return nil, errors.New("密码长度需在 6~128 个字符之间")
	}
	if role != RoleAdmin && role != RoleUser {
		role = RoleUser
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(username, password_hash, role, status, daily_quota, token_version, created_at) VALUES(?, ?, ?, ?, ?, 1, ?)`,
		username, string(hash), role, StatusActive, dailyQuota, now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, errors.New("用户名已存在")
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetUserByID(ctx, id)
}

func (s *Store) AuthenticateUser(ctx context.Context, username, password string) (*User, error) {
	username = strings.TrimSpace(username)
	u, err := s.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, errors.New("用户名或密码错误")
	}
	if u.Status != StatusActive {
		return nil, errors.New("该账号已被管理员禁用")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("用户名或密码错误")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.db.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ?`, now, u.ID)
	u.LastLoginAt = now
	return u, nil
}

func (s *Store) IssueToken(u *User) (string, error) {
	return SignJWT(s.secret, JWTClaims{
		UserID:   u.ID,
		Username: u.Username,
		Role:     u.Role,
		Version:  u.TokenVersion,
		Exp:      time.Now().Add(7 * 24 * time.Hour).Unix(),
	})
}

func (s *Store) ValidateToken(ctx context.Context, token string) (*User, error) {
	claims, err := VerifyJWT(s.secret, token)
	if err != nil {
		return nil, err
	}
	u, err := s.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, errors.New("用户不存在")
	}
	if u.Status != StatusActive {
		return nil, errors.New("账号已被禁用")
	}
	if u.TokenVersion != claims.Version {
		return nil, errors.New("登录状态已失效，请重新登录")
	}
	return u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, status, daily_quota, token_version, created_at, last_login_at FROM users WHERE id = ?`, id)
	return s.scanUser(ctx, row)
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, status, daily_quota, token_version, created_at, last_login_at FROM users WHERE username = ?`, username)
	return s.scanUser(ctx, row)
}

func (s *Store) scanUser(ctx context.Context, row *sql.Row) (*User, error) {
	var u User
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.Status, &u.DailyQuota, &u.TokenVersion, &u.CreatedAt, &u.LastLoginAt); err != nil {
		return nil, err
	}
	u.TodayUsed = s.CountTodayUsage(ctx, u.ID)
	u.TotalUsed = s.CountTotalUsage(ctx, u.ID)
	return &u, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, username, password_hash, role, status, daily_quota, token_version, created_at, last_login_at FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	var list []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.Status, &u.DailyQuota, &u.TokenVersion, &u.CreatedAt, &u.LastLoginAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		list = append(list, u)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// 关闭主游标后再统计用量，避免 SQLite MaxOpenConns(1) 嵌套查询死锁
	for i := range list {
		list[i].TodayUsed = s.CountTodayUsage(ctx, list[i].ID)
		list[i].TotalUsed = s.CountTotalUsage(ctx, list[i].ID)
	}
	return list, nil
}

func (s *Store) UpdateUser(ctx context.Context, id int64, role, status string, dailyQuota *int, newPassword string) (*User, error) {
	u, err := s.GetUserByID(ctx, id)
	if err != nil {
		return nil, errors.New("用户不存在")
	}
	if role != "" {
		if role != RoleAdmin && role != RoleUser {
			return nil, errors.New("无效的角色类型")
		}
		u.Role = role
	}
	if status != "" {
		if status != StatusActive && status != StatusDisabled {
			return nil, errors.New("无效的账号状态")
		}
		u.Status = status
	}
	if dailyQuota != nil {
		u.DailyQuota = *dailyQuota
	}
	bumpVersion := false
	if strings.TrimSpace(newPassword) != "" {
		if len(newPassword) < 6 || len(newPassword) > 128 {
			return nil, errors.New("密码长度需在 6~128 个字符之间")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		u.PasswordHash = string(hash)
		bumpVersion = true
	}
	if u.Status == StatusDisabled {
		bumpVersion = true
	}
	if bumpVersion {
		u.TokenVersion++
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE users SET role=?, status=?, daily_quota=?, password_hash=?, token_version=? WHERE id=?`,
		u.Role, u.Status, u.DailyQuota, u.PasswordHash, u.TokenVersion, u.ID,
	)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

func (s *Store) ChangeOwnPassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	u, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return errors.New("用户不存在")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("当前密码错误")
	}
	if len(newPassword) < 6 || len(newPassword) > 128 {
		return errors.New("新密码长度需在 6~128 个字符之间")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE users SET password_hash=?, token_version=token_version+1 WHERE id=?`, string(hash), userID)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM users WHERE id=?`, id).Scan(&role); err != nil {
		return errors.New("用户不存在")
	}
	if role == RoleAdmin {
		var adminCount int
		_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE role=? AND status=?`, RoleAdmin, StatusActive).Scan(&adminCount)
		if adminCount <= 1 {
			return errors.New("至少保留一个可用管理员账号")
		}
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id=?`, id)
	return err
}

// ===== 模型渠道管理 =====

func (s *Store) CreateModel(ctx context.Context, m *ModelChannel, rawAPIKey string) (*ModelChannel, error) {
	m.Alias = strings.TrimSpace(m.Alias)
	m.DisplayName = strings.TrimSpace(m.DisplayName)
	m.Provider = strings.ToLower(strings.TrimSpace(m.Provider))
	m.BaseURL = strings.TrimRight(strings.TrimSpace(m.BaseURL), "/")
	m.ModelName = strings.TrimSpace(m.ModelName)
	if m.Alias == "" || m.DisplayName == "" || m.ModelName == "" {
		return nil, errors.New("别名、展示名称和模型名不能为空")
	}
	if m.Provider != "openai" && m.Provider != "gemini" && m.Provider != "doubao" && m.Provider != "comfyui" {
		return nil, errors.New("不支持的协议类型（仅支持 openai / gemini / doubao / comfyui）")
	}
	encKey, err := EncryptString(s.secret, strings.TrimSpace(rawAPIKey))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if m.IsDefault {
		_, _ = s.db.ExecContext(ctx, `UPDATE model_channels SET is_default = 0`)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO model_channels(alias, display_name, provider, base_url, api_key_enc, model_name, enabled, is_default, sort_order, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Alias, m.DisplayName, m.Provider, m.BaseURL, encKey, m.ModelName, boolToInt(m.Enabled), boolToInt(m.IsDefault), m.SortOrder, now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, errors.New("模型别名已存在")
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetModelByID(ctx, id)
}

func (s *Store) UpdateModel(ctx context.Context, id int64, patch *ModelChannel, rawAPIKey *string) (*ModelChannel, error) {
	existing, err := s.GetModelByID(ctx, id)
	if err != nil {
		return nil, errors.New("模型配置不存在")
	}
	if v := strings.TrimSpace(patch.Alias); v != "" {
		existing.Alias = v
	}
	if v := strings.TrimSpace(patch.DisplayName); v != "" {
		existing.DisplayName = v
	}
	if v := strings.ToLower(strings.TrimSpace(patch.Provider)); v != "" {
		if v != "openai" && v != "gemini" && v != "doubao" && v != "comfyui" {
			return nil, errors.New("不支持的协议类型")
		}
		existing.Provider = v
	}
	if patch.BaseURL != "" {
		existing.BaseURL = strings.TrimRight(strings.TrimSpace(patch.BaseURL), "/")
	}
	if v := strings.TrimSpace(patch.ModelName); v != "" {
		existing.ModelName = v
	}
	existing.Enabled = patch.Enabled
	existing.SortOrder = patch.SortOrder
	if rawAPIKey != nil && strings.TrimSpace(*rawAPIKey) != "" {
		enc, encErr := EncryptString(s.secret, strings.TrimSpace(*rawAPIKey))
		if encErr != nil {
			return nil, encErr
		}
		existing.APIKeyEnc = enc
	}
	if patch.IsDefault {
		_, _ = s.db.ExecContext(ctx, `UPDATE model_channels SET is_default = 0`)
		existing.IsDefault = true
	} else {
		existing.IsDefault = patch.IsDefault
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(ctx,
		`UPDATE model_channels SET alias=?, display_name=?, provider=?, base_url=?, api_key_enc=?, model_name=?, enabled=?, is_default=?, sort_order=?, updated_at=? WHERE id=?`,
		existing.Alias, existing.DisplayName, existing.Provider, existing.BaseURL, existing.APIKeyEnc, existing.ModelName,
		boolToInt(existing.Enabled), boolToInt(existing.IsDefault), existing.SortOrder, now, id,
	)
	if err != nil {
		return nil, err
	}
	return s.GetModelByID(ctx, id)
}

func (s *Store) SetDefaultModel(ctx context.Context, id int64) error {
	if _, err := s.GetModelByID(ctx, id); err != nil {
		return errors.New("模型配置不存在")
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE model_channels SET is_default = 0`)
	_, err := s.db.ExecContext(ctx, `UPDATE model_channels SET is_default = 1, enabled = 1 WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteModel(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM model_channels WHERE id = ?`, id)
	return err
}

func (s *Store) ListModels(ctx context.Context) ([]ModelChannel, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, alias, display_name, provider, base_url, api_key_enc, model_name, enabled, is_default, sort_order, updated_at
		 FROM model_channels ORDER BY is_default DESC, sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ModelChannel
	for rows.Next() {
		m, err := s.scanModelRow(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *m)
	}
	return list, nil
}

func (s *Store) ListPublicModels(ctx context.Context) ([]PublicModel, error) {
	models, err := s.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	var out []PublicModel
	for _, m := range models {
		if !m.Enabled {
			continue
		}
		out = append(out, PublicModel{
			Alias:       m.Alias,
			DisplayName: m.DisplayName,
			Provider:    m.Provider,
			IsDefault:   m.IsDefault,
		})
	}
	return out, nil
}

func (s *Store) GetModelByID(ctx context.Context, id int64) (*ModelChannel, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, alias, display_name, provider, base_url, api_key_enc, model_name, enabled, is_default, sort_order, updated_at
		 FROM model_channels WHERE id = ?`, id)
	return s.scanModel(row)
}

func (s *Store) GetEnabledModelByAlias(ctx context.Context, alias string) (*ModelChannel, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return s.GetDefaultModel(ctx)
	}
	row := s.db.QueryRowContext(ctx,
		`SELECT id, alias, display_name, provider, base_url, api_key_enc, model_name, enabled, is_default, sort_order, updated_at
		 FROM model_channels WHERE alias = ? AND enabled = 1`, alias)
	m, err := s.scanModel(row)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Store) GetDefaultModel(ctx context.Context) (*ModelChannel, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, alias, display_name, provider, base_url, api_key_enc, model_name, enabled, is_default, sort_order, updated_at
		 FROM model_channels WHERE enabled = 1 ORDER BY is_default DESC, sort_order ASC, id ASC LIMIT 1`)
	return s.scanModel(row)
}

func (s *Store) DecryptModelAPIKey(m *ModelChannel) (string, error) {
	if m == nil || m.APIKeyEnc == "" {
		return "", nil
	}
	return DecryptString(s.secret, m.APIKeyEnc)
}

func (s *Store) scanModel(row *sql.Row) (*ModelChannel, error) {
	var m ModelChannel
	var enabled, isDefault int
	if err := row.Scan(&m.ID, &m.Alias, &m.DisplayName, &m.Provider, &m.BaseURL, &m.APIKeyEnc, &m.ModelName, &enabled, &isDefault, &m.SortOrder, &m.UpdatedAt); err != nil {
		return nil, err
	}
	m.Enabled = enabled != 0
	m.IsDefault = isDefault != 0
	if plain, err := DecryptString(s.secret, m.APIKeyEnc); err == nil && plain != "" {
		m.HasAPIKey = true
		m.APIKeyMask = MaskAPIKey(plain)
	}
	return &m, nil
}

func (s *Store) scanModelRow(rows *sql.Rows) (*ModelChannel, error) {
	var m ModelChannel
	var enabled, isDefault int
	if err := rows.Scan(&m.ID, &m.Alias, &m.DisplayName, &m.Provider, &m.BaseURL, &m.APIKeyEnc, &m.ModelName, &enabled, &isDefault, &m.SortOrder, &m.UpdatedAt); err != nil {
		return nil, err
	}
	m.Enabled = enabled != 0
	m.IsDefault = isDefault != 0
	if plain, err := DecryptString(s.secret, m.APIKeyEnc); err == nil && plain != "" {
		m.HasAPIKey = true
		m.APIKeyMask = MaskAPIKey(plain)
	}
	return &m, nil
}

// ===== 系统设置 =====

func (s *Store) GetSettings(ctx context.Context) (*SystemSettings, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM system_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kv := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err == nil {
			kv[k] = v
		}
	}
	quota, err := strconv.Atoi(kv["default_daily_quota"])
	if err != nil {
		quota = -1
	}
	siteTitle := strings.TrimSpace(kv["site_title"])
	if siteTitle == "" {
		siteTitle = "LookStudio · 穿搭工坊"
	}
	siteSubtitle := strings.TrimSpace(kv["site_subtitle"])
	if siteSubtitle == "" {
		siteSubtitle = "精选穿搭图库与 AI 高保真虚拟试衣间"
	}
	return &SystemSettings{
		AllowRegister:       kv["allow_register"] == "true",
		DefaultDailyQuota:   quota,
		TryonPromptOverride: kv["tryon_prompt_override"],
		SiteNotice:          kv["site_notice"],
		SiteTitle:           siteTitle,
		SiteSubtitle:        siteSubtitle,
		HiddenCategories:    parseJSONStringSlice(kv["hidden_categories"]),
		HiddenDatabases:     parseJSONStringSlice(kv["hidden_databases"]),
	}, nil
}

func (s *Store) UpdateSettings(ctx context.Context, cfg *SystemSettings) (*SystemSettings, error) {
	updates := map[string]string{
		"allow_register":        strconv.FormatBool(cfg.AllowRegister),
		"default_daily_quota":   strconv.Itoa(cfg.DefaultDailyQuota),
		"tryon_prompt_override": strings.TrimSpace(cfg.TryonPromptOverride),
		"site_notice":           strings.TrimSpace(cfg.SiteNotice),
		"site_title":            strings.TrimSpace(cfg.SiteTitle),
		"site_subtitle":         strings.TrimSpace(cfg.SiteSubtitle),
		"hidden_categories":     marshalJSONStringSlice(cfg.HiddenCategories),
		"hidden_databases":      marshalJSONStringSlice(cfg.HiddenDatabases),
	}
	for k, v := range updates {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO system_settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return nil, err
		}
	}
	return s.GetSettings(ctx)
}

// ===== 调用日志与配额统计 =====

func (s *Store) RecordUsage(ctx context.Context, userID int64, username, modelAlias, modelName, status string, durationMs int64, errSummary string) {
	s.RecordUsageWithImage(ctx, userID, username, modelAlias, modelName, "", "", status, durationMs, errSummary, "")
}

func (s *Store) CountTodayUsage(ctx context.Context, userID int64) int {
	dayPrefix := time.Now().UTC().Format("2006-01-02") + "%"
	var n int
	_ = s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM usage_logs WHERE user_id = ? AND status = 'success' AND created_at LIKE ?`,
		userID, dayPrefix,
	).Scan(&n)
	return n
}

func (s *Store) CountTotalUsage(ctx context.Context, userID int64) int {
	var n int
	_ = s.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM usage_logs WHERE user_id = ? AND status = 'success'`,
		userID,
	).Scan(&n)
	return n
}

func (s *Store) ListUsageLogs(ctx context.Context, limit int) ([]UsageLog, error) {
	return s.ListUsageLogsFiltered(ctx, 0, "", false, limit)
}

func (s *Store) GetDashboardStats(ctx context.Context) (*DashboardStats, error) {
	dayPrefix := time.Now().UTC().Format("2006-01-02") + "%"
	st := &DashboardStats{}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&st.TotalUsers)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE status = 'active'`).Scan(&st.ActiveUsers)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM model_channels WHERE enabled = 1`).Scan(&st.EnabledModels)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM usage_logs WHERE created_at LIKE ?`, dayPrefix).Scan(&st.TodayRequests)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM usage_logs WHERE status = 'success' AND created_at LIKE ?`, dayPrefix).Scan(&st.TodaySuccess)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM usage_logs`).Scan(&st.TotalRequests)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM usage_logs WHERE status = 'success'`).Scan(&st.TotalSuccess)
	return st, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
