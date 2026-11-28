package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"mytodo/internal/model"
)

const (
	bcryptCost       = 12
	minPasswordSize  = 10
	maxLoginFailures = 6
	loginWindow      = 15 * time.Minute
)

type Config struct {
	CookieName   string
	TTL          time.Duration
	CookieSecure bool
}

type Manager struct {
	db      *gorm.DB
	cfg     Config
	dummy   []byte
	limiter *loginLimiter
}

type Error struct {
	Status     int
	Code       string
	Message    string
	RetryAfter int
}

func (e *Error) Error() string { return e.Message }

func New(db *gorm.DB, cfg Config) (*Manager, error) {
	if cfg.CookieName == "" {
		cfg.CookieName = "nest_session"
	}
	if cfg.TTL <= 0 {
		cfg.TTL = 7 * 24 * time.Hour
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("nest-timing-equalizer"), bcryptCost)
	if err != nil {
		return nil, err
	}
	return &Manager{
		db:      db,
		cfg:     cfg,
		dummy:   dummy,
		limiter: newLoginLimiter(maxLoginFailures, loginWindow),
	}, nil
}

func (m *Manager) Config() Config { return m.cfg }

func NormalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func validatePassword(password string) *Error {
	if len(password) < minPasswordSize {
		return &Error{Status: 400, Code: "WEAK_PASSWORD", Message: fmt.Sprintf("Password must be at least %d characters", minPasswordSize)}
	}
	if len(password) > 200 {
		return &Error{Status: 400, Code: "INVALID_PASSWORD", Message: "Password is too long"}
	}
	return nil
}

// EnsureAdmin creates the first local account. Once an account exists the
// environment password is deliberately ignored; changes must go through the
// authenticated password-change endpoint.
func (m *Manager) EnsureAdmin(username, password string) (bool, error) {
	var count int64
	if err := m.db.Model(&model.AuthUser{}).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	username = NormalizeUsername(username)
	if username == "" || len(username) > 64 {
		return false, fmt.Errorf("AUTH_USERNAME must be 1-64 characters")
	}
	if e := validatePassword(password); e != nil {
		return false, fmt.Errorf("ADMIN_PASSWORD is required for a new database: %s", e.Message)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return false, err
	}
	now := time.Now()
	u := &model.AuthUser{
		ID: uuid.NewString(), Username: username, PasswordHash: string(hash),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := m.db.Create(u).Error; err != nil {
		return false, err
	}
	return true, nil
}

type LoginResult struct {
	User      model.AuthUser
	Session   model.AuthSession
	Token     string
	ExpiresAt time.Time
}

func (m *Manager) Login(username, password, ip, userAgent string) (*LoginResult, *Error) {
	username = NormalizeUsername(username)
	if username == "" || password == "" {
		return nil, &Error{Status: 400, Code: "INVALID_INPUT", Message: "Please enter username and password"}
	}
	key := ip + "|" + username
	if retry, ok := m.limiter.Blocked(key); ok {
		return nil, &Error{Status: 429, Code: "RATE_LIMITED", Message: "Too many attempts. Please try again later.", RetryAfter: retry}
	}
	var user model.AuthUser
	res := m.db.Limit(1).Find(&user, "username = ?", username)
	if res.Error != nil {
		return nil, &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Sign-in failed"}
	}
	if res.RowsAffected == 0 {
		_ = bcrypt.CompareHashAndPassword(m.dummy, []byte(password))
		m.limiter.Fail(key)
		return nil, &Error{Status: 401, Code: "INVALID_CREDENTIALS", Message: "Incorrect username or password"}
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		m.limiter.Fail(key)
		return nil, &Error{Status: 401, Code: "INVALID_CREDENTIALS", Message: "Incorrect username or password"}
	}

	now := time.Now()
	expires := now.Add(m.cfg.TTL)
	token, err := randomToken(32)
	if err != nil {
		return nil, &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Sign-in failed"}
	}
	csrf, err := randomToken(32)
	if err != nil {
		return nil, &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Sign-in failed"}
	}
	session := model.AuthSession{
		ID: uuid.NewString(), UserID: user.ID, TokenHash: hashToken(token),
		CSRFToken: csrf, IP: truncate(ip, 64), UserAgent: truncate(userAgent, 255),
		CreatedAt: now, ExpiresAt: expires, LastSeenAt: now,
	}
	if err := m.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		return tx.Model(&model.AuthUser{}).Where("id = ?", user.ID).Updates(map[string]interface{}{
			"last_login_at": now, "updated_at": now,
		}).Error
	}); err != nil {
		return nil, &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Sign-in failed"}
	}
	m.limiter.Success(key)
	user.LastLoginAt = &now
	m.cleanup(now)
	return &LoginResult{User: user, Session: session, Token: token, ExpiresAt: expires}, nil
}

