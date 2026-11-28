package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"mytodo/internal/model"
	"mytodo/internal/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func fail(c *gin.Context, err error) {
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		body := gin.H{"error": appErr.Code, "message": appErr.Message}
		if appErr.Options != nil {
			body["options"] = appErr.Options
		}
		c.JSON(appErr.Status, body)
		return
	}
	log.Printf("internal error: %v", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "INTERNAL_ERROR", "message": "Internal server error"})
}

func ok(c *gin.Context, data interface{})      { c.JSON(http.StatusOK, gin.H{"data": data}) }
func created(c *gin.Context, data interface{}) { c.JSON(http.StatusCreated, gin.H{"data": data}) }

func (h *Handler) ListGroups(c *gin.Context) {
	groups, err := h.svc.ListGroups()
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"groups": groups})
}

func (h *Handler) GetGroup(c *gin.Context) {
	view, err := h.svc.GetGroup(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"group": view})
}

func (h *Handler) CreateGroup(c *gin.Context) {
	var in service.CreateGroupInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, _, err := h.svc.CreateGroup(in)
	if err != nil {
		fail(c, err)
		return
	}
	created(c, gin.H{"group": view})
}

func (h *Handler) EnsureGroup(c *gin.Context) {
	var in service.EnsureGroupInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, err := h.svc.EnsureGroup(in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"group": view})
}

func (h *Handler) UpdateGroup(c *gin.Context) {
	var in service.UpdateGroupInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, err := h.svc.UpdateGroup(c.Param("id"), in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"group": view})
}

func (h *Handler) DeleteGroup(c *gin.Context) {
	cascade, _ := strconv.ParseBool(c.DefaultQuery("cascade", "false"))
	res, err := h.svc.DeleteGroup(c.Param("id"), cascade)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) SetFlow(c *gin.Context) {
	var in struct {
		GroupIDs []string `json:"group_ids"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	groups, err := h.svc.SetFlow(in.GroupIDs)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"groups": groups})
}

func (h *Handler) Suggestions(c *gin.Context) {
	res, err := h.svc.Suggestions(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) ListTasks(c *gin.Context) {
	views, err := h.svc.ListTasks(c.Query("q"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"tasks": views})
}

func (h *Handler) GroupTasks(c *gin.Context) {
	include, _ := strconv.ParseBool(c.DefaultQuery("include_children", "false"))
	res, err := h.svc.GroupTasks(c.Param("id"), include)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) CreateTask(c *gin.Context) {
	var in service.CreateTaskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, err := h.svc.CreateTask(in)
	if err != nil {
		fail(c, err)
		return
	}
	created(c, gin.H{"task": view})
}

func (h *Handler) GetTask(c *gin.Context) {
	view, err := h.svc.GetTask(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) UpdateTask(c *gin.Context) {
	var in service.UpdateTaskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, err := h.svc.UpdateTask(c.Param("id"), in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) DeleteTask(c *gin.Context) {
	res, err := h.svc.DeleteTask(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, *res)
}

func (h *Handler) AdvanceTask(c *gin.Context) {
	var in struct {
		NextGroupID string `json:"next_group_id"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&in); err != nil {
			c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
			return
		}
	}
	view, err := h.svc.AdvanceTask(c.Param("id"), in.NextGroupID)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) RevertTask(c *gin.Context) {
	var in struct {
		PreviousGroupID string `json:"previous_group_id"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&in); err != nil {
			c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
			return
		}
	}
	view, err := h.svc.RevertTask(c.Param("id"), in.PreviousGroupID)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) DropTaskGroup(c *gin.Context) {
	var in service.DropTaskGroupInput
	if err := c.ShouldBindJSON(&in); err != nil || in.TargetGroupID == "" {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Missing source_group_id or target_group_id"})
		return
	}
	task, operation, err := h.svc.DropTaskGroup(c.Param("id"), in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": task, "operation": operation})
}

func (h *Handler) MoveTask(c *gin.Context) {
	var in service.MoveTaskInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, err := h.svc.MoveTask(c.Param("id"), in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) AddTaskGroup(c *gin.Context) {
	view, err := h.svc.AddTaskGroup(c.Param("id"), c.Param("group_id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) RemoveTaskGroup(c *gin.Context) {
	view, err := h.svc.RemoveTaskGroup(c.Param("id"), c.Param("group_id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) UpdateTaskSort(c *gin.Context) {
	var in struct {
		SortOrder string `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid request body"})
		return
	}
	view, err := h.svc.UpdateTaskSort(c.Param("id"), c.Param("group_id"), in.SortOrder)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"task": view})
}

func (h *Handler) UploadAttachment(c *gin.Context) {
	if _, err := h.svc.Repo().GetTask(c.Param("id")); err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND", "message": "Task not found"})
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(400, gin.H{"error": "MISSING_FILE", "message": "Please select a file to upload"})
		return
	}
	src, err := file.Open()
	if err != nil {
		c.JSON(500, gin.H{"error": "FILE_ERROR", "message": "Unable to read uploaded file"})
		return
	}
	defer src.Close()
	mimeType := file.Header.Get("Content-Type")
	view, err := h.svc.UploadAttachment(c.Param("id"), file.Filename, mimeType, file.Size, src)
	if err != nil {
		fail(c, err)
		return
	}
	created(c, gin.H{"task": view})
}

func (h *Handler) GetAttachment(c *gin.Context) {
	a, err := h.svc.AttachmentPath(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	diskPath, err := h.svc.AttachmentDiskPath(a)
	if err != nil {
		fail(c, err)
		return
	}
	disposition := "attachment"
	if strings.HasPrefix(strings.ToLower(a.MimeType), "image/") || strings.HasPrefix(strings.ToLower(a.MimeType), "text/plain") {
		disposition = "inline"
	}
	c.Header("Content-Type", a.MimeType)
	c.Header("Content-Disposition", disposition+`; filename="`+strings.ReplaceAll(a.FileName, `"`, "")+`"`)
	c.File(diskPath)
}

func (h *Handler) DeleteAttachment(c *gin.Context) {
	res, err := h.svc.DeleteAttachment(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) GetMenuConfig(c *gin.Context) {
	res, err := h.svc.GetMenuConfig()
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) SaveMenuConfig(c *gin.Context) {
	var in service.MenuConfig
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid context menu JSON in request body"})
		return
	}
	res, err := h.svc.SaveMenuConfig(&in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) GetFlows(c *gin.Context) {
	res, err := h.svc.GetFlowConfig()
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) SaveFlows(c *gin.Context) {
	var in service.FlowConfigInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(400, gin.H{"error": "INVALID_JSON", "message": "Invalid flow JSON in request body"})
		return
	}
	res, err := h.svc.SaveFlowConfig(&in)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) Logs(c *gin.Context) {
	logs, err := h.svc.Logs(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"logs": logs})
}

func (h *Handler) Notifications(c *gin.Context) {
	items, err := h.svc.ListNotifications()
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"notifications": items})
}

func (h *Handler) ReadNotifications(c *gin.Context) {
	var in struct {
		IDs []string `json:"ids"`
	}
	_ = c.ShouldBindJSON(&in)
	if err := h.svc.MarkNotificationsRead(in.IDs); err != nil {
		fail(c, err)
		return
	}
	ok(c, gin.H{"read": true})
}

var _ = model.Task{}
