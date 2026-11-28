package model

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(dbPath string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	dsn := dbPath + "?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger:  logger.Default.LogMode(logger.Warn),
		NowFunc: func() time.Time { return time.Now().Local() },
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	if err := gdb.AutoMigrate(
		&Task{},
		&TaskAttachment{},
		&TaskChangeLog{},
		&TaskGroup{},
		&TaskGroupMembership{},
		&SchedulerState{},
		&Notification{},
		&AuthUser{},
		&AuthSession{},
		&AppSetting{},
	); err != nil {
		return nil, fmt.Errorf("auto migrate: %w", err)
	}
	// Foreign keys are declared explicitly so the schema works on both SQLite
	// and PostgreSQL. SQLite cannot add them in-place after AutoMigrate, so we
	// keep the cascades in the service layer as well.
	log.Println("database ready:", dbPath)
	return gdb, nil
}
