// Command import-vikunja imports a user's live Vikunja SQLite database
// (projects, tasks, Markdown checklists and attachments) into p2611001.
//
// It is intentionally a one-shot CLI: it reads the source database in
// read-only mode, never updates Vikunja, and records a stable import key so a
// retry does not duplicate tasks or groups.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mytodo/internal/model"
)

type vProject struct {
	ID              int     `gorm:"column:id"`
	Title           string  `gorm:"column:title"`
	Description     string  `gorm:"column:description"`
	HexColor        string  `gorm:"column:hex_color"`
	ParentProjectID *int    `gorm:"column:parent_project_id"`
	IsArchived      int     `gorm:"column:is_archived"`
	Position        float64 `gorm:"column:position"`
	Created         string  `gorm:"column:created"`
	Updated         string  `gorm:"column:updated"`
}

type vTask struct {
	ID          int     `gorm:"column:id"`
	Title       string  `gorm:"column:title"`
	Description string  `gorm:"column:description"`
	ProjectID   int     `gorm:"column:project_id"`
	Done        int     `gorm:"column:done"`
	DueDate     *string `gorm:"column:due_date"`
	Priority    int     `gorm:"column:priority"`
	Index       int     `gorm:"column:index"`
	Created     string  `gorm:"column:created"`
	Updated     string  `gorm:"column:updated"`
}

type vAttachment struct {
	ID       int    `gorm:"column:id"`
	TaskID   int    `gorm:"column:task_id"`
	FileID   int    `gorm:"column:file_id"`
	Created  string `gorm:"column:created"`
	FileName string `gorm:"column:name"`
	Mime     string `gorm:"column:mime"`
	FileSize int64  `gorm:"column:size"`
}

type vUser struct {
	ID       int    `gorm:"column:id"`
	Username string `gorm:"column:username"`
}

type stats struct {
	Projects    int
	Tasks       int
	Subtasks    int
	Attachments int
	Missing     int
	Skipped     int
}

type importer struct {
	src        *gorm.DB
	dst        *gorm.DB
	sourceURL  string
	filesDir   string
	uploadDir  string
	loc        *time.Location
	groups     map[string]model.TaskGroup
	stateDone  model.TaskGroup
	stateDoing model.TaskGroup
	stateTodo  model.TaskGroup
	stats      stats
}

var (
	checkboxRe = regexp.MustCompile(`^\s*[-*]\s+\[( |x|X)\]\s+(.+?)\s*$`)
	commentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
)

func main() {
	source := flag.String("source", "", "path to Vikunja SQLite database")
	filesDir := flag.String("files", "", "Vikunja files directory")
	target := flag.String("target", "", "p2611001 SQLite database path")
	uploads := flag.String("uploads", "", "p2611001 attachment directory")
	user := flag.String("user", "", "Vikunja username to import")
	sourceURL := flag.String("source-url", "http://localhost:3456/", "Vikunja URL recorded in logs")
	dryRun := flag.Bool("dry-run", false, "print counts without writing")
	flag.Parse()
	if *source == "" || *filesDir == "" || *target == "" || *uploads == "" {
		log.Fatal("-source, -files, -target and -uploads are required")
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.Local
	}
	time.Local = loc

	src, err := gorm.Open(sqlite.Open("file:"+*source+"?mode=ro&_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal("open Vikunja database: ", err)
	}
	dst, err := model.Open(*target)
	if err != nil {
		log.Fatal("open p2611001 database: ", err)
	}
	absUploads, err := filepath.Abs(*uploads)
	if err != nil {
		log.Fatal(err)
	}
	imp := &importer{
		src: src, dst: dst, sourceURL: strings.TrimRight(*sourceURL, "/"),
		filesDir: *filesDir, uploadDir: absUploads, loc: loc,
		groups: map[string]model.TaskGroup{},
	}
	if *dryRun {
		if err := imp.summary(*user); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := imp.ensureSystemGroups(); err != nil {
		log.Fatal(err)
	}
	if err := imp.run(*user); err != nil {
		log.Fatal(err)
	}
	log.Printf("import complete: %d lists, %d tasks, %d subtasks, %d attachments (%d missing source files, %d metadata tasks skipped)",
		imp.stats.Projects, imp.stats.Tasks, imp.stats.Subtasks, imp.stats.Attachments, imp.stats.Missing, imp.stats.Skipped)
}

func (i *importer) summary(username string) error {
	user, err := i.sourceUser(username)
	if err != nil {
		return err
	}
	var taskCount int64
	err = i.src.Table("tasks").
		Joins("JOIN projects ON projects.id = tasks.project_id").
		Where("projects.owner_id = ? AND projects.deleted_at IS NULL AND tasks.deleted_at IS NULL AND tasks.title NOT LIKE ?", user.ID, "Vicu preferences%").
		Count(&taskCount).Error
	if err != nil {
		return err
	}
	log.Printf("dry run: user %q has %d importable tasks", username, taskCount)
	return nil
}

func (i *importer) sourceUser(username string) (*vUser, error) {
	var user vUser
	res := i.src.Table("users").Where("username = ?", username).Limit(1).Find(&user)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, fmt.Errorf("Vikunja user %q not found", username)
	}
	return &user, nil
}

func jsonCfg(c model.GroupConfig) string {
	b, _ := json.Marshal(c)
	return string(b)
}

func (i *importer) groupByRole(role string) *model.TaskGroup {
	var groups []model.TaskGroup
	if err := i.dst.Find(&groups).Error; err != nil {
		return nil
	}
	for j := range groups {
		c := model.GroupConfig{}
		_ = json.Unmarshal([]byte(groups[j].Config), &c)
		if c.Role == role {
			return &groups[j]
		}
	}
	return nil
}

func (i *importer) groupByName(name string) *model.TaskGroup {
	var group model.TaskGroup
	res := i.dst.Limit(1).Find(&group, "name = ? AND parent_id IS NULL", name)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil
	}
	return &group
}

