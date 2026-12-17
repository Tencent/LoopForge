package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var cliInstallerHTTP = &http.Client{
	Timeout: 45 * time.Second,
	CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if next.URL.Scheme != "https" || next.URL.User != nil || len(via) >= 10 {
			return errors.New("安装脚本下载必须使用 HTTPS")
		}
		return nil
	},
}

func installScriptCLI(ctx context.Context, spec onDemandCLI, home string, report CLIInstallReporter) (string, error) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		return "", errors.New("服务器上没有 bash，无法安装")
	}
	file, err := os.CreateTemp("", "loopforge-cli-installer-")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	downloadErr := downloadCLIInstaller(ctx, spec.InstallerURL, file, report)
	if err := errors.Join(downloadErr, file.Close()); err != nil {
		return "", fmt.Errorf("下载官方安装脚本失败：%w", err)
	}
	cmd := exec.CommandContext(ctx, bash, "-o", "pipefail", file.Name())
	cmd.Env = upsertEnv(os.Environ(), "HOME", home)
	report.phase(CLIInstallInstalling)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.New(installCommandError(ctx, err, out))
	}
	report.phase(CLIInstallVerifying)
	path := filepath.Join(home, ".local", "bin", spec.Binary)
	if !fileIsExecutable(path) {
		return "", fmt.Errorf("安装后没有找到可执行文件 %s", spec.Binary)
	}
	return path, nil
}

// Retry a failed transfer once, without keeping any bytes from that attempt.
func downloadCLIInstaller(ctx context.Context, url string, file *os.File, report CLIInstallReporter) error {
	err := fetchCLIInstaller(ctx, url, file, report)
	if err == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return fetchCLIInstaller(ctx, url, file, report)
}

func fetchCLIInstaller(ctx context.Context, url string, dst io.Writer, report CLIInstallReporter) error {
	report.phase(CLIInstallDownloading)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := cliInstallerHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("安装脚本下载失败（HTTP %d）", resp.StatusCode)
	}
	if report != nil {
		writer := &cliDownloadProgress{Writer: dst, total: max(resp.ContentLength, 0), report: report}
		writer.update()
		dst = writer
	}
	_, err = io.Copy(dst, resp.Body)
	return err
}

type cliDownloadProgress struct {
	io.Writer
	total, downloaded int64
	report            CLIInstallReporter
}

func (w *cliDownloadProgress) update() {
	w.report(CLIInstallProgress{
		Phase: CLIInstallDownloading, TotalBytes: w.total, DownloadedBytes: w.downloaded,
	})
}

func (w *cliDownloadProgress) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if n > 0 {
		w.downloaded += int64(n)
		w.update()
	}
	return n, err
}
