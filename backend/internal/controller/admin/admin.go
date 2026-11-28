package admin

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/middleware"
	"backend/internal/store"
)

type Controller struct{}

func New() *Controller { return &Controller{} }

func (c *Controller) RegisterRoutes(group *ghttp.RouterGroup) {
	// 公开认证与公开模型列表
	group.Group("/api/v1", func(v1 *ghttp.RouterGroup) {
		v1.POST("/auth/login", c.Login)
		v1.POST("/auth/register", c.Register)
		v1.GET("/models/public", c.PublicModels)

		v1.Group("/auth", func(authGroup *ghttp.RouterGroup) {
			authGroup.Middleware(middleware.RequireLogin)
			authGroup.GET("/me", c.Me)
			authGroup.POST("/password", c.ChangePassword)
		})

		// 管理员后台接口（严格 RBAC）
		v1.Group("/admin", func(adm *ghttp.RouterGroup) {
			adm.Middleware(middleware.RequireAdmin)

			adm.GET("/models", c.ListModels)
			adm.POST("/models", c.CreateModel)
			adm.PUT("/models/:id", c.UpdateModel)
			adm.DELETE("/models/:id", c.DeleteModel)
			adm.POST("/models/:id/default", c.SetDefaultModel)
			adm.POST("/models/:id/test", c.TestModel)

			adm.GET("/users", c.ListUsers)
			adm.POST("/users", c.CreateUser)
			adm.PUT("/users/:id", c.UpdateUser)
			adm.DELETE("/users/:id", c.DeleteUser)

			adm.GET("/settings", c.GetSettings)
			adm.PUT("/settings", c.UpdateSettings)
			adm.GET("/stats", c.GetStats)
			adm.GET("/logs", c.ListLogs)
			c.registerAdminExtendedRoutes(adm)
		})
		c.registerExtendedRoutes(v1)
	})
}

func writeOK(r *ghttp.Request, data interface{}) {
	r.Response.WriteJson(g.Map{
		"code":       0,
		"message":    "ok",
		"data":       data,
		"request_id": middleware.GetRequestID(r),
	})
}

func writeErr(r *ghttp.Request, status int, msg string) {
	r.Response.WriteHeader(status)
	r.Response.WriteJson(g.Map{
		"code":       status,
		"message":    msg,
		"request_id": middleware.GetRequestID(r),
	})
}

func (c *Controller) Login(r *ghttp.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "请求格式错误")
		return
	}
	st := store.Global()
	if st == nil {
		writeErr(r, 503, "账户服务未初始化")
		return
	}
	u, err := st.AuthenticateUser(r.Context(), req.Username, req.Password)
	if err != nil {
		writeErr(r, 401, err.Error())
		return
	}
	token, err := st.IssueToken(u)
	if err != nil {
		writeErr(r, 500, "签发令牌失败")
		return
	}
	writeOK(r, g.Map{
		"token": token,
		"user":  u,
	})
}

func (c *Controller) Register(r *ghttp.Request) {
	st := store.Global()
	if st == nil {
		writeErr(r, 503, "账户服务未初始化")
		return
	}
	settings, err := st.GetSettings(r.Context())
	if err != nil || !settings.AllowRegister {
		writeErr(r, 403, "当前未开放自助注册，请联系管理员创建账号")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "请求格式错误")
		return
	}
	u, err := st.CreateUser(r.Context(), req.Username, req.Password, store.RoleUser, settings.DefaultDailyQuota)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	token, err := st.IssueToken(u)
	if err != nil {
		writeErr(r, 500, "签发令牌失败")
		return
	}
	writeOK(r, g.Map{
		"token": token,
		"user":  u,
	})
}

func (c *Controller) Me(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	if u == nil {
		writeErr(r, 401, "未登录")
		return
	}
	writeOK(r, u)
}

func (c *Controller) ChangePassword(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	if u == nil {
		writeErr(r, 401, "未登录")
		return
	}
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "请求格式错误")
		return
	}
	st := store.Global()
	if err := st.ChangeOwnPassword(r.Context(), u.ID, req.OldPassword, req.NewPassword); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	updated, err := st.GetUserByID(r.Context(), u.ID)
	if err != nil {
		writeOK(r, g.Map{"changed": true})
		return
	}
	newToken, _ := st.IssueToken(updated)
	writeOK(r, g.Map{
		"changed": true,
		"token":   newToken,
		"user":    updated,
	})
}

