// Package update checks the public GitHub release without downloading or installing it.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"golang.org/x/mod/semver"
)

const (
	latestAPI   = "https://api.github.com/repos/bypanghu/shell/releases/latest"
	ReleasePage = "https://github.com/bypanghu/shell/releases/tag/"
)

type Result struct {
	Tag   string // Empty if there is no published release.
	Newer bool
}

// Check takes the bundled MyGo application version (without the tag's leading v).
// A plain go build has no version; in that case only the latest tag is reported.
func Check(ctx context.Context, version string) (Result, error) {
	return check(ctx, &http.Client{Timeout: 10 * time.Second}, latestAPI, version)
}

func check(ctx context.Context, client *http.Client, endpoint, version string) (Result, error) {
	current := "v" + version
	if version != "" && !semver.IsValid(current) {
		return Result{}, fmt.Errorf("当前版本号无效：%q", version)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Cyros-Shell")
	res, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound:
		return Result{}, nil
	case http.StatusOK:
	default:
		return Result{}, fmt.Errorf("GitHub 返回 HTTP %d", res.StatusCode)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release); err != nil {
		return Result{}, fmt.Errorf("无法读取 GitHub 发行信息：%w", err)
	}
	if !semver.IsValid(release.Tag) {
		return Result{}, fmt.Errorf("GitHub 发行标签不是有效的版本号")
	}
	return Result{Tag: release.Tag, Newer: version != "" && semver.Compare(release.Tag, current) > 0}, nil
}
