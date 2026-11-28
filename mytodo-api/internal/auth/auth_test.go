package auth

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mytodo/internal/model"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/auth.db"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.AuthUser{}, &model.AuthSession{}); err != nil {
		t.Fatal(err)
	}
	m, err := New(db, Config{CookieName: "nest_session", TTL: time.Hour, CookieSecure: true})
	if err != nil {
		t.Fatal(err)
	}
	created, err := m.EnsureAdmin("alice", "a-strong-password")
	if err != nil || !created {
		t.Fatalf("ensure admin: %v created=%v", err, created)
	}
	return m
}

func TestLoginSessionAndPasswordChange(t *testing.T) {
	m := testManager(t)
	if _, err := m.Login("alice", "wrong-password", "127.0.0.1", "test"); err == nil {
		t.Fatal("wrong password should fail")
	}
	first, authErr := m.Login("alice", "a-strong-password", "127.0.0.1", "test-agent")
	if authErr != nil {
		t.Fatal(authErr)
	}
	if first.Session.CSRFToken == "" || first.Token == "" {
		t.Fatal("missing session material")
	}
	user, session, authErr := m.Authenticate(first.Token)
	if authErr != nil || user.Username != "alice" || session.ID != first.Session.ID {
		t.Fatalf("authenticate: %v", authErr)
	}

	second, authErr := m.Login("alice", "a-strong-password", "127.0.0.2", "other")
	if authErr != nil {
		t.Fatal(authErr)
	}
	if authErr := m.ChangePassword(first.User.ID, first.Session.ID, "a-strong-password", "an-even-stronger-password"); authErr != nil {
		t.Fatal(authErr)
	}
	if _, _, authErr := m.Authenticate(second.Token); authErr == nil {
		t.Fatal("other sessions should be invalidated after password change")
	}
	if _, _, authErr := m.Authenticate(first.Token); authErr != nil {
		t.Fatalf("current session should survive password change: %v", authErr)
	}
	if _, authErr := m.Login("alice", "a-strong-password", "127.0.0.3", "x"); authErr == nil {
		t.Fatal("old password should no longer work")
	}
	if _, authErr := m.Login("alice", "an-even-stronger-password", "127.0.0.3", "x"); authErr != nil {
		t.Fatal(authErr)
	}
}

func TestLoginRateLimit(t *testing.T) {
	m := testManager(t)
	for i := 0; i < maxLoginFailures; i++ {
		if _, err := m.Login("alice", "bad", "10.0.0.1", "test"); err == nil {
			t.Fatal("expected login failure")
		}
	}
	_, err := m.Login("alice", "a-strong-password", "10.0.0.1", "test")
	if err == nil || err.Status != 429 {
		t.Fatalf("expected rate limit, got %#v", err)
	}
}

func TestShortPasswordRejected(t *testing.T) {
	m := testManager(t)
	_, err := m.Login("alice", "a-strong-password", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	res := m.ChangePassword("missing", "", "x", "short")
	if res == nil || res.Code != "WEAK_PASSWORD" {
		t.Fatalf("expected weak password, got %#v", res)
	}
}
