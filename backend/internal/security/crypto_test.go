package security

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestSitePasswordRoundTrip(t *testing.T) {
	hash, err := HashSitePassword("correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckSitePassword("correct-horse-battery", hash) {
		t.Fatal("correct password rejected")
	}
	if CheckSitePassword("wrong-password", hash) {
		t.Fatal("wrong password accepted")
	}
	if _, err := HashSitePassword("short"); err == nil {
		t.Fatal("short password should be rejected")
	}
}

func TestPersonalKeyRoundTrip(t *testing.T) {
	hash, err := HashSitePassword("site-password-123")
	if err != nil {
		t.Fatal(err)
	}
	salt, err := NewSalt()
	if err != nil {
		t.Fatal(err)
	}
	saltBytes, err := base64.StdEncoding.DecodeString(salt)
	if err != nil {
		t.Fatal(err)
	}
	enc1, err := EncryptPersonalKey(hash, saltBytes, "sk-test-key-abcdef")
	if err != nil {
		t.Fatal(err)
	}
	enc2, err := EncryptPersonalKey(hash, saltBytes, "sk-test-key-abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if enc1 == enc2 {
		t.Fatal("same plaintext encrypted twice must differ (random nonce)")
	}
	plain, err := DecryptPersonalKey(hash, saltBytes, enc1)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "sk-test-key-abcdef" {
		t.Fatalf("decrypted = %q", plain)
	}
	// 换了 hash（改密码后）旧密文解不开。
	hash2, _ := HashSitePassword("another-password-456")
	if _, err := DecryptPersonalKey(hash2, saltBytes, enc1); err == nil {
		t.Fatal("decrypt with wrong key should fail")
	}
}

func TestScrubSecrets(t *testing.T) {
	in := `Gemini API error (status 400): {"error": "bad key AIzaSyD1234567890abcdefghij"} and sk-abcdefghij1234567890 and Bearer abcdefghij1234567890 and api_key: "sk-xyz1234567890abcdefgh"`
	out := ScrubSecrets(in)
	if strings.Contains(out, "AIza") || strings.Contains(out, "sk-") {
		t.Fatalf("scrub missed secrets: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatal("scrub produced no replacement")
	}
	plain := "换装生成失败，请稍后重试"
	if ScrubSecrets(plain) != plain {
		t.Fatalf("scrub changed innocent text: %q", ScrubSecrets(plain))
	}
}
