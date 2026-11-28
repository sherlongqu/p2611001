package repo

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"mytodo/internal/model"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) DB() *gorm.DB { return r.db }

func (r *Repository) Transaction(fn func(tx *gorm.DB) error) error {
	return r.db.Transaction(fn)
}

func (r *Repository) ListGroups() ([]model.TaskGroup, error) {
	var groups []model.TaskGroup
	err := r.db.Order("sort_order ASC, created_at ASC").Find(&groups).Error
	return groups, err
}

func (r *Repository) GetGroup(id string) (*model.TaskGroup, error) {
	var g model.TaskGroup
	if err := r.db.First(&g, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &g, nil
}

func (r *Repository) FindGroup(id string) (*model.TaskGroup, error) {
	var g model.TaskGroup
	if err := r.db.First(&g, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *Repository) Children(parentID string) ([]model.TaskGroup, error) {
	var out []model.TaskGroup
	err := r.db.Where("parent_id = ?", parentID).Order("sort_order ASC").Find(&out).Error
	return out, err
}

func (r *Repository) GetTask(id string) (*model.Task, error) {
	var t model.Task
	if err := r.db.First(&t, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (r *Repository) TaskMemberships(taskID string) ([]model.TaskGroupMembership, error) {
	var out []model.TaskGroupMembership
	err := r.db.Where("task_id = ?", taskID).Order("joined_at ASC").Find(&out).Error
	return out, err
}

func (r *Repository) GroupMemberships(groupID string) ([]model.TaskGroupMembership, error) {
	var out []model.TaskGroupMembership
	err := r.db.Where("group_id = ?", groupID).Order("sort_order ASC").Find(&out).Error
	return out, err
}

func (r *Repository) Membership(taskID, groupID string) (*model.TaskGroupMembership, error) {
	var m model.TaskGroupMembership
	if err := r.db.First(&m, "task_id = ? AND group_id = ?", taskID, groupID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &m, nil
}

func (r *Repository) Attachments(taskID string) ([]model.TaskAttachment, error) {
	var out []model.TaskAttachment
	err := r.db.Where("task_id = ?", taskID).Order("uploaded_at ASC").Find(&out).Error
	return out, err
}

func (r *Repository) GetAttachment(id string) (*model.TaskAttachment, error) {
	var a model.TaskAttachment
	if err := r.db.First(&a, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *Repository) Logs(taskID string, limit int) ([]model.TaskChangeLog, error) {
	var out []model.TaskChangeLog
	q := r.db.Where("task_id = ?", taskID).Order("occurred_at DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	err := q.Find(&out).Error
	return out, err
}

func (r *Repository) AddLog(tx *gorm.DB, taskID, event, payload string) error {
	return tx.Create(&model.TaskChangeLog{
		ID:         uuid.NewString(),
		TaskID:     taskID,
		EventType:  event,
		Payload:    payload,
		OccurredAt: time.Now().Local(),
	}).Error
}

func (r *Repository) SchedulerFire(groupID, job string) (time.Time, bool, error) {
	var s model.SchedulerState
	res := r.db.Limit(1).Find(&s, "group_id = ? AND job_type = ?", groupID, job)
	if res.Error != nil {
		return time.Time{}, false, res.Error
	}
	if res.RowsAffected == 0 {
		return time.Time{}, false, nil
	}
	return s.LastFireAt, true, nil
}

func (r *Repository) SetSchedulerFire(tx *gorm.DB, groupID, job string, at time.Time) error {
	state := model.SchedulerState{GroupID: groupID, JobType: job, LastFireAt: at}
	return tx.Save(&state).Error
}

func (r *Repository) UnreadNotifications() ([]model.Notification, error) {
	var out []model.Notification
	err := r.db.Where("read_at IS NULL").Order("created_at DESC").Limit(50).Find(&out).Error
	return out, err
}