func (c *Controller) PublicModels(r *ghttp.Request) {
	st := store.Global()
	if st == nil {
		writeOK(r, g.Map{"models": []store.PublicModel{}, "allow_register": false, "site_notice": ""})
		return
	}
	models, err := st.ListPublicModels(r.Context())
	if err != nil {
		writeErr(r, 500, "读取可用模型失败")
		return
	}
	if models == nil {
		models = []store.PublicModel{}
	}
	settings, _ := st.GetSettings(r.Context())
	allowReg := false
	notice := ""
	siteTitle := "LookStudio · 穿搭工坊"
	siteSubtitle := "精选穿搭图库与 AI 高保真虚拟试衣间"
	hiddenCats := []string{}
	hiddenDbs := []string{}
	if settings != nil {
		allowReg = settings.AllowRegister
		notice = settings.SiteNotice
		if settings.SiteTitle != "" {
			siteTitle = settings.SiteTitle
		}
		if settings.SiteSubtitle != "" {
			siteSubtitle = settings.SiteSubtitle
		}
		if settings.HiddenCategories != nil {
			hiddenCats = settings.HiddenCategories
		}
		if settings.HiddenDatabases != nil {
			hiddenDbs = settings.HiddenDatabases
		}
	}
	customGarments, _ := st.ListCustomGarments(r.Context())
	if customGarments == nil {
		customGarments = []store.CustomGarment{}
	}
	writeOK(r, g.Map{
		"models":            models,
		"allow_register":    allowReg,
		"site_notice":       notice,
		"site_title":        siteTitle,
		"site_subtitle":     siteSubtitle,
		"hidden_categories": hiddenCats,
		"hidden_databases":  hiddenDbs,
		"custom_garments":   customGarments,
	})
}

// ===== 管理员：模型渠道 =====

func (c *Controller) ListModels(r *ghttp.Request) {
	list, err := store.Global().ListModels(r.Context())
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if list == nil {
		list = []store.ModelChannel{}
	}
	writeOK(r, list)
}

func (c *Controller) CreateModel(r *ghttp.Request) {
	var req struct {
		Alias       string `json:"alias"`
		DisplayName string `json:"display_name"`
		Provider    string `json:"provider"`
		BaseURL     string `json:"base_url"`
		APIKey      string `json:"api_key"`
		ModelName   string `json:"model_name"`
		Enabled     *bool  `json:"enabled"`
		IsDefault   bool   `json:"is_default"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	m, err := store.Global().CreateModel(r.Context(), &store.ModelChannel{
		Alias:       req.Alias,
		DisplayName: req.DisplayName,
		Provider:    req.Provider,
		BaseURL:     req.BaseURL,
		ModelName:   req.ModelName,
		Enabled:     enabled,
		IsDefault:   req.IsDefault,
		SortOrder:   req.SortOrder,
	}, req.APIKey)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, m)
}

func (c *Controller) UpdateModel(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的模型 ID")
		return
	}
	var req struct {
		Alias       string  `json:"alias"`
		DisplayName string  `json:"display_name"`
		Provider    string  `json:"provider"`
		BaseURL     string  `json:"base_url"`
		APIKey      *string `json:"api_key"`
		ModelName   string  `json:"model_name"`
		Enabled     bool    `json:"enabled"`
		IsDefault   bool    `json:"is_default"`
		SortOrder   int     `json:"sort_order"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	m, err := store.Global().UpdateModel(r.Context(), id, &store.ModelChannel{
		Alias:       req.Alias,
		DisplayName: req.DisplayName,
		Provider:    req.Provider,
		BaseURL:     req.BaseURL,
		ModelName:   req.ModelName,
		Enabled:     req.Enabled,
		IsDefault:   req.IsDefault,
		SortOrder:   req.SortOrder,
	}, req.APIKey)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, m)
}

func (c *Controller) SetDefaultModel(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的模型 ID")
		return
	}
	if err := store.Global().SetDefaultModel(r.Context(), id); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"default_id": id})
}

