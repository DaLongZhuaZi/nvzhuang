package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"regexp"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/hkdf"
)

// HashSitePassword 用 bcrypt 存站点密码（cost 12）。
func HashSitePassword(plain string) (string, error) {
	if len(plain) < 8 || len(plain) > 128 {
		return "", fmt.Errorf("站点密码长度需在 8 到 128 个字符之间")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), 12)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckSitePassword 校验站点密码（恒定时间比较由 bcrypt 内部处理）。
func CheckSitePassword(plain, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// derivePersonalKey 从站点密码的 bcrypt hash 派生个人模型 Key 的加密密钥。
// 注意：派生输入用的是存在 meta 表里的 bcrypt hash 字符串，而不是密码明文——
// 这样服务端重启后无需用户重新登录也能解密（换装热路径不经过登录）。
// 含义：这层加密防的是 Key 被顺带写进日志/配置导出等处意外泄露；
// 如果整个数据库文件被拖走，hash 与密文都在攻击者手里，这层加密不再提供保护。
// 换密码时 hash 会变，调用方必须先用旧密钥解密、再用新密钥重加密。
func derivePersonalKey(bcryptHash string, salt []byte) ([]byte, error) {
	if bcryptHash == "" {
		return nil, fmt.Errorf("站点密码尚未设置")
	}
	if len(salt) == 0 {
		return nil, fmt.Errorf("加密盐缺失")
	}
	r := hkdf.New(sha256.New, []byte(bcryptHash), salt, []byte("nvzhuang-personal-key-v1"))
	key := make([]byte, 32)
	if _, err := io.ReadFull(r, key); err != nil {
		return nil, err
	}
	return key, nil
}

// EncryptPersonalKey 用 AES-256-GCM 加密个人模型 Key，返回 base64（nonce 前置）。
// 每次加密 nonce 随机，同一明文每次密文都不同。
func EncryptPersonalKey(bcryptHash string, salt []byte, plain string) (string, error) {
	key, err := derivePersonalKey(bcryptHash, salt)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptPersonalKey 解密 EncryptPersonalKey 的输出。
func DecryptPersonalKey(bcryptHash string, salt []byte, enc string) (string, error) {
	key, err := derivePersonalKey(bcryptHash, salt)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", fmt.Errorf("个人 Key 密文格式错误")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("个人 Key 密文过短")
	}
	nonce, sealed := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return "", fmt.Errorf("个人 Key 解密失败")
	}
	return string(plain), nil
}

// NewSalt 生成 32 字节随机盐（base64）。
func NewSalt() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

var (
	reSkKey    = regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`)
	reGoogleKey = regexp.MustCompile(`AIza[A-Za-z0-9_\-]{20,}`)
	reBearer   = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9_\-\.]{16,}`)
	reAPIKeyKV = regexp.MustCompile(`(?i)(api[_-]?key\s*[:=]\s*['"]?)[^'"\s,}]{8,}`)
)

// ScrubSecrets 把一段文本里疑似密钥的子串替换成 [REDACTED]，
// 供日志输出前调用。宁可多换，不可漏换。
func ScrubSecrets(s string) string {
	s = reSkKey.ReplaceAllString(s, "[REDACTED]")
	s = reGoogleKey.ReplaceAllString(s, "[REDACTED]")
	s = reBearer.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reAPIKeyKV.ReplaceAllString(s, "${1}[REDACTED]")
	return s
}
