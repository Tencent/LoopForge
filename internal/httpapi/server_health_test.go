package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func TestReadinessReflectsDatabaseAvailability(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	server := &Server{deps: &deps{repo: store}}
	router := gin.New()
	router.GET("/api/health", server.health)
	check := func(path string, want int) {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Fatalf("%s returned %d, want %d", path, response.Code, want)
		}
	}
	check("/api/health?ready=1", http.StatusOK)
	store.Close()
	check("/api/health?ready=1", http.StatusServiceUnavailable)
	check("/api/health", http.StatusOK)
}
