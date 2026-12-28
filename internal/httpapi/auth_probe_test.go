package httpapi

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TestProbeAndRunnerIdentityQueries(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	db, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	client := auth.NewClient(auth.Config{SessionSecret: t.TempDir()})
	signed, err := client.SignUser(&auth.User{LoginName: "probe", AuthTime: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	d := &deps{repo: db, authClient: client}
	s := &Server{deps: d}
	h := &runnersHandlers{deps: d}
	router := gin.New()
	router.Use((&tokenHandlers{deps: d}).userAccessAuth())
	router.GET("/api/health", s.health)
	router.GET("/runners/health", s.health)
	router.POST("/runners/heartbeat", h.runnerHeartbeat)
	router.POST("/api/runners/tasks/:id/start", h.runnerTaskStart)
	router.GET("/api/runners", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.POST("/api/runners/tasks/:id/cancel", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	var tables []string
	if err := db.DB.Callback().Query().Before("gorm:query").Register("probe_tables", func(tx *gorm.DB) {
		tables = append(tables, tx.Statement.Table)
	}); err != nil {
		t.Fatal(err)
	}
	// Cookie sessions use Raw().Scan(), which runs through the row callback.
	if err := db.DB.Callback().Row().Before("gorm:row").Register("probe_rows", func(tx *gorm.DB) {
		tables = append(tables, "raw")
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, credential string
		status                   int
		tables                   []string
	}{
		{"GET", "/api/health", "cookie", 200, nil},
		{"GET", "/api/health?ready=1", "afp_invalid", 200, nil},
		{"GET", "/runners/health", "afr_invalid", 200, nil},
		{"GET", "/runners/health?ready=1", "cookie", 200, nil},
		{"POST", "/runners/heartbeat", "afr_invalid", 401, []string{"runners"}},
		{"POST", "/api/runners/tasks/task/start", "afr_invalid", 401, []string{"runners"}},
		{"GET", "/api/runners", "cookie", 204, []string{"raw"}},
		{"GET", "/api/runners", "afp_invalid", 401, []string{"api_tokens"}},
		{"POST", "/api/runners/tasks/task/cancel", "afr_invalid", 401, []string{"api_tokens"}},
	} {
		tables = nil
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.credential == "cookie" {
			req.AddCookie(&http.Cookie{Name: authCookieName, Value: signed})
		} else {
			req.Header.Set("Authorization", "Bearer "+tc.credential)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.status || !slices.Equal(tables, tc.tables) {
			t.Errorf("%s %s: status %d queries %v, want %d %v", tc.method, tc.path, rec.Code, tables, tc.status, tc.tables)
		}
	}
}

func TestHealthStillRequiresConfiguredBasicAuth(t *testing.T) {
	d := &deps{}
	router := gin.New()
	router.Use((&tokenHandlers{deps: d}).userAccessAuth(), basicAuth("operator", "test-only"))
	router.GET("/api/health", (&Server{deps: d}).health)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("health without Basic Auth returned %d", rec.Code)
	}
}