func (m *Manager) Authenticate(token string) (*model.AuthUser, *model.AuthSession, *Error) {
	if strings.TrimSpace(token) == "" {
		return nil, nil, &Error{Status: 401, Code: "UNAUTHORIZED", Message: "Please sign in first"}
	}
	var session model.AuthSession
	res := m.db.Limit(1).Find(&session, "token_hash = ?", hashToken(token))
	if res.Error != nil {
		return nil, nil, &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Session verification failed"}
	}
	if res.RowsAffected == 0 {
		return nil, nil, &Error{Status: 401, Code: "UNAUTHORIZED", Message: "Session is invalid. Please sign in again."}
	}
	now := time.Now()
	if !session.ExpiresAt.After(now) {
		m.db.Delete(&model.AuthSession{}, "id = ?", session.ID)
		return nil, nil, &Error{Status: 401, Code: "SESSION_EXPIRED", Message: "Session expired. Please sign in again."}
	}
	var user model.AuthUser
	res = m.db.Limit(1).Find(&user, "id = ?", session.UserID)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, nil, &Error{Status: 401, Code: "UNAUTHORIZED", Message: "Account not found"}
	}
	if now.Sub(session.LastSeenAt) > 5*time.Minute {
		session.LastSeenAt = now
		_ = m.db.Model(&model.AuthSession{}).Where("id = ?", session.ID).Update("last_seen_at", now).Error
	}
	return &user, &session, nil
}

func (m *Manager) Logout(sessionID string) error {
	return m.db.Delete(&model.AuthSession{}, "id = ?", sessionID).Error
}

func (m *Manager) ChangePassword(userID, currentSessionID, current, next string) *Error {
	if e := validatePassword(next); e != nil {
		return e
	}
	var user model.AuthUser
	res := m.db.Limit(1).Find(&user, "id = ?", userID)
	if res.Error != nil || res.RowsAffected == 0 {
		return &Error{Status: 401, Code: "UNAUTHORIZED", Message: "Account not found"}
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)); err != nil {
		return &Error{Status: 401, Code: "INVALID_PASSWORD", Message: "Current password is incorrect"}
	}
	if subtle.ConstantTimeCompare([]byte(current), []byte(next)) == 1 {
		return &Error{Status: 400, Code: "SAME_PASSWORD", Message: "New password cannot be the same as the current password"}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcryptCost)
	if err != nil {
		return &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Failed to change password"}
	}
	now := time.Now()
	if err := m.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.AuthUser{}).Where("id = ?", userID).Updates(map[string]interface{}{
			"password_hash": string(hash), "updated_at": now,
		}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND id <> ?", userID, currentSessionID).Delete(&model.AuthSession{}).Error
	}); err != nil {
		return &Error{Status: 500, Code: "INTERNAL_ERROR", Message: "Failed to change password"}
	}
	return nil
}

func (m *Manager) cleanup(now time.Time) {
	_ = m.db.Where("expires_at < ?", now).Delete(&model.AuthSession{}).Error
}

func (m *Manager) CleanupExpired() {
	m.cleanup(time.Now())
	m.limiter.GC()
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

type loginEntry struct {
	failures int
	resetAt  time.Time
}

type loginLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*loginEntry
	lastGC  time.Time
}

func newLoginLimiter(limit int, window time.Duration) *loginLimiter {
	return &loginLimiter{limit: limit, window: window, entries: map[string]*loginEntry{}, lastGC: time.Now()}
}

func (l *loginLimiter) Blocked(key string) (int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[key]
	if !ok {
		return 0, false
	}
	now := time.Now()
	if now.After(e.resetAt) {
		delete(l.entries, key)
		return 0, false
	}
	if e.failures >= l.limit {
		return int(time.Until(e.resetAt).Seconds()) + 1, true
	}
	return 0, false
}

func (l *loginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	e, ok := l.entries[key]
	if !ok || now.After(e.resetAt) {
		l.entries[key] = &loginEntry{failures: 1, resetAt: now.Add(l.window)}
		return
	}
	e.failures++
}

func (l *loginLimiter) Success(key string) {
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}

func (l *loginLimiter) GC() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.lastGC) < time.Minute {
		return
	}
	now := time.Now()
	for k, e := range l.entries {
		if now.After(e.resetAt) {
			delete(l.entries, k)
		}
	}
	l.lastGC = now
}
