package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCLIInstallerReportsBytesBeforeTheDownloadFinishes(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		length string
		total  int64
	}{{"known size", "6", 6}, {"unknown size", "", 0}} {
		t.Run(scenario.name, func(t *testing.T) {
			release := make(chan struct{})
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if scenario.length != "" {
					w.Header().Set("Content-Length", scenario.length)
				}
				_, _ = w.Write([]byte("abc"))
				w.(http.Flusher).Flush()
				select {
				case <-release:
					_, _ = w.Write([]byte("def"))
				case <-r.Context().Done():
				}
			}))
			defer server.Close()
			saved := cliInstallerHTTP
			cliInstallerHTTP = server.Client()
			t.Cleanup(func() { cliInstallerHTTP = saved })

			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			var out strings.Builder
			var partial, latest CLIInstallProgress
			err := fetchCLIInstaller(ctx, server.URL, &out, func(progress CLIInstallProgress) {
				latest = progress
				if progress.DownloadedBytes == 3 {
					partial = progress
					close(release)
				}
			})
			if err != nil || out.String() != "abcdef" {
				t.Fatalf("downloaded %q: %v", out.String(), err)
			}
			if partial.Phase != CLIInstallDownloading || partial.TotalBytes != scenario.total ||
				latest.DownloadedBytes != 6 || latest.TotalBytes != scenario.total {
				t.Fatalf("progress during and after transfer: %+v, %+v", partial, latest)
			}
		})
	}
}
