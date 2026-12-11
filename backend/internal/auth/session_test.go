package auth

import (
	"testing"

	"backend/internal/security"
	"backend/internal/store"
)

func testService(t *testing.T) *Service {
	t.Helper()
	s, err := store.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	svc := NewService(s)
	hash, err := security.HashSitePassword("old-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MetaSet("site_password_hash", hash); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestLoginLockout(t *testing.T) {
	svc := testService(t)
	ip := "203.0.113.9"
	for i := 0; i < 10; i++ {
		svc.RecordLoginFailure(ip)
	}
	if !svc.IsLoginLocked(ip) {
		t.Fatal("IP should be locked after 10 failures")
	}
	if svc.IsLoginLocked("203.0.113.10") {
		t.Fatal("other IP should not be locked")
	}
	svc.ResetLoginFailures(ip)
	if svc.IsLoginLocked(ip) {
		t.Fatal("IP should be unlocked after reset")
	}
}

func TestChangePasswordReencryptsKey(t *testing.T) {
	svc := testService(t)
	if err := svc.SetPersonalKey("sk-personal-key-xyz"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangePassword("old-password-123", "new-password-456"); err != nil {
		t.Fatal(err)
	}
	// 旧密码失效。
	if ok, _ := svc.CheckPassword("old-password-123"); ok {
		t.Fatal("old password still valid after change")
	}
	if ok, _ := svc.CheckPassword("new-password-456"); !ok {
		t.Fatal("new password not valid after change")
	}
	// 个人 Key 在新密码下仍能解密出原文。
	plain, set, err := svc.GetPersonalKey()
	if err != nil || !set || plain != "sk-personal-key-xyz" {
		t.Fatalf("personal key after password change: plain=%q set=%v err=%v", plain, set, err)
	}
	// 旧密码错误时改密码失败。
	if err := svc.ChangePassword("wrong-old", "another-new-789"); err == nil {
		t.Fatal("change password with wrong current password should fail")
	}
}

func TestSessionCreateValidate(t *testing.T) {
	svc := testService(t)
	sess, err := svc.CreateSession("ua-test")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.ValidateSession(sess.ID)
	if err != nil || got == nil {
		t.Fatalf("validate: %v %v", got, err)
	}
	if err := svc.DeleteSession(sess.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.ValidateSession(sess.ID); got != nil {
		t.Fatal("deleted session still valid")
	}
}

func TestServerModelConfigComfyUIBypassesClientConfig(t *testing.T) {
	svc := testService(t)
	cfg, err := svc.Store().GetUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	// 个人配置启用 + provider=comfyui + 未设 Key：应返回“无个人配置”，
	// 让调用方走别名路径（ComfyUI 本地生成），而不是报“未设置 API Key”。
	cfg.UseCustom = true
	cfg.Provider = "comfyui"
	cfg.BaseURL = "http://127.0.0.1:8188"
	cfg.ModelName = "qwen-image-edit-2511"
	if err := svc.Store().PutUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	sc, useCustom, err := svc.ServerModelConfig()
	if err != nil {
		t.Fatalf("comfyui ServerModelConfig should not error: %v", err)
	}
	if useCustom || sc != nil {
		t.Fatalf("comfyui must bypass client_config: useCustom=%v sc=%v", useCustom, sc)
	}

	// 对照：gemini 未设 Key 时仍应报错（缺 Key 无法生成）。
	cfg.Provider = "gemini"
	cfg.BaseURL = "https://generativelanguage.googleapis.com/v1beta"
	cfg.ModelName = "gemini-3.1-flash-image"
	if err := svc.Store().PutUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ServerModelConfig(); err == nil {
		t.Fatal("gemini without API key should error")
	}
}
