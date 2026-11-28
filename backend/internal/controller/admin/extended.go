package admin

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/imagevalidate"
	"backend/internal/logic/tryon"
	"backend/internal/middleware"
	"backend/internal/store"
)

func (c *Controller) registerExtendedRoutes(v1 *ghttp.RouterGroup) {
	// 公开轻量访客行为上报（支持匿名与携带 JWT）
	v1.POST("/track", c.TrackEvent)
	// 公开自定义服装图片访问
	v1.GET("/media/garments/:file", c.ServeGarmentMedia)
	// 受保护的生成结果图与常用人像媒体访问（支持 Bearer Header 或 ?token=）
	v1.GET("/media/generations/:file", c.ServeGenerationMedia)
	v1.GET("/media/portraits/:file", c.ServePortraitMedia)

	// 登录用户专属接口：云端历史、我的常用人像、多轮微调
	v1.Group("/user", func(ug *ghttp.RouterGroup) {
		ug.Middleware(middleware.RequireLogin)
		ug.GET("/history", c.UserHistory)
		ug.DELETE("/history/:id", c.DeleteUserHistory)
		ug.GET("/portraits", c.ListMyPortraits)
		ug.POST("/portraits", c.CreateMyPortrait)
		ug.DELETE("/portraits/:id", c.DeleteMyPortrait)
	})

	// 登录用户多轮微调接口
	v1.Group("/tryon", func(tg *ghttp.RouterGroup) {
		tg.Middleware(middleware.RequireLogin)
		tg.POST("/refine", c.RefineTryon)
	})
}

func (c *Controller) registerAdminExtendedRoutes(adm *ghttp.RouterGroup) {
	adm.GET("/analytics", c.AdminGetAnalytics)
	adm.DELETE("/analytics", c.AdminClearAnalytics)
	adm.DELETE("/logs/:id", c.AdminDeleteLog)
	adm.GET("/portraits", c.AdminListPortraits)
	adm.DELETE("/portraits/:id", c.AdminDeletePortrait)
	adm.GET("/garments", c.AdminListGarments)
	adm.POST("/garments", c.AdminCreateGarment)
	adm.DELETE("/garments/:id", c.AdminDeleteGarment)
}

func resolveMediaUser(r *ghttp.Request) *store.User {
	st := store.Global()
	if st == nil {
		return nil
	}
	tok := middleware.ExtractBearerToken(r)
	if tok == "" {
		tok = strings.TrimSpace(r.GetQuery("token").String())
	}
	if tok == "" {
		return nil
	}
	u, err := st.ValidateToken(r.Context(), tok)
	if err != nil {
		return nil
	}
	return u
}

