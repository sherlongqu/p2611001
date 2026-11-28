package service

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"mytodo/internal/model"
	"mytodo/internal/repo"
)

func (s *Service) UploadAttachment(taskID, originalName, mimeType string, size int64, src io.Reader) (*TaskView, error) {
	if _, err := s.repo.GetTask(taskID); err != nil {
		return nil, errNotFound("Task not found")
	}
	originalName = filepath.Base(strings.TrimSpace(originalName))
	originalName = strings.NewReplacer("\r", "", "\n", "", "\"", "").Replace(originalName)
	if originalName == "" || originalName == "." {
		originalName = "attachment"
	}
	if len(originalName) > 200 {
		originalName = originalName[:200]
	}
	if size > 32<<20 {
		return nil, errBad("FILE_TOO_LARGE", "Attachment size cannot exceed 32MB")
	}
	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(originalName))
	if len(ext) > 16 {
		ext = ""
	}
	stored := newID() + ext
	dst := filepath.Join(s.uploadDir, stored)
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(f, io.LimitReader(src, 32<<20+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dst)
		if copyErr != nil {
			return nil, copyErr
		}
		return nil, closeErr
	}
	if written > 32<<20 {
		_ = os.Remove(dst)
		return nil, errBad("FILE_TOO_LARGE", "Attachment size cannot exceed 32MB")
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		if mt := mime.TypeByExtension(ext); mt != "" {
			mimeType = mt
		}
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	a := &model.TaskAttachment{
		ID: newID(), TaskID: taskID, FileName: originalName, FilePath: stored,
		MimeType: mimeType, FileSize: written, UploadedAt: s.now(),
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(a).Error; err != nil {
			return err
		}
		return s.repo.AddLog(tx, taskID, "attachment_added", payload(map[string]interface{}{
			"attachment_id": a.ID, "file_name": a.FileName, "file_size": a.FileSize,
		}))
	})
	if err != nil {
		_ = os.Remove(dst)
		return nil, err
	}
	return s.GetTask(taskID)
}

// attachmentDiskPath resolves both the legacy absolute paths and the portable
// relative names written by the importer/uploader, while preventing traversal
// outside UPLOAD_DIR.
func (s *Service) attachmentDiskPath(a *model.TaskAttachment) (string, error) {
	p := a.FilePath
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.uploadDir, filepath.Base(p))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(s.uploadDir)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
		return "", &AppError{Status: 403, Code: "FORBIDDEN", Message: "Invalid attachment path"}
	}
	return abs, nil
}

func (s *Service) AttachmentDiskPath(a *model.TaskAttachment) (string, error) {
	return s.attachmentDiskPath(a)
}

func (s *Service) AttachmentPath(id string) (*model.TaskAttachment, error) {
	a, err := s.repo.GetAttachment(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Attachment not found")
		}
		return nil, err
	}
	abs, err := s.attachmentDiskPath(a)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("attachment file not found: %w", err)
	}
	return a, nil
}

func (s *Service) DeleteAttachment(id string) (map[string]interface{}, error) {
	a, err := s.repo.GetAttachment(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Attachment not found")
		}
		return nil, err
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&model.TaskAttachment{}, "id = ?", id).Error; err != nil {
			return err
		}
		return s.repo.AddLog(tx, a.TaskID, "attachment_removed", payload(map[string]interface{}{
			"attachment_id": a.ID, "file_name": a.FileName,
		}))
	})
	if err != nil {
		return nil, err
	}
	if disk, pathErr := s.attachmentDiskPath(a); pathErr == nil {
		if err := os.Remove(disk); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	return map[string]interface{}{"deleted": true, "id": id}, nil
}

func humanSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

var _ = time.Now
