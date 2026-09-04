package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"easypanel/internal/config"

	"golang.org/x/crypto/bcrypt"
)

type Claims struct {
	Subject   string `json:"sub"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type AuthManager struct {
	mu           sync.RWMutex
	enabled      bool
	username     string
	passwordHash string
	jwtSecret    []byte
}

var (
	DefaultManager = NewAuthManager()
	ErrInvalidToken = errors.New("invalid or expired token")
	ErrUnauthorized = errors.New("invalid credentials")
)

func NewAuthManager() *AuthManager {
	return &AuthManager{
		username: "admin",
	}
}

// Init initializes auth state from config and optional CLI flags
func Init(flagAuth, flagPassword string) {
	DefaultManager.Init(flagAuth, flagPassword)
}

func (m *AuthManager) Init(flagAuth, flagPassword string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg := config.GetAuthConfig()

	// Ensure JWT Secret exists
	if cfg.JwtSecret == "" {
		cfg.JwtSecret = generateRandomKey(32)
		_ = config.SaveAuthConfig(cfg)
	}
	m.jwtSecret = []byte(cfg.JwtSecret)

	if cfg.Username != "" {
		m.username = cfg.Username
	} else {
		m.username = "admin"
	}
	m.passwordHash = cfg.PasswordHash
	m.enabled = cfg.Enabled

	// Override via CLI flags if provided
	if flagAuth != "" {
		parts := strings.SplitN(flagAuth, ":", 2)
		user := parts[0]
		pass := ""
		if len(parts) > 1 {
			pass = parts[1]
		}
		if user != "" && pass != "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
			if err == nil {
				m.username = user
				m.passwordHash = string(hash)
				m.enabled = true
				cfg.Enabled = true
				cfg.Username = user
				cfg.PasswordHash = m.passwordHash
				_ = config.SaveAuthConfig(cfg)
			}
		}
	} else if flagPassword != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(flagPassword), bcrypt.DefaultCost)
		if err == nil {
			m.passwordHash = string(hash)
			m.enabled = true
			cfg.Enabled = true
			cfg.Username = m.username
			cfg.PasswordHash = m.passwordHash
			_ = config.SaveAuthConfig(cfg)
		}
	}
}

func (m *AuthManager) IsEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.enabled && m.passwordHash != ""
}

func (m *AuthManager) GetUsername() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.username
}

func (m *AuthManager) VerifyPassword(user, pass string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if !m.enabled || m.passwordHash == "" {
		return true
	}

	if user != m.username {
		return false
	}

	err := bcrypt.CompareHashAndPassword([]byte(m.passwordHash), []byte(pass))
	return err == nil
}

func (m *AuthManager) UpdatePassword(oldPass, newPass string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.enabled && m.passwordHash != "" {
		if err := bcrypt.CompareHashAndPassword([]byte(m.passwordHash), []byte(oldPass)); err != nil {
			return errors.New("原密码验证错误")
		}
	}

	if len(newPass) < 4 {
		return errors.New("新密码长度不能少于 4 位")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("生成密码哈希失败: %v", err)
	}

	m.passwordHash = string(hash)
	m.enabled = true

	cfg := config.GetAuthConfig()
	cfg.Enabled = true
	cfg.Username = m.username
	cfg.PasswordHash = m.passwordHash
	return config.SaveAuthConfig(cfg)
}

func (m *AuthManager) ToggleAuth(enable bool, password string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg := config.GetAuthConfig()

	if enable {
		if password == "" && m.passwordHash == "" {
			return errors.New("首次启用安全保护必须设置访问密码")
		}
		if password != "" {
			if len(password) < 4 {
				return errors.New("密码长度不能少于 4 位")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("生成密码哈希失败: %v", err)
			}
			m.passwordHash = string(hash)
		}
		m.enabled = true
	} else {
		m.enabled = false
	}

	cfg.Enabled = m.enabled
	cfg.Username = m.username
	cfg.PasswordHash = m.passwordHash
	return config.SaveAuthConfig(cfg)
}

// GenerateToken issues a pure self-contained HS256 JWT Token
func (m *AuthManager) GenerateToken(username string, duration time.Duration) (string, error) {
	m.mu.RLock()
	secret := m.jwtSecret
	m.mu.RUnlock()

	if len(secret) == 0 {
		return "", errors.New("JWT secret is not initialized")
	}

	headerJSON := `{"alg":"HS256","typ":"JWT"}`
	headerPart := base64.RawURLEncoding.EncodeToString([]byte(headerJSON))

	now := time.Now().Unix()
	claims := Claims{
		Subject:   username,
		IssuedAt:  now,
		ExpiresAt: now + int64(duration.Seconds()),
	}

	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payloadPart := base64.RawURLEncoding.EncodeToString(payloadBytes)

	message := headerPart + "." + payloadPart
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(message))
	sigPart := base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	return message + "." + sigPart, nil
}

// VerifyToken validates the HS256 signature and expiration
func (m *AuthManager) VerifyToken(tokenString string) (*Claims, error) {
	m.mu.RLock()
	secret := m.jwtSecret
	m.mu.RUnlock()

	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}

	message := parts[0] + "." + parts[1]
	providedSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}

	h := hmac.New(sha256.New, secret)
	h.Write([]byte(message))
	expectedSig := h.Sum(nil)

	if !hmac.Equal(providedSig, expectedSig) {
		return nil, ErrInvalidToken
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}

	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, ErrInvalidToken
	}

	if claims.ExpiresAt < time.Now().Unix() {
		return nil, errors.New("token expired")
	}

	return &claims, nil
}

func generateRandomKey(length int) string {
	b := make([]byte, length)
	_, err := rand.Read(b)
	if err != nil {
		return hex.EncodeToString([]byte(fmt.Sprintf("%d-easypanel-salt", time.Now().UnixNano())))
	}
	return hex.EncodeToString(b)
}
