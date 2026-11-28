package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"mytodo/internal/auth"
	"mytodo/internal/config"
	"mytodo/internal/handler"
	"mytodo/internal/middleware"
	"mytodo/internal/model"
	"mytodo/internal/repo"
	"mytodo/internal/seed"
	"mytodo/internal/service"
)

func main() {
	cfg := config.Load()
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.Local
	}
	time.Local = loc
	gin.SetMode(gin.ReleaseMode)

	db, err := model.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.SeedDemo {
		if err := seed.Run(db, cfg.UploadDir, loc); err != nil {
			log.Fatal(err)
		}
	}

	authMgr, err := auth.New(db, auth.Config{
		CookieName: cfg.SessionCookie, TTL: cfg.SessionTTL, CookieSecure: cfg.CookieSecure,
	})
	if err != nil {
		log.Fatal(err)
	}
	created, err := authMgr.EnsureAdmin(cfg.AuthUsername, cfg.AdminPassword)
	if err != nil {
		log.Fatal("auth bootstrap: ", err)
	}
	if created {
		log.Printf("created local account %q; password source: ADMIN_PASSWORD", auth.NormalizeUsername(cfg.AuthUsername))
	}

	svc := service.New(repo.New(db), cfg.UploadDir, loc, cfg.NotifyWebhookURL)
	if err := svc.EnsureFlows(); err != nil {
		log.Fatal("flow bootstrap: ", err)
	}
	h := handler.New(svc)
	authH := handler.NewAuth(authMgr)

	r := gin.New()
	r.MaxMultipartMemory = 32 << 20
	trusted := []string{}
	for _, p := range strings.Split(cfg.TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			trusted = append(trusted, p)
		}
	}
	if err := r.SetTrustedProxies(trusted); err != nil {
		log.Printf("trusted proxies: %v", err)
	}
	r.Use(gin.Recovery(), middleware.RequestLogger(), middleware.SecurityHeaders(), middleware.BodyLimit(), middleware.CORS(cfg.CORSAllowOrigin))
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().In(loc), "version": "1.1.0"})
	})

	api := r.Group("/api/v1")
	api.POST("/auth/login", authH.Login)

	protected := api.Group("")
	protected.Use(middleware.Auth(authMgr, cfg.APIToken, cfg.SessionCookie))
	{
		protected.GET("/auth/me", authH.Me)
		protected.POST("/auth/logout", authH.Logout)
		protected.POST("/auth/password", authH.ChangePassword)

		protected.GET("/groups", h.ListGroups)
		protected.GET("/groups/:id", h.GetGroup)
		protected.POST("/groups", h.CreateGroup)
		protected.POST("/groups/ensure", h.EnsureGroup)
		protected.PUT("/groups/flow", h.SetFlow)
		protected.GET("/flows", h.GetFlows)
		protected.PUT("/flows", h.SaveFlows)
		protected.GET("/context-menu", h.GetMenuConfig)
		protected.PUT("/context-menu", h.SaveMenuConfig)
		protected.PATCH("/groups/:id", h.UpdateGroup)
		protected.DELETE("/groups/:id", h.DeleteGroup)
		protected.GET("/groups/:id/suggestions", h.Suggestions)
		protected.GET("/groups/:id/tasks", h.GroupTasks)

		protected.GET("/tasks", h.ListTasks)
		protected.POST("/tasks", h.CreateTask)
		protected.GET("/tasks/:id", h.GetTask)
		protected.PATCH("/tasks/:id", h.UpdateTask)
		protected.DELETE("/tasks/:id", h.DeleteTask)
		protected.POST("/tasks/:id/advance", h.AdvanceTask)
		protected.POST("/tasks/:id/revert", h.RevertTask)
		protected.POST("/tasks/:id/move", h.MoveTask)
		protected.POST("/tasks/:id/drop-group", h.DropTaskGroup)
		protected.POST("/tasks/:id/groups/:group_id", h.AddTaskGroup)
		protected.DELETE("/tasks/:id/groups/:group_id", h.RemoveTaskGroup)
		protected.PATCH("/tasks/:id/groups/:group_id/sort", h.UpdateTaskSort)
		protected.POST("/tasks/:id/attachments", h.UploadAttachment)
		protected.GET("/tasks/:id/logs", h.Logs)

		protected.GET("/attachments/:id", h.GetAttachment)
		protected.DELETE("/attachments/:id", h.DeleteAttachment)

		protected.GET("/notifications", h.Notifications)
		protected.POST("/notifications/read", h.ReadNotifications)
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.BindAddr, cfg.Port),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("p2611001 api listening on http://%s (auth=session, bearer=%v)", srv.Addr, cfg.APIToken != "")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stopBackground := make(chan struct{})
	go func() {
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case <-timer.C:
			svc.SchedulerTick()
			authMgr.CleanupExpired()
		case <-stopBackground:
			return
		}
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		authTicker := time.NewTicker(1 * time.Hour)
		defer authTicker.Stop()
		for {
			select {
			case <-ticker.C:
				svc.SchedulerTick()
			case <-authTicker.C:
				authMgr.CleanupExpired()
			case <-stopBackground:
				return
			}
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	close(stopBackground)
	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		fmt.Println("server shutdown:", err)
	}
}
