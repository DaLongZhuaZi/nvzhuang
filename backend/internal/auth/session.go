package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"backend/internal/logic/tryon"
	"backend/internal/security"
	"backend/internal/store"
)

// SessionCookieName 是站点会话 cookie 名。
const SessionCookieName = "nvzhuang_session"

// SiteUserPrincipal 是会话登录后的固定限流主体（单用户站点）。
const SiteUserPrincipal = "site-user"

const (
	metaSitePasswordHash = "site_password_hash"
)

// Service 管站点密码会话：登录校验、会话签发与校验、
// 登录失败限流（同一 IP 连续 10 次失败锁定 10 分钟，计数放内存）。
type Service struct {
	store *store.Store

	mu       sync.Mutex
	failures map[string]*loginFailures
}

type loginFailures struct {
	count     int
	lockedUntil time.Time
}

const (
	maxLoginFailures = 10
	loginLockTime    = 10 * time.Minute
)

func NewService(s *store.Store) *Service {
	return &Service{store: s, failures: make(map[string]*loginFailures)}
}

// defaultService 是启动时由 cmd 装配的全局会话服务；
// 控制器与中间件通过它访问会话与配置存储。
var defaultService *Service

// SetDefaultService 供 cmd 启动时装配；测试可直接构造 Service 后调用。
func SetDefaultService(svc *Service) {
	defaultService = svc
}

// GetService 返回全局会话服务；未装配时返回 nil（调用方需处理）。
func GetService() *Service {
	return defaultService
}

func (s *Service) Store() *store.Store {
	return s.store
}

// EnsureSitePassword 保证 meta 表里有站点密码 hash：
// 已有则不动；没有时从环境变量给的 bcrypt hash 写入；
// 两边都没有返回错误（不允许无密码跑公网）。
func (s *Service) EnsureSitePassword(envBcrypt string) error {
	existing, err := s.store.MetaGet(metaSitePasswordHash)
	if err != nil {
		return err
	}
	if existing != "" {
		return nil
	}
	if envBcrypt == "" {
		return errors.New("未设置站点密码：请在环境变量 NVZHUANG_SITE_PASSWORD_BCRYPT 中提供 bcrypt hash，或先用接口设置")
	}
	return s.store.MetaSet(metaSitePasswordHash, envBcrypt)
}

// getPasswordHash 读当前站点密码 hash。
func (s *Service) getPasswordHash() (string, error) {
	return s.store.MetaGet(metaSitePasswordHash)
}

// CheckPassword 校验站点密码。
func (s *Service) CheckPassword(plain string) (bool, error) {
	hash, err := s.store.MetaGet(metaSitePasswordHash)
	if err != nil {
		return false, err
	}
	if hash == "" {
		return false, errors.New("站点密码尚未设置")
	}
	return security.CheckSitePassword(plain, hash), nil
}

// IsLoginLocked 查某 IP 是否因连续失败被锁定。
func (s *Service) IsLoginLocked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.failures[ip]
	if !ok {
		return false
	}
	if time.Now().Before(f.lockedUntil) {
		return true
	}
	if f.count >= maxLoginFailures && f.lockedUntil.IsZero() {
		f.lockedUntil = time.Now().Add(loginLockTime)
		return true
	}
	return false
}

// RecordLoginFailure 记一次登录失败；连续满 10 次即锁定 10 分钟。
func (s *Service) RecordLoginFailure(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.failures[ip]
	if !ok {
		f = &loginFailures{}
		s.failures[ip] = f
	}
	f.count++
	if f.count >= maxLoginFailures {
		f.lockedUntil = time.Now().Add(loginLockTime)
	}
}

// ResetLoginFailures 登录成功后清零某 IP 的失败计数。
func (s *Service) ResetLoginFailures(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failures, ip)
}

// CreateSession 建会话并返回 id。
func (s *Service) CreateSession(userAgent string) (*store.Session, error) {
	return s.store.CreateSession(userAgent)
}

// ValidateSession 校验 cookie 里的会话 id（同时滑动刷新）。
func (s *Service) ValidateSession(id string) (*store.Session, error) {
	return s.store.ValidateSession(id)
}

// DeleteSession 删一个会话。
func (s *Service) DeleteSession(id string) error {
	return s.store.DeleteSession(id)
}

// DeleteAllSessions 删全部会话。
func (s *Service) DeleteAllSessions() error {
	return s.store.DeleteAllSessions()
}

// ChangePassword 改站点密码：验旧密码 → 生成新 hash →
// 用旧密钥解密个人 Key 再用新密钥重加密 → 写新 hash → 失效全部会话。
// 调用方须先验过旧密码（这里再验一次，防止直接调用绕过）。
func (s *Service) ChangePassword(currentPlain, newPlain string) error {
	hash, err := s.store.MetaGet(metaSitePasswordHash)
	if err != nil {
		return err
	}
	if hash == "" || !security.CheckSitePassword(currentPlain, hash) {
		return errors.New("当前站点密码不正确")
	}
	newHash, err := security.HashSitePassword(newPlain)
	if err != nil {
		return err
	}
	// 个人 Key 重加密：旧密钥解密 → 新密钥加密。
	if err := s.reencryptPersonalKey(hash, newHash); err != nil {
		return fmt.Errorf("个人模型 Key 重加密失败: %w", err)
	}
	if err := s.store.MetaSet(metaSitePasswordHash, newHash); err != nil {
		return err
	}
	return s.store.DeleteAllSessions()
}

