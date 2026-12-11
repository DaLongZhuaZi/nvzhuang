package store

import (
	"testing"
	"time"
)

func TestMetaRoundTrip(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if v, err := s.MetaGet("nope"); err != nil || v != "" {
		t.Fatalf("missing key: v=%q err=%v", v, err)
	}
	if err := s.MetaSet("k", "v1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.MetaGet("k"); v != "v1" {
		t.Fatalf("got %q want v1", v)
	}
	if err := s.MetaSet("k", "v2"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.MetaGet("k"); v != "v2" {
		t.Fatalf("got %q want v2", v)
	}
}

func TestUserConfigRoundTrip(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cfg, err := s.GetUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "gemini" {
		t.Fatalf("default model = %q", cfg.Model)
	}
	cfg.Model = "doubao"
	cfg.UseCustom = true
	cfg.ModelName = "doubao-seedream-3-0-t2i-250415"
	if err := s.PutUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUserConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != "doubao" || !got.UseCustom || got.ModelName != "doubao-seedream-3-0-t2i-250415" {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestSessionLifecycle(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	sess, err := s.CreateSession("test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.ID) != 64 {
		t.Fatalf("session id len = %d", len(sess.ID))
	}
	got, err := s.ValidateSession(sess.ID)
	if err != nil || got == nil {
		t.Fatalf("validate: got=%v err=%v", got, err)
	}
	if got.ID != sess.ID {
		t.Fatalf("id mismatch")
	}
	// 过期会话应返回 nil 并被删除。
	_, err = s.db.Exec("UPDATE sessions SET expires_at = ? WHERE id = ?", time.Now().Add(-time.Hour).UnixMilli(), sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err = s.ValidateSession(sess.ID)
	if err != nil || got != nil {
		t.Fatalf("expired session should be nil: got=%v err=%v", got, err)
	}
	// 不存在的 id 返回 nil。
	got, err = s.ValidateSession("deadbeef")
	if err != nil || got != nil {
		t.Fatalf("missing session should be nil: got=%v err=%v", got, err)
	}
	// 登出删除。
	sess2, _ := s.CreateSession("ua")
	if err := s.DeleteSession(sess2.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ValidateSession(sess2.ID); got != nil {
		t.Fatal("deleted session still valid")
	}
	// 全部删除。
	sess3, _ := s.CreateSession("ua")
	if err := s.DeleteAllSessions(); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ValidateSession(sess3.ID); got != nil {
		t.Fatal("session survived DeleteAllSessions")
	}
}

func TestQuotaCheckAndDeduct(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	key := "daily:site-user:2099-01-01"
	for i := 0; i < 3; i++ {
		ok, err := s.QuotaCheckAndDeduct(key, 3)
		if err != nil || !ok {
			t.Fatalf("deduct %d: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, _ := s.QuotaCheckAndDeduct(key, 3); ok {
		t.Fatal("over-limit deduct should fail")
	}
	if n, _ := s.QuotaGet(key); n != 3 {
		t.Fatalf("quota = %d want 3", n)
	}
	if n, _ := s.QuotaGet("daily:nobody:2099-01-01"); n != 0 {
		t.Fatalf("missing quota = %d want 0", n)
	}
}

func TestMigrateIdempotent(t *testing.T) {
	s, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// 在同一库上再跑一遍建表，不应报错。
	if err := s.migrate(); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}
