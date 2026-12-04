package runtime

type CLIInstallPhase string

const (
	CLIInstallWaiting     CLIInstallPhase = "waiting"
	CLIInstallPreparing   CLIInstallPhase = "preparing"
	CLIInstallDownloading CLIInstallPhase = "downloading"
	CLIInstallInstalling  CLIInstallPhase = "installing"
	CLIInstallVerifying   CLIInstallPhase = "verifying"
)

type CLIInstallProgress struct {
	Phase           CLIInstallPhase `json:"phase,omitempty"`
	DownloadedBytes int64           `json:"downloadedBytes,omitempty"`
	TotalBytes      int64           `json:"totalBytes,omitempty"`
}

type CLIInstallReporter func(CLIInstallProgress)

func (report CLIInstallReporter) phase(phase CLIInstallPhase) {
	if report != nil {
		report(CLIInstallProgress{Phase: phase})
	}
}
