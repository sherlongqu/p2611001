package model

import "time"

// AuthUser is the single local account (one row in the default deployment).
type AuthUser struct {
	ID           string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Username     string     `gorm:"uniqueIndex;type:varchar(64);not null" json:"username"`
	PasswordHash string     `gorm:"not null" json:"-"`
	CreatedAt    time.Time  `gorm:"not null" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"not null" json:"updated_at"`
	LastLoginAt  *time.Time `json:"last_login_at"`
}

func (AuthUser) TableName() string { return "auth_users" }

// AuthSession stores only a hash of the browser session token. The CSRF token
// is intentionally retrievable by the authenticated client after refresh.
type AuthSession struct {
	ID         string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	UserID     string    `gorm:"type:varchar(36);not null;index" json:"user_id"`
	TokenHash  string    `gorm:"uniqueIndex;type:varchar(64);not null" json:"-"`
	CSRFToken  string    `gorm:"type:varchar(64);not null" json:"-"`
	IP         string    `gorm:"type:varchar(64)" json:"ip"`
	UserAgent  string    `gorm:"type:varchar(255)" json:"user_agent"`
	CreatedAt  time.Time `gorm:"not null" json:"created_at"`
	ExpiresAt  time.Time `gorm:"not null;index" json:"expires_at"`
	LastSeenAt time.Time `gorm:"not null" json:"last_seen_at"`
}

func (AuthSession) TableName() string { return "auth_sessions" }
