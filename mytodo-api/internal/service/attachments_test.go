package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableAttachmentLifecycle(t *testing.T) {
	svc, db := testService(t)
	_ = db
	dir := t.TempDir()
	svc.uploadDir = dir
	task, err := svc.CreateTask(CreateTaskInput{Title: "attachment test"})
	if err != nil {
		t.Fatal(err)
	}
	view, err := svc.UploadAttachment(task.ID, "test-attachment.txt", "text/plain", int64(len("hello")), strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Attachments) != 1 {
		t.Fatalf("expected one attachment, got %d", len(view.Attachments))
	}
	att := view.Attachments[0]
	var storedAttachment struct {
		FilePath string
	}
	if err := svc.Repo().DB().Table("task_attachments").Select("file_path").Where("id = ?", att.ID).Scan(&storedAttachment).Error; err != nil {
		t.Fatal(err)
	}
	if filepath.IsAbs(storedAttachment.FilePath) {
		t.Fatalf("attachment path should be portable, got %q", storedAttachment.FilePath)
	}
	full, err := svc.AttachmentPath(att.ID)
	if err != nil {
		t.Fatal(err)
	}
	disk, err := svc.AttachmentDiskPath(full)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(disk)
	if err != nil || string(data) != "hello" {
		t.Fatalf("unexpected file: %q %v", data, err)
	}
	if _, err := svc.DeleteAttachment(att.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(disk); !os.IsNotExist(err) {
		t.Fatal("attachment file should be removed")
	}
}
