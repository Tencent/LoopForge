package httpapi

import (
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// Fork: releases of this fork (ghcr.io/goodloris/loopforge), not upstream Tencent/LoopForge.
const platformGitHubReleaseAPI = "https://api.github.com/repos/goodloris/LoopForge/releases/latest"
const platformGitHubReleasePage = "https://github.com/goodloris/LoopForge/releases/tag/"

type platformRelease struct {
	Version string `json:"version"`
	Date    string `json:"date,omitempty"`
	URL     string `json:"url"`
}

type platformReleaseCache struct {
	sync.Mutex
	client     *http.Client
	release    platformRelease
	until      time.Time
	refreshing bool
}

var platformReleases = &platformReleaseCache{client: &http.Client{
	Timeout: 4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}}

func (s *Server) platformRelease(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	current := studioVersion()
	if current == "" || os.Getenv("LOOPFORGE_RELEASE_CHECK") == "0" || os.Getenv("LOOPFORGE_OFFLINE") == "1" || !s.isPlatformAdmin(c.Request) {
		c.JSON(http.StatusOK, gin.H{})
		return
	}
	latest, checking := platformReleases.latest()
	if platformReleaseIsNewer(current, latest.Version) {
		c.JSON(http.StatusOK, latest)
		return
	}
	if checking {
		c.JSON(http.StatusOK, gin.H{"checking": true})
		return
	}
	c.JSON(http.StatusOK, gin.H{})
}

func (cache *platformReleaseCache) latest() (platformRelease, bool) {
	cache.Lock()
	latest := cache.release
	startRefresh := !cache.refreshing && !time.Now().Before(cache.until)
	if startRefresh {
		cache.refreshing = true
	}
	checking := cache.refreshing
	cache.Unlock()
	if startRefresh {
		go cache.refresh()
	}
	return latest, checking
}

func (cache *platformReleaseCache) refresh() {
	latest := fetchPlatformRelease(cache.client, platformGitHubReleaseAPI)
	cache.Lock()
	defer cache.Unlock()
	cache.refreshing = false
	if latest.Version == "" {
		cache.until = time.Now().Add(15 * time.Minute)
		return
	}
	cache.release = latest
	cache.until = time.Now().Add(6 * time.Hour)
}

func fetchPlatformRelease(client *http.Client, endpoint string) platformRelease {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return platformRelease{}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LoopForge release check")
	resp, err := client.Do(req)
	if err != nil {
		return platformRelease{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return platformRelease{}
	}
	var release struct {
		Tag        string    `json:"tag_name"`
		Published  time.Time `json:"published_at"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 512<<10)).Decode(&release) != nil || release.Draft || release.Prerelease || !isStablePlatformRelease(release.Tag) {
		return platformRelease{}
	}
	result := platformRelease{Version: release.Tag, URL: platformGitHubReleasePage + release.Tag}
	if !release.Published.IsZero() {
		result.Date = release.Published.UTC().Format(time.DateOnly)
	}
	return result
}

func isStablePlatformRelease(version string) bool {
	return studioReleaseVersion.MatchString(version) && !strings.Contains(version, "-")
}

func platformReleaseIsNewer(current, latest string) bool {
	if !studioReleaseVersion.MatchString(current) || !isStablePlatformRelease(latest) {
		return false
	}
	base, _, prerelease := strings.Cut(current, "-")
	currentParts := strings.Split(base[1:], ".")
	latestParts := strings.Split(latest[1:], ".")
	for i, currentPart := range currentParts {
		a := strings.TrimLeft(latestParts[i], "0")
		b := strings.TrimLeft(currentPart, "0")
		if order := cmp.Compare(len(a), len(b)); order != 0 {
			return order > 0
		}
		if a != b {
			return a > b
		}
	}
	return prerelease
}