// reencryptPersonalKey 在换密码时把已存的个人 Key 用新密钥重加密。
// 未存 Key 时什么都不做。
func (s *Service) reencryptPersonalKey(oldHash, newHash string) error {
	enc, err := s.store.GetAPIKeyEnc()
	if err != nil {
		return err
	}
	if enc == "" {
		return nil
	}
	saltB64, err := s.store.GetAPIKeySalt()
	if err != nil {
		return err
	}
	salt, err := decodeSalt(saltB64)
	if err != nil {
		return err
	}
	plain, err := security.DecryptPersonalKey(oldHash, salt, enc)
	if err != nil {
		return err
	}
	newEnc, err := security.EncryptPersonalKey(newHash, salt, plain)
	if err != nil {
		return err
	}
	return s.store.SetAPIKeyEnc(newEnc)
}

// GetPersonalKey 解密并返回已存的个人模型 Key；未设置返回 set=false。
func (s *Service) GetPersonalKey() (plain string, set bool, err error) {
	enc, err := s.store.GetAPIKeyEnc()
	if err != nil {
		return "", false, err
	}
	if enc == "" {
		return "", false, nil
	}
	hash, err := s.store.MetaGet(metaSitePasswordHash)
	if err != nil {
		return "", false, err
	}
	saltB64, err := s.store.GetAPIKeySalt()
	if err != nil {
		return "", false, err
	}
	salt, err := decodeSalt(saltB64)
	if err != nil {
		return "", false, err
	}
	plain, err = security.DecryptPersonalKey(hash, salt, enc)
	if err != nil {
		return "", false, err
	}
	return plain, true, nil
}

// PersonalKeyLast4 返回已存个人 Key 的末 4 位（供前端“已设置 ••••后 4 位”显示）。
func (s *Service) PersonalKeyLast4() (last4 string, set bool, err error) {
	plain, set, err := s.GetPersonalKey()
	if err != nil || !set {
		return "", set, err
	}
	return store.APIKeyLast4(plain), true, nil
}

// SetPersonalKey 保存个人模型 Key（传 "" 表示清除）。
// 首次保存时生成加密盐并存入 meta 表。
func (s *Service) SetPersonalKey(plain string) error {
	if plain == "" {
		return s.store.SetAPIKeyEnc("")
	}
	hash, err := s.store.MetaGet(metaSitePasswordHash)
	if err != nil {
		return err
	}
	if hash == "" {
		return errors.New("站点密码尚未设置")
	}
	saltB64, err := s.store.GetAPIKeySalt()
	if err != nil {
		return err
	}
	if saltB64 == "" {
		saltB64, err = security.NewSalt()
		if err != nil {
			return err
		}
		if err := s.store.SetAPIKeySalt(saltB64); err != nil {
			return err
		}
	}
	salt, err := decodeSalt(saltB64)
	if err != nil {
		return err
	}
	enc, err := security.EncryptPersonalKey(hash, salt, plain)
	if err != nil {
		return err
	}
	return s.store.SetAPIKeyEnc(enc)
}

// ServerModelConfig 返回服务端存的个人模型配置（换装控制器用）。
// 返回 (nil, false, nil) 表示未启用个人配置；(cfg, true, nil) 表示启用且 Key 已解密。
// 未启用时换装走服务端预设模型；启用但 Key 缺失时返回错误（控制器映射为 50001）。
func (s *Service) ServerModelConfig() (*tryon.ModelConfig, bool, error) {
	cfg, err := s.store.GetUserConfig()
	if err != nil {
		return nil, false, err
	}
	if !cfg.UseCustom {
		return nil, false, nil
	}
	// ComfyUI 不走 client_config：它没有 API Key，validateClientModelConfig
	// 也会拒绝 comfyui 协议。返回“无个人配置”，让调用方走别名路径
	//（NewGenerator 的 ComfyUI 分支），与旧前端的行为一致。
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), "comfyui") {
		return nil, false, nil
	}
	plain, set, err := s.GetPersonalKey()
	if err != nil {
		return nil, false, err
	}
	if !set || plain == "" {
		return nil, false, errors.New("个人模型配置已启用，但未设置 API Key")
	}
	return &tryon.ModelConfig{
		Name:           "browser-custom",
		Provider:       cfg.Provider,
		APIKey:         plain,
		BaseURL:        cfg.BaseURL,
		Model:          cfg.ModelName,
		ClientProvided: true,
	}, true, nil
}

// decodeSalt 把 base64 盐解回字节。
func decodeSalt(saltB64 string) ([]byte, error) {
	if saltB64 == "" {
		return nil, errors.New("加密盐缺失")
	}
	return base64.StdEncoding.DecodeString(saltB64)
}

// SetSessionCookie 往响应里写会话 cookie：HttpOnly、SameSite=Lax、
// Path=/、Max-Age 30 天。不设 Secure（站点是明文 HTTP，设了浏览器不会发）。
func SetSessionCookie(w http.ResponseWriter, sessionID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionID,
		Path:     "/",
		MaxAge:   int(30 * 24 * time.Hour / time.Second),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie 清掉会话 cookie（登出时）。
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