func (c *Controller) DeleteModel(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的模型 ID")
		return
	}
	if err := store.Global().DeleteModel(r.Context(), id); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}

func (c *Controller) TestModel(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的模型 ID")
		return
	}
	st := store.Global()
	m, err := st.GetModelByID(r.Context(), id)
	if err != nil {
		writeErr(r, 404, "模型配置不存在")
		return
	}
	apiKey, _ := st.DecryptModelAPIKey(m)
	base := strings.TrimRight(m.BaseURL, "/")
	if base == "" {
		writeErr(r, 400, "Base URL 为空")
		return
	}
	probeURL := base + "/models"
	if m.Provider == "comfyui" {
		probeURL = base + "/system_stats"
	} else if m.Provider == "gemini" {
		probeURL = base + "/models?key=" + apiKey
	}

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, probeURL, nil)
	if err != nil {
		writeErr(r, 400, "无法构造探测请求")
		return
	}
	if m.Provider != "comfyui" && m.Provider != "gemini" && apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	t0 := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(t0).Milliseconds()
	if err != nil {
		writeOK(r, g.Map{
			"reachable":  false,
			"latency_ms": latency,
			"message":    "连接失败，请检查 Base URL 与网络连通性",
		})
		return
	}
	defer resp.Body.Close()
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	msg := fmt.Sprintf("HTTP %d（耗时 %dms）", resp.StatusCode, latency)
	if ok {
		msg = fmt.Sprintf("连接成功 · HTTP %d（耗时 %dms）", resp.StatusCode, latency)
	}
	writeOK(r, g.Map{
		"reachable":  ok,
		"status":     resp.StatusCode,
		"latency_ms": latency,
		"message":    msg,
	})
}

// ===== 管理员：用户管理 =====

func (c *Controller) ListUsers(r *ghttp.Request) {
	list, err := store.Global().ListUsers(r.Context())
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if list == nil {
		list = []store.User{}
	}
	writeOK(r, list)
}

func (c *Controller) CreateUser(r *ghttp.Request) {
	var req struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		Role       string `json:"role"`
		DailyQuota *int   `json:"daily_quota"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	quota := -1
	if req.DailyQuota != nil {
		quota = *req.DailyQuota
	}
	u, err := store.Global().CreateUser(r.Context(), req.Username, req.Password, req.Role, quota)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, u)
}

func (c *Controller) UpdateUser(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的用户 ID")
		return
	}
	var req struct {
		Role        string `json:"role"`
		Status      string `json:"status"`
		DailyQuota  *int   `json:"daily_quota"`
		NewPassword string `json:"new_password"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	u, err := store.Global().UpdateUser(r.Context(), id, req.Role, req.Status, req.DailyQuota, req.NewPassword)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, u)
}

func (c *Controller) DeleteUser(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的用户 ID")
		return
	}
	me := middleware.GetAuthUser(r.Context())
	if me != nil && me.ID == id {
		writeErr(r, 400, "不能删除当前登录的管理员账号")
		return
	}
	if err := store.Global().DeleteUser(r.Context(), id); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}

// ===== 管理员：系统设置 & 统计日志 =====

func (c *Controller) GetSettings(r *ghttp.Request) {
	cfg, err := store.Global().GetSettings(r.Context())
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	writeOK(r, cfg)
}

func (c *Controller) UpdateSettings(r *ghttp.Request) {
	var req store.SystemSettings
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	updated, err := store.Global().UpdateSettings(r.Context(), &req)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, updated)
}

func (c *Controller) GetStats(r *ghttp.Request) {
	st, err := store.Global().GetDashboardStats(r.Context())
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	writeOK(r, st)
}

func (c *Controller) ListLogs(r *ghttp.Request) {
	limit := r.GetQuery("limit", 100).Int()
	username := r.GetQuery("username").String()
	onlyImages := r.GetQuery("only_images").Bool()
	logs, err := store.Global().ListUsageLogsFiltered(r.Context(), 0, username, onlyImages, limit)
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if logs == nil {
		logs = []store.UsageLog{}
	}
	writeOK(r, logs)
}