func (c *Controller) ServeGarmentMedia(r *ghttp.Request) {
	st := store.Global()
	if st == nil {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	raw, mime, err := st.ReadMediaFile("garments", r.Get("file").String())
	if err != nil {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	r.Response.Header().Set("Content-Type", mime)
	r.Response.Header().Set("Cache-Control", "public, max-age=86400")
	r.Response.Write(raw)
}

func (c *Controller) ServeGenerationMedia(r *ghttp.Request) {
	st := store.Global()
	u := resolveMediaUser(r)
	if st == nil || u == nil {
		r.Response.WriteStatus(http.StatusUnauthorized)
		return
	}
	fname := r.Get("file").String()
	if !st.CanAccessGenerationFile(r.Context(), fname, u.ID, u.Role == store.RoleAdmin) {
		r.Response.WriteStatus(http.StatusForbidden)
		return
	}
	raw, mime, err := st.ReadMediaFile("generations", fname)
	if err != nil {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	r.Response.Header().Set("Content-Type", mime)
	r.Response.Header().Set("Cache-Control", "private, max-age=3600")
	r.Response.Write(raw)
}

func (c *Controller) ServePortraitMedia(r *ghttp.Request) {
	st := store.Global()
	u := resolveMediaUser(r)
	if st == nil || u == nil {
		r.Response.WriteStatus(http.StatusUnauthorized)
		return
	}
	fname := r.Get("file").String()
	if !st.CanAccessPortraitFile(r.Context(), fname, u.ID, u.Role == store.RoleAdmin) {
		r.Response.WriteStatus(http.StatusForbidden)
		return
	}
	raw, mime, err := st.ReadMediaFile("portraits", fname)
	if err != nil {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	r.Response.Header().Set("Content-Type", mime)
	r.Response.Header().Set("Cache-Control", "private, max-age=3600")
	r.Response.Write(raw)
}

// ===== 普通用户：云端生成记录 =====

func (c *Controller) UserHistory(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	limit := r.GetQuery("limit", 60).Int()
	logs, err := store.Global().ListUsageLogsFiltered(r.Context(), u.ID, "", true, limit)
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if logs == nil {
		logs = []store.UsageLog{}
	}
	writeOK(r, logs)
}

func (c *Controller) DeleteUserHistory(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的记录 ID")
		return
	}
	if err := store.Global().DeleteUsageLog(r.Context(), id, u.ID, u.Role == store.RoleAdmin); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}

// ===== 普通用户：我的常用人像（不限数量）=====

func (c *Controller) ListMyPortraits(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	list, err := store.Global().ListUserPortraits(r.Context(), u.ID, "")
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if list == nil {
		list = []store.UserPortrait{}
	}
	writeOK(r, list)
}

func (c *Controller) CreateMyPortrait(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	var req struct {
		Label string `json:"label"`
		Image string `json:"image"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	limits := imagevalidate.LoadImageLimits(r.Context())
	validated, err := imagevalidate.ValidateImage(req.Image, limits)
	if err != nil {
		writeErr(r, 400, "人像图片无效："+err.Error())
		return
	}
	item, err := store.Global().CreateUserPortrait(r.Context(), u.ID, u.Username, req.Label, validated.MIME, validated.Data)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, item)
}

func (c *Controller) DeleteMyPortrait(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的人像 ID")
		return
	}
	if err := store.Global().DeleteUserPortrait(r.Context(), id, u.ID, u.Role == store.RoleAdmin); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}

// ===== 多轮继续微调 =====

func (c *Controller) RefineTryon(r *ghttp.Request) {
	ctx := r.Context()
	u := middleware.GetAuthUser(ctx)
	var req struct {
		BaseImage   string `json:"base_image"`
		PersonImage string `json:"person_image"`
		Instruction string `json:"instruction"`
		Model       string `json:"model"`
		Size        string `json:"size"`
		Lang        string `json:"lang"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "请求格式错误")
		return
	}
	if strings.TrimSpace(req.Instruction) == "" {
		writeErr(r, 400, "请输入想要修改的具体说明")
		return
	}
	limits := imagevalidate.LoadImageLimits(ctx)
	baseImg, err := imagevalidate.ValidateImage(req.BaseImage, limits)
	if err != nil {
		writeErr(r, 400, "当前结果图无效")
		return
	}
	var personImg *imagevalidate.ValidatedImage
	if strings.TrimSpace(req.PersonImage) != "" {
		if pImg, pErr := imagevalidate.ValidateImage(req.PersonImage, limits); pErr == nil {
			personImg = pImg
		}
	}

	t0 := time.Now()
	imgB64, usedModel, err := tryon.DoRefineWithValidatedImages(ctx, baseImg, personImg, req.Instruction, req.Model, req.Size, req.Lang, nil)
	elapsedMs := time.Since(t0).Milliseconds()
	st := store.Global()
	if err != nil {
		if st != nil && u != nil {
			st.RecordUsageWithImage(ctx, u.ID, u.Username, req.Model, usedModel, "", req.Instruction, "failed", elapsedMs, err.Error(), "")
		}
		writeErr(r, 502, err.Error())
		return
	}
	mime, err := tryon.DetectGeneratedImageMIME(imgB64)
	if err != nil {
		mime = "image/png"
	}
	var savedFile string
	if st != nil && u != nil {
		if rawImg, decErr := base64.StdEncoding.DecodeString(imgB64); decErr == nil && len(rawImg) > 0 {
			savedFile, _ = st.SaveMediaFile("generations", "refine", mime, rawImg)
		}
		st.RecordUsageWithImage(ctx, u.ID, u.Username, req.Model, usedModel, "", req.Instruction, "success", elapsedMs, "", savedFile)
	}
	imageURL := ""
	if savedFile != "" {
		imageURL = "/api/v1/media/generations/" + savedFile
	}
	writeOK(r, g.Map{
		"image":     imgB64,
		"mime":      mime,
		"model":     usedModel,
		"image_url": imageURL,
	})
}

// ===== 管理员：日志删除 / 所有用户常用人像 / 自定义服装 =====

func (c *Controller) AdminDeleteLog(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的记录 ID")
		return
	}
	if err := store.Global().DeleteUsageLog(r.Context(), id, u.ID, true); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}

func (c *Controller) AdminListPortraits(r *ghttp.Request) {
	username := r.GetQuery("username").String()
	list, err := store.Global().ListUserPortraits(r.Context(), 0, username)
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if list == nil {
		list = []store.UserPortrait{}
	}
	writeOK(r, list)
}

func (c *Controller) AdminDeletePortrait(r *ghttp.Request) {
	u := middleware.GetAuthUser(r.Context())
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的人像 ID")
		return
	}
	if err := store.Global().DeleteUserPortrait(r.Context(), id, u.ID, true); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}

func (c *Controller) AdminListGarments(r *ghttp.Request) {
	list, err := store.Global().ListCustomGarments(r.Context())
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	if list == nil {
		list = []store.CustomGarment{}
	}
	writeOK(r, list)
}

func (c *Controller) AdminCreateGarment(r *ghttp.Request) {
	var req struct {
		Title    string `json:"title"`
		Category string `json:"category"`
		Keywords string `json:"keywords"`
		Image    string `json:"image"`
	}
	if err := r.Parse(&req); err != nil {
		writeErr(r, 400, "参数格式错误")
		return
	}
	limits := imagevalidate.LoadImageLimits(r.Context())
	validated, err := imagevalidate.ValidateImage(req.Image, limits)
	if err != nil {
		writeErr(r, 400, "服装图片无效："+err.Error())
		return
	}
	item, err := store.Global().CreateCustomGarment(r.Context(), req.Title, req.Category, req.Keywords, validated.MIME, validated.Data)
	if err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, item)
}

func (c *Controller) AdminDeleteGarment(r *ghttp.Request) {
	id, err := strconv.ParseInt(r.Get("id").String(), 10, 64)
	if err != nil || id <= 0 {
		writeErr(r, 400, "无效的服装 ID")
		return
	}
	if err := store.Global().DeleteCustomGarment(r.Context(), id); err != nil {
		writeErr(r, 400, err.Error())
		return
	}
	writeOK(r, g.Map{"deleted": true})
}