func (i *importer) createGroup(name, role, sortOrder string, cfg model.GroupConfig) (*model.TaskGroup, error) {
	cfg.Role = role
	g := &model.TaskGroup{
		ID: uuid.NewString(), Name: name, SortOrder: sortOrder,
		Config: jsonCfg(cfg), CreatedAt: time.Now().In(i.loc),
	}
	if err := i.dst.Create(g).Error; err != nil {
		return nil, err
	}
	return g, nil
}

func (i *importer) ensureSystemGroups() error {
	myday := i.groupByRole("myday")
	if myday == nil {
		g, err := i.createGroup("My Day", "myday", "000000000100", model.GroupConfig{ResetCron: "0 0 * * *", Icon: "sun"})
		if err != nil {
			return err
		}
		myday = g
	}
	if i.groupByRole("important") == nil {
		if _, err := i.createGroup("Important", "important", "000000000200", model.GroupConfig{Icon: "star"}); err != nil {
			return err
		}
	}
	if i.groupByRole("planned") == nil {
		if _, err := i.createGroup("Planned", "planned", "000000000300", model.GroupConfig{Icon: "calendar"}); err != nil {
			return err
		}
	}
	done := i.groupByRole("completed")
	if done == nil {
		g, err := i.createGroup("Completed", "completed", "000000900000", model.GroupConfig{Icon: "check"})
		if err != nil {
			return err
		}
		done = g
	}
	doing := i.groupByRole("state")
	if doing != nil {
		// Existing state group might not be "doing"; use the default-state group
		// if one exists; production imports start with an empty database.
	}
	var states []model.TaskGroup
	_ = i.dst.Find(&states).Error
	defaultState := (*model.TaskGroup)(nil)
	for j := range states {
		c := model.GroupConfig{}
		_ = json.Unmarshal([]byte(states[j].Config), &c)
		if c.Role == "state" && c.IsDefault {
			defaultState = &states[j]
		}
	}
	if doing == nil || doing.ID == "" || (defaultState != nil && doing.ID == defaultState.ID) {
		doing = nil
		for j := range states {
			if states[j].Name == "In Progress" {
				doing = &states[j]
				break
			}
		}
	}
	if doing == nil {
		g, err := i.createGroup("In Progress", "state", "000000900100", model.GroupConfig{NextGroupID: done.ID, Color: "#3b6fe0"})
		if err != nil {
			return err
		}
		doing = g
	} else {
		c := model.GroupConfig{}
		_ = json.Unmarshal([]byte(doing.Config), &c)
		if c.NextGroupID != done.ID || c.Role != "state" {
			c.NextGroupID = done.ID
			c.Role = "state"
			i.dst.Model(doing).Update("config", jsonCfg(c))
		}
	}
	todo := defaultState
	if todo == nil {
		g, err := i.createGroup("To Do", "state", "000000900200", model.GroupConfig{IsDefault: true, NextGroupID: doing.ID, Color: "#8b93a7"})
		if err != nil {
			return err
		}
		todo = g
	} else {
		c := model.GroupConfig{}
		_ = json.Unmarshal([]byte(todo.Config), &c)
		c.IsDefault = true
		c.Role = "state"
		if c.NextGroupID == "" {
			c.NextGroupID = doing.ID
		}
		i.dst.Model(todo).Update("config", jsonCfg(c))
	}
	i.stateDone = *done
	i.stateDoing = *doing
	i.stateTodo = *todo
	_ = myday
	return nil
}

