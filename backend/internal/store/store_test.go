package store

import (
	"context"
	"os"
	"testing"
)

func TestStoreAuthModelsAndQuota(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	os.Setenv("NVZHUANG_ADMIN_USERNAME", "admin")
	os.Setenv("NVZHUANG_ADMIN_PASSWORD", "AdminPass123!")
	defer os.Unsetenv("NVZHUANG_ADMIN_USERNAME")
	defer os.Unsetenv("NVZHUANG_ADMIN_PASSWORD")

	s, err := Open(ctx, tmpDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer s.Close()

	// 1. 管理员登录与 Token 校验
	admin, err := s.AuthenticateUser(ctx, "admin", "AdminPass123!")
	if err != nil || admin.Role != RoleAdmin {
		t.Fatalf("admin auth failed: user=%+v err=%v", admin, err)
	}
	tok, err := s.IssueToken(admin)
	if err != nil {
		t.Fatalf("IssueToken failed: %v", err)
	}
	verified, err := s.ValidateToken(ctx, tok)
	if err != nil || verified.ID != admin.ID {
		t.Fatalf("ValidateToken failed: %v", err)
	}

	// 2. 创建普通用户并验证改密后旧 Token 失效
	u, err := s.CreateUser(ctx, "alice", "Secret123", RoleUser, 5)
	if err != nil || u.Role != RoleUser || u.DailyQuota != 5 {
		t.Fatalf("CreateUser failed: %+v err=%v", u, err)
	}
	uTok, _ := s.IssueToken(u)
	if err := s.ChangeOwnPassword(ctx, u.ID, "Secret123", "NewSecret456"); err != nil {
		t.Fatalf("ChangeOwnPassword failed: %v", err)
	}
	if _, err := s.ValidateToken(ctx, uTok); err == nil {
		t.Fatal("old token must be invalidated after password change")
	}

	// 3. 模型渠道加密存储与公开投影脱敏
	m, err := s.CreateModel(ctx, &ModelChannel{
		Alias:       "gpt-26",
		DisplayName: "GPT Image 2.6",
		Provider:    "openai",
		BaseURL:     "https://api.example.com/v1",
		ModelName:   "gpt-image-2.6",
		Enabled:     true,
		IsDefault:   true,
	}, "sk-test-1234567890abcdef")
	if err != nil {
		t.Fatalf("CreateModel failed: %v", err)
	}
	if !m.HasAPIKey || m.APIKeyMask != "sk-t****cdef" {
		t.Fatalf("unexpected mask: %+v", m)
	}
	plain, err := s.DecryptModelAPIKey(m)
	if err != nil || plain != "sk-test-1234567890abcdef" {
		t.Fatalf("DecryptModelAPIKey mismatch: %q err=%v", plain, err)
	}
	pub, err := s.ListPublicModels(ctx)
	if err != nil || len(pub) != 1 || pub[0].Alias != "gpt-26" {
		t.Fatalf("ListPublicModels failed: %+v err=%v", pub, err)
	}

	// 4. 调用记录与今日配额统计
	s.RecordUsage(ctx, u.ID, u.Username, "gpt-26", "gpt-image-2.6", "success", 1200, "")
	if got := s.CountTodayUsage(ctx, u.ID); got != 1 {
		t.Fatalf("expected today usage 1, got %d", got)
	}
	// 5. ListUsers 在 SQLite 单连接模式下不能死锁
	allUsers, err := s.ListUsers(ctx)
	if err != nil || len(allUsers) != 2 {
		t.Fatalf("ListUsers failed: len=%d err=%v", len(allUsers), err)
	}
}
