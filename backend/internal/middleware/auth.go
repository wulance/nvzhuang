package middleware

import (
	"context"
	"net/http"

	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/security"
	"backend/internal/store"
)

type AuthMiddleware struct {
	tokenStore *security.TokenStore
}

func NewAuthMiddleware(store *security.TokenStore) *AuthMiddleware {
	return &AuthMiddleware{tokenStore: store}
}

func isProtectedTryonPath(path string) bool {
	return path == "/tryon" || path == "/api/v1/tryon/jobs" || path == "/api/v1/uploads"
}

func (m *AuthMiddleware) Handler(r *ghttp.Request) {
	if r.Method == http.MethodOptions {
		r.Middleware.Next()
		return
	}
	if !isProtectedTryonPath(r.URL.Path) {
		r.Middleware.Next()
		return
	}

	token := ExtractBearerToken(r)

	// 优先校验多用户体系 JWT（当 SQLite 账户库已启用时，试穿与上传必须登录）
	if st := store.Global(); st != nil {
		if token != "" {
			if u, err := st.ValidateToken(r.Context(), token); err == nil {
				attachAuthUser(r, u)
				r.Middleware.Next()
				return
			}
			// 兼容静态 API Key（如自动化脚本）
			if pid, ok := m.tokenStore.ValidateToken(token); ok {
				r.SetCtxVar(CtxPrincipalID, pid)
				ctx := context.WithValue(r.Context(), CtxPrincipalID, pid)
				r.SetCtx(ctx)
				r.Middleware.Next()
				return
			}
			WriteAPIError(r, security.ErrAuthInvalid)
			return
		}
		WriteAPIError(r, security.ErrAuthRequired)
		return
	}

	if m.tokenStore.IsAuthRequired() {
		if token == "" {
			WriteAPIError(r, security.ErrAuthRequired)
			return
		}
		principalID, ok := m.tokenStore.ValidateToken(token)
		if !ok {
			WriteAPIError(r, security.ErrAuthInvalid)
			return
		}
		r.SetCtxVar(CtxPrincipalID, principalID)
		ctx := context.WithValue(r.Context(), CtxPrincipalID, principalID)
		r.SetCtx(ctx)
	} else {
		// 未开启鉴权模式
		principalID := ""
		if token != "" {
			if pid, ok := m.tokenStore.ValidateToken(token); ok {
				principalID = pid
			}
		}
		if principalID == "" {
			// 回退到客户端 IP 作为限流标识
			principalID = "ip:" + r.GetClientIp()
		}
		r.SetCtxVar(CtxPrincipalID, principalID)
		ctx := context.WithValue(r.Context(), CtxPrincipalID, principalID)
		r.SetCtx(ctx)
	}

	r.Middleware.Next()
}