func (i *importer) run(username string) error {
	user, err := i.sourceUser(username)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(i.uploadDir, 0o755); err != nil {
		return err
	}
	var projects []vProject
	if err := i.src.Table("projects").
		Where("owner_id = ? AND deleted_at IS NULL", user.ID).
		Order("position ASC").Find(&projects).Error; err != nil {
		return err
	}
	palette := []string{"#5b6ee1", "#db7c4c", "#3f8f76", "#b06a9f", "#c29a3b", "#6d7f8c", "#b35d5d", "#6f61c7"}
	for idx, p := range projects {
		group, err := i.ensureProjectGroup(p, idx, palette[idx%len(palette)])
		if err != nil {
			return err
		}
		i.stats.Projects++
		var tasks []vTask
		if err := i.src.Table("tasks").
			Where("project_id = ? AND deleted_at IS NULL", p.ID).
			Order(`"index" ASC, id ASC`).Find(&tasks).Error; err != nil {
			return err
		}
		for _, vt := range tasks {
			if strings.HasPrefix(vt.Title, "Vicu preferences") {
				i.stats.Skipped++
				continue
			}
			if err := i.importTask(vt, group, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *importer) ensureProjectGroup(p vProject, idx int, fallbackColor string) (*model.TaskGroup, error) {
	key := fmt.Sprintf("%s#project:%d", i.sourceURL, p.ID)
	var groups []model.TaskGroup
	if err := i.dst.Find(&groups).Error; err != nil {
		return nil, err
	}
	for j := range groups {
		c := model.GroupConfig{}
		_ = json.Unmarshal([]byte(groups[j].Config), &c)
		if c.ImportKey == key {
			return &groups[j], nil
		}
	}
	color := strings.TrimSpace(p.HexColor)
	if color == "" {
		color = fallbackColor
	}
	order := fmt.Sprintf("%012d", 1000+idx*1000)
	name := strings.TrimSpace(p.Title)
	if name == "" {
		name = fmt.Sprintf("Vikunja List %d", p.ID)
	}
	g, err := i.createGroup(name, "list", order, model.GroupConfig{
		Color: color, Icon: "layers", ImportKey: key,
	})
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (i *importer) importTask(vt vTask, project *model.TaskGroup, p vProject) error {
	key := fmt.Sprintf("%s#task:%d", i.sourceURL, vt.ID)
	var existing int64
	if err := i.dst.Model(&model.Task{}).Where("import_key = ?", key).Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	note, subtasks := parseDescription(vt.Description)
	created := parseVTime(vt.Created, i.loc)
	updated := parseVTime(vt.Updated, i.loc)
	if updated.Before(created) {
		updated = created
	}
	subJSON, _ := json.Marshal(subtasks)
	task := &model.Task{
		ID: uuid.NewString(), Title: strings.TrimSpace(vt.Title), Note: note,
		Subtasks: string(subJSON), ImportKey: key, CreatedAt: created, UpdatedAt: updated,
	}
	if task.Title == "" {
		task.Title = "Untitled Task"
	}
	err := i.dst.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(task).Error; err != nil {
			return err
		}
		order := fmt.Sprintf("%012d", (vt.Index+1)*1000)
		if err := tx.Create(&model.TaskGroupMembership{
			TaskID: task.ID, GroupID: project.ID, SortOrder: order, JoinedAt: created,
		}).Error; err != nil {
			return err
		}
		state := i.stateTodo
		if vt.Done == 1 {
			state = i.stateDone
		}
		if err := tx.Create(&model.TaskGroupMembership{
			TaskID: task.ID, GroupID: state.ID, SortOrder: order, JoinedAt: updated,
		}).Error; err != nil {
			return err
		}
		if err := i.addLog(tx, task.ID, "imported", map[string]interface{}{
			"source": "vikunja", "source_url": i.sourceURL,
			"source_task_id": vt.ID, "source_project_id": p.ID,
			"source_project": p.Title,
		}, created); err != nil {
			return err
		}
		if err := i.addLog(tx, task.ID, "group_added", map[string]interface{}{
			"group_id": project.ID, "group_name": project.Name, "source": "vikunja",
		}, created); err != nil {
			return err
		}
		if err := i.addLog(tx, task.ID, "group_added", map[string]interface{}{
			"group_id": state.ID, "group_name": state.Name, "source": "vikunja",
		}, updated); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	i.stats.Tasks++
	i.stats.Subtasks += len(subtasks)
	if err := i.importAttachments(txOrDb(i.dst), task, vt.ID); err != nil {
		return err
	}
	return nil
}

// txOrDb keeps attachment imports readable while they run outside the task
// transaction (copied files are not transactional anyway).
func txOrDb(db *gorm.DB) *gorm.DB { return db }

func (i *importer) addLog(tx *gorm.DB, taskID, event string, payload map[string]interface{}, at time.Time) error {
	b, _ := json.Marshal(payload)
	return tx.Create(&model.TaskChangeLog{
		ID: uuid.NewString(), TaskID: taskID, EventType: event,
		Payload: string(b), OccurredAt: at,
	}).Error
}

func (i *importer) importAttachments(db *gorm.DB, task *model.Task, sourceTaskID int) error {
	var atts []vAttachment
	if err := i.src.Table("task_attachments AS ta").
		Select("ta.id, ta.task_id, ta.file_id, ta.created, f.name, f.mime, f.size").
		Joins("JOIN files f ON f.id = ta.file_id").
		Where("ta.task_id = ?", sourceTaskID).
		Order("ta.id ASC").Find(&atts).Error; err != nil {
		return err
	}
	for _, a := range atts {
		srcPath := filepath.Join(i.filesDir, strconv.Itoa(a.FileID))
		sf, err := os.Open(srcPath)
		if err != nil {
			i.stats.Missing++
			continue
		}
		ext := strings.ToLower(filepath.Ext(a.FileName))
		if len(ext) > 16 {
			ext = ""
		}
		stored := uuid.NewString() + ext
		dstPath := filepath.Join(i.uploadDir, stored)
		df, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if err != nil {
			sf.Close()
			return err
		}
		written, copyErr := io.Copy(df, sf)
		sf.Close()
		closeErr := df.Close()
		if copyErr != nil || closeErr != nil {
			os.Remove(dstPath)
			return fmt.Errorf("copy attachment %d: %v", a.ID, firstErr(copyErr, closeErr))
		}
		mime := strings.TrimSpace(a.Mime)
		if mime == "" {
			mime = "application/octet-stream"
		}
		uploaded := parseVTime(a.Created, i.loc)
		row := &model.TaskAttachment{
			ID: uuid.NewString(), TaskID: task.ID, FileName: a.FileName,
			FilePath: stored, MimeType: mime, FileSize: written, UploadedAt: uploaded,
		}
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(row).Error; err != nil {
				return err
			}
			return i.addLog(tx, task.ID, "attachment_added", map[string]interface{}{
				"attachment_id": row.ID, "file_name": row.FileName, "file_size": row.FileSize,
				"source": "vikunja", "source_file_id": a.FileID,
			}, uploaded)
		})
		if err != nil {
			os.Remove(dstPath)
			return err
		}
		i.stats.Attachments++
	}
	return nil
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func parseVTime(value string, loc *time.Location) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Now().In(loc)
	}
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return t.In(loc)
		}
	}
	return time.Now().In(loc)
}

func parseDescription(description string) (string, []model.Subtask) {
	description = strings.ReplaceAll(description, "\r\n", "\n")
	description = strings.ReplaceAll(description, "\r", "\n")
	description = commentRe.ReplaceAllString(description, "")
	lines := strings.Split(description, "\n")
	subtasks := []model.Subtask{}
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		m := checkboxRe.FindStringSubmatch(line)
		if m != nil {
			title := strings.TrimSpace(m[2])
			if title != "" {
				subtasks = append(subtasks, model.Subtask{Title: title, Done: strings.EqualFold(m[1], "x")})
			}
			continue
		}
		kept = append(kept, line)
	}
	note := strings.TrimSpace(strings.Join(kept, "\n"))
	for strings.Contains(note, "\n\n\n") {
		note = strings.ReplaceAll(note, "\n\n\n", "\n\n")
	}
	return note, subtasks
}
