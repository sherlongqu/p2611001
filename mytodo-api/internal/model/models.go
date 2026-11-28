package model

import "time"

// Task holds only content. State, dates and every rule live in task groups.
type Task struct {
	ID        string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Title     string    `gorm:"not null" json:"title"`
	Subtasks  string    `gorm:"not null;default:'[]'" json:"subtasks"`
	Note      string    `gorm:"not null;default:''" json:"note"`
	ImportKey string    `gorm:"type:varchar(160);index" json:"-"`
	CreatedAt time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt time.Time `gorm:"not null" json:"updated_at"`
}

func (Task) TableName() string { return "tasks" }

type TaskAttachment struct {
	ID         string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	TaskID     string    `gorm:"type:varchar(36);not null;index" json:"task_id"`
	FileName   string    `gorm:"type:varchar(255);not null" json:"file_name"`
	FilePath   string    `gorm:"not null" json:"file_path"`
	MimeType   string    `gorm:"type:varchar(100);not null;default:'application/octet-stream'" json:"mime_type"`
	FileSize   int64     `gorm:"not null;default:0" json:"file_size"`
	UploadedAt time.Time `gorm:"not null" json:"uploaded_at"`
}

func (TaskAttachment) TableName() string { return "task_attachments" }

type TaskChangeLog struct {
	ID         string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	TaskID     string    `gorm:"type:varchar(36);not null;index:idx_logs_task_time,priority:1" json:"task_id"`
	EventType  string    `gorm:"type:varchar(50);not null" json:"event_type"`
	Payload    string    `gorm:"not null;default:'{}'" json:"payload"`
	OccurredAt time.Time `gorm:"not null;index:idx_logs_task_time,priority:2,sort:desc" json:"occurred_at"`
}

func (TaskChangeLog) TableName() string { return "task_change_logs" }

type TaskGroup struct {
	ID        string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	ParentID  *string   `gorm:"type:varchar(36);index" json:"parent_id"`
	Name      string    `gorm:"type:varchar(100);not null" json:"name"`
	SortOrder string    `gorm:"type:varchar(50);not null" json:"sort_order"`
	Config    string    `gorm:"not null;default:'{}'" json:"config"`
	CreatedAt time.Time `gorm:"not null" json:"created_at"`

	Parent *TaskGroup `gorm:"foreignKey:ParentID;constraint:OnDelete:SET NULL" json:"-"`
}

func (TaskGroup) TableName() string { return "task_groups" }

type TaskGroupMembership struct {
	TaskID    string    `gorm:"primaryKey;type:varchar(36)" json:"task_id"`
	GroupID   string    `gorm:"primaryKey;type:varchar(36);index" json:"group_id"`
	SortOrder string    `gorm:"type:varchar(50);not null" json:"sort_order"`
	JoinedAt  time.Time `gorm:"not null" json:"joined_at"`
}

func (TaskGroupMembership) TableName() string { return "task_group_memberships" }

// SchedulerState is an internal cursor that makes cron jobs idempotent and
// lets the service catch up after downtime without duplicating work.
type SchedulerState struct {
	GroupID    string    `gorm:"primaryKey;type:varchar(36)" json:"group_id"`
	JobType    string    `gorm:"primaryKey;type:varchar(20)" json:"job_type"`
	LastFireAt time.Time `gorm:"not null" json:"last_fire_at"`
}

func (SchedulerState) TableName() string { return "scheduler_states" }

type Notification struct {
	ID        string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	GroupID   string     `gorm:"type:varchar(36);not null;index" json:"group_id"`
	TaskID    string     `gorm:"type:varchar(36);index" json:"task_id"`
	Title     string     `gorm:"not null" json:"title"`
	Body      string     `gorm:"not null" json:"body"`
	CreatedAt time.Time  `gorm:"not null" json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

func (Notification) TableName() string { return "notifications" }

// GroupConfig is stored as JSON in task_groups.config. The first nine fields
// are the rules from the public contract; role/color/icon are presentation
// hints that keep system groups recognizable without relying on their names.
type GroupConfig struct {
	IsDefault           bool     `json:"is_default"`
	NextGroupID         string   `json:"next_group_id,omitempty"`
	ResetCron           string   `json:"reset_cron,omitempty"`
	DeadlineAt          string   `json:"deadline_at,omitempty"`
	NotifyAt            string   `json:"notify_at,omitempty"`
	NotifyCron          string   `json:"notify_cron,omitempty"`
	SpawnCron           string   `json:"spawn_cron,omitempty"`
	SpawnTargetGroupIDs []string `json:"spawn_target_group_ids,omitempty"`
	Role                string   `json:"role,omitempty"`
	Color               string   `json:"color,omitempty"`
	Icon                string   `json:"icon,omitempty"`
	Hidden              bool     `json:"hidden,omitempty"`
	ImportKey           string   `json:"import_key,omitempty"`
}

type Subtask struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type SchedulerJob struct {
	GroupID string
	Type    string
}

// AppSetting stores versioned, server-side configuration such as the flow
// graph. Values are JSON documents.
type AppSetting struct {
	Key       string    `gorm:"primaryKey;type:varchar(64)" json:"key"`
	Value     string    `gorm:"not null" json:"value"`
	UpdatedAt time.Time `gorm:"not null" json:"updated_at"`
}

func (AppSetting) TableName() string { return "app_settings" }
