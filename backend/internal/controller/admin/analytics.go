package admin

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/store"
)

func clipStr(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

func extractClientIP(r *ghttp.Request) string {
	for _, h := range []string{"CF-Connecting-IP", "X-Forwarded-For", "X-Real-IP"} {
		val := strings.TrimSpace(r.Header.Get(h))
		if val != "" {
			if idx := strings.IndexByte(val, ','); idx > 0 {
				val = strings.TrimSpace(val[:idx])
			}
			if val != "" {
				return clipStr(val, 64)
			}
		}
	}
	return clipStr(r.GetClientIp(), 64)
}

var androidModelRe = regexp.MustCompile(`Android[^;]*;\s*([^;)]+?)(?:\s+Build/|;|\))`)

func parseUserAgent(ua string) (deviceType, deviceModel, osName, browser string) {
	lower := strings.ToLower(ua)
	deviceType = "desktop"
	deviceModel = "PC"
	osName = "Other"
	browser = "Other"

	switch {
	case strings.Contains(lower, "iphone"):
		deviceType, deviceModel, osName = "mobile", "iPhone", "iOS"
	case strings.Contains(lower, "ipad"):
		deviceType, deviceModel, osName = "tablet", "iPad", "iPadOS"
	case strings.Contains(lower, "android"):
		deviceType, osName = "mobile", "Android"
		if strings.Contains(lower, "tablet") || (!strings.Contains(lower, "mobile") && strings.Contains(lower, "pad")) {
			deviceType = "tablet"
		}
		if m := androidModelRe.FindStringSubmatch(ua); len(m) > 1 {
			deviceModel = clipStr(m[1], 32)
		} else {
			deviceModel = "Android 手机"
		}
	case strings.Contains(lower, "mac os x") || strings.Contains(lower, "macintosh"):
		deviceModel, osName = "Mac", "macOS"
	case strings.Contains(lower, "windows"):
		deviceModel, osName = "Windows PC", "Windows"
	case strings.Contains(lower, "linux"):
		deviceModel, osName = "Linux PC", "Linux"
	}

	switch {
	case strings.Contains(lower, "micromessenger"):
		browser = "微信内置"
	case strings.Contains(lower, "qq/") || strings.Contains(lower, "mqqbrowser"):
		browser = "QQ 浏览器"
	case strings.Contains(lower, "edg/") || strings.Contains(lower, "edgios") || strings.Contains(lower, "edga"):
		browser = "Edge"
	case strings.Contains(lower, "crios") || (strings.Contains(lower, "chrome/") && !strings.Contains(lower, "edg")):
		browser = "Chrome"
	case strings.Contains(lower, "firefox") || strings.Contains(lower, "fxios"):
		browser = "Firefox"
	case strings.Contains(lower, "safari/") && !strings.Contains(lower, "chrome"):
		browser = "Safari"
	}
	return
}

// TrackEvent 公开埋点上报接口（游客与登录用户均可上报，轻量不阻塞）
func (c *Controller) TrackEvent(r *ghttp.Request) {
	st := store.Global()
	if st == nil {
		writeOK(r, g.Map{"ok": true})
		return
	}
	var req struct {
		VisitorID string `json:"visitor_id"`
		Event     string `json:"event"`
		Target    string `json:"target"`
		Detail    string `json:"detail"`
		Screen    string `json:"screen"`
		PagePath  string `json:"page_path"`
	}
	if err := r.Parse(&req); err != nil || strings.TrimSpace(req.Event) == "" {
		writeOK(r, g.Map{"ok": false})
		return
	}

	var userID int64
	var username string
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		tok := strings.TrimSpace(auth[7:])
		if claims, err := store.VerifyJWT(st.Secret(), tok); err == nil && claims != nil {
			userID = claims.UserID
			username = claims.Username
		}
	}

	ua := clipStr(r.Header.Get("User-Agent"), 320)
	devType, devModel, osName, browser := parseUserAgent(ua)
	ev := store.VisitorEvent{
		VisitorID:   clipStr(req.VisitorID, 48),
		UserID:      userID,
		Username:    clipStr(username, 48),
		IP:          extractClientIP(r),
		DeviceType:  devType,
		DeviceModel: devModel,
		OS:          osName,
		Browser:     browser,
		Screen:      clipStr(req.Screen, 24),
		UserAgent:   ua,
		Event:       clipStr(req.Event, 40),
		Target:      clipStr(req.Target, 80),
		Detail:      clipStr(req.Detail, 200),
		PagePath:    clipStr(req.PagePath, 120),
	}
	_ = st.RecordVisitorEvent(r.Context(), ev)
	writeOK(r, g.Map{"ok": true})
}

// AdminGetAnalytics 管理员查询访问监控统计与点击明细
func (c *Controller) AdminGetAnalytics(r *ghttp.Request) {
	st := store.Global()
	eventFilter := r.GetQuery("event").String()
	keyword := r.GetQuery("q").String()
	limit, _ := strconv.Atoi(r.GetQuery("limit").String())
	if limit <= 0 {
		limit = 150
	}

	summary, err := st.GetAnalyticsSummary(r.Context())
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	events, err := st.ListVisitorEvents(r.Context(), eventFilter, keyword, limit)
	if err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	writeOK(r, g.Map{
		"summary": summary,
		"events":  events,
	})
}

// AdminClearAnalytics 管理员清空访问监控记录
func (c *Controller) AdminClearAnalytics(r *ghttp.Request) {
	if err := store.Global().ClearVisitorEvents(r.Context()); err != nil {
		writeErr(r, 500, err.Error())
		return
	}
	writeOK(r, g.Map{"cleared": true})
}
