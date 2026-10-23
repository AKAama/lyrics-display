package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

const (
	latestReleaseAPI = "https://api.github.com/repos/AKAama/lyrics-display/releases/latest"
	releasesURL      = "https://github.com/AKAama/lyrics-display/releases"
	updateInterval   = 24 * time.Hour
)

var (
	errNoRelease   = errors.New("no stable release available")
	versionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?(?:\+[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?$`)
)

type releaseVersion struct {
	numbers [3]uint64
	preview bool
}

func parseReleaseVersion(value string) (releaseVersion, bool) {
	var v releaseVersion
	match := versionPattern.FindStringSubmatch(value)
	if match == nil {
		return v, false
	}
	for i := range v.numbers {
		n, err := strconv.ParseUint(match[i+1], 10, 64)
		if err != nil {
			return v, false
		}
		v.numbers[i] = n
	}
	v.preview = match[4] != ""
	return v, true
}

// Only recommend stable releases. A development build without a version has
// unknown precedence and must never be reported as up to date or out of date.
func isNewerRelease(current, latest string) bool {
	old, oldOK := parseReleaseVersion(current)
	next, nextOK := parseReleaseVersion(latest)
	if !oldOK || !nextOK || next.preview {
		return false
	}
	for i := range old.numbers {
		if next.numbers[i] != old.numbers[i] {
			return next.numbers[i] > old.numbers[i]
		}
	}
	return old.preview
}

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func fetchLatestRelease(ctx context.Context, client *http.Client, endpoint string) (githubRelease, error) {
	var release githubRelease
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return release, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "lyrics-display/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return release, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return release, errNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return release, fmt.Errorf("GitHub returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return release, err
	}
	v, ok := parseReleaseVersion(release.Tag)
	if !ok {
		return release, fmt.Errorf("unsupported release version %q", release.Tag)
	}
	if release.Draft || release.Prerelease || v.preview {
		return release, errNoRelease
	}
	return release, nil
}

func releasePage(tag string) string {
	v, ok := parseReleaseVersion(tag)
	if !ok || v.preview {
		return releasesURL
	}
	return releasesURL + "/tag/" + url.PathEscape(tag)
}

func (a *app) watchUpdates(ctx context.Context) {
	// Give initial connection and permission prompts time before checking updates.
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if a.currentConfig().CheckUpdates {
				a.checkUpdates(ctx, false)
			}
			timer.Reset(time.Minute)
		}
	}
}

func (a *app) checkUpdates(ctx context.Context, manual bool) {
	if !a.updateMu.TryLock() {
		return
	}
	defer a.updateMu.Unlock()
	_, knownVersion := parseReleaseVersion(version)
	if !manual && !knownVersion {
		return
	}
	state, err := a.experience.load()
	if err != nil {
		a.logger.Printf("load update state: %v", err)
	}
	if !manual && time.Since(state.LastUpdateCheck) < updateInterval {
		if isNewerRelease(version, state.LatestVersion) {
			a.showReleaseUpdate(githubRelease{Tag: state.LatestVersion}, state, false)
		}
		return
	}
	// Also throttle failed background attempts within this session.
	if !manual && time.Since(a.lastUpdateAttempt) < time.Hour {
		return
	}
	a.lastUpdateAttempt = time.Now()
	a.updateItem.SetTitle("正在检查更新…")
	release, err := fetchLatestRelease(ctx, &http.Client{Timeout: 10 * time.Second}, latestReleaseAPI)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		a.logger.Printf("check updates: %v", err)
		a.updateItem.SetTitle("检查更新（上次未成功）…")
		if manual {
			message := "暂时无法连接 GitHub，请稍后重试。也可以直接打开版本页面查看。"
			if errors.Is(err, errNoRelease) {
				message = "目前没有可用的正式版本。可以打开版本页面查看。"
			}
			a.dialogMu.Lock()
			if showAppDialog("未能完成更新检查", message, "打开版本页面", "稍后", "") == 0 {
				a.openExternal(releasesURL)
			}
			a.dialogMu.Unlock()
		}
		return
	}
	if err := a.experience.update(func(s *experienceState) {
		s.LastUpdateCheck = time.Now()
		s.LatestVersion = release.Tag
	}); err != nil {
		a.logger.Printf("save update check: %v", err)
	}
	if !knownVersion {
		a.updateItem.SetTitle("查看正式版本 " + release.Tag + "…")
		a.dialogMu.Lock()
		defer a.dialogMu.Unlock()
		if showAppDialog("当前为开发构建", "当前构建没有可比较的版本号。最新正式版为 "+release.Tag+"。", "打开版本页面", "稍后", "") == 0 {
			a.openExternal(releasePage(release.Tag))
		}
		return
	}
	if !isNewerRelease(version, release.Tag) {
		a.updateItem.SetTitle("检查更新…")
		if manual {
			a.dialogMu.Lock()
			showAppDialog("没有可用的新版本", "当前版本："+version+"\n最新正式版："+release.Tag, "知道了", "", "")
			a.dialogMu.Unlock()
		}
		return
	}
	a.showReleaseUpdate(release, state, manual)
}

func (a *app) showReleaseUpdate(release githubRelease, state experienceState, manual bool) {
	a.updateItem.SetTitle("发现新版本 " + release.Tag + "…")
	if !manual && state.NotifiedVersion == release.Tag {
		return
	}
	// Don't stack an automatic update prompt on top of permission help.
	if manual {
		a.dialogMu.Lock()
	} else if !a.dialogMu.TryLock() {
		return
	}
	defer a.dialogMu.Unlock()
	message := "当前版本：" + version + "\n新版本：" + release.Tag + "\n\n打开版本页面可查看更新说明并下载新版。"
	if a.serviceManaged {
		message += "\n使用 Homebrew 安装的用户，请执行 brew update && brew upgrade lyrics-display，然后重启服务。"
	}
	choice := showAppDialog("lyrics-display 有新版本", message, "前往更新", "稍后", "")
	if err := a.experience.update(func(s *experienceState) { s.NotifiedVersion = release.Tag }); err != nil {
		a.logger.Printf("save update reminder: %v", err)
	}
	if choice == 0 {
		a.openExternal(releasePage(release.Tag))
	}
}
