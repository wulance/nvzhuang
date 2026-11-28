package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"backend/internal/security"
	"backend/internal/store"
)

const CtxAuthUser = "auth_user"

func ExtractBearerToken(r *ghttp.Request) string {
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return ""
}

func GetAuthUser(ctx context.Context) *store.User {
	if ctx == nil {
		return nil
	}
	if u, ok := ctx.Value(CtxAuthUser).(*store.User); ok {
		return u
	}
	return nil
}

func attachAuthUser(r *ghttp.Request, u *store.User) {
	principalID := fmt.Sprintf("user:%d", u.ID)
	r.SetCtxVar(CtxAuthUser, u)
	r.SetCtxVar(CtxPrincipalID, principalID)
	ctx := context.WithValue(r.Context(), CtxAuthUser, u)
	ctx = context.WithValue(ctx, CtxPrincipalID, principalID)
	r.SetCtx(ctx)
}

func RequireLogin(r *ghttp.Request) {
	if r.Method == http.MethodOptions {
		r.Middleware.Next()
		return
	}
	st := store.Global()
	if st == nil {
		WriteAPIError(r, security.ErrAuthRequired)
		return
	}
	tok := ExtractBearerToken(r)
	if tok == "" {
		WriteAPIError(r, security.ErrAuthRequired)
		return
	}
	u, err := st.ValidateToken(r.Context(), tok)
	if err != nil {
		WriteAPIError(r, security.ErrAuthInvalid)
		return
	}
	attachAuthUser(r, u)
	r.Middleware.Next()
}

func RequireAdmin(r *ghttp.Request) {
	if r.Method == http.MethodOptions {
		r.Middleware.Next()
		return
	}
	st := store.Global()
	if st == nil {
		WriteAPIError(r, security.ErrAuthRequired)
		return
	}
	tok := ExtractBearerToken(r)
	if tok == "" {
		WriteAPIError(r, security.ErrAuthRequired)
		return
	}
	u, err := st.ValidateToken(r.Context(), tok)
	if err != nil {
		WriteAPIError(r, security.ErrAuthInvalid)
		return
	}
	if u.Role != store.RoleAdmin {
		WriteAPIError(r, security.NewAPIError(403, 40302, "ADMIN_REQUIRED", "仅管理员可访问此接口"))
		return
	}
	attachAuthUser(r, u)
	r.Middleware.Next()
}
