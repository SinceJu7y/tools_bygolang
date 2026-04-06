package service

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	urlPattern    = regexp.MustCompile(`https?://[^\s]+`)
	douyinIDRegex = regexp.MustCompile(`/video/(\d+)`)
	tiktokIDRegex = regexp.MustCompile(`/video/(\d+)`)
)

// LinkParseResult 是短视频链接解析结果。
type LinkParseResult struct {
	Platform        string   `json:"platform"`
	InputURL        string   `json:"input_url"`
	ResolvedURL     string   `json:"resolved_url"`
	CanonicalURL    string   `json:"canonical_url"`
	Host            string   `json:"host"`
	VideoID         string   `json:"video_id"`
	IsShortLink     bool     `json:"is_short_link"`
	MatchedKeywords []string `json:"matched_keywords"`
	Notes           []string `json:"notes"`
}

// ParseShortVideoLink 提取并规范化抖音 / TikTok 链接。
func ParseShortVideoLink(rawText string) (LinkParseResult, error) {
	rawURL := extractURL(rawText)
	if rawURL == "" {
		return LinkParseResult{}, errors.New("未识别到有效链接")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return LinkParseResult{}, fmt.Errorf("链接格式不合法: %w", err)
	}

	resolvedURL := rawURL
	if isShortLinkHost(parsed.Host) {
		if finalURL, err := resolveURL(rawURL); err == nil && finalURL != "" {
			resolvedURL = finalURL
		}
	}

	canonicalURL, host, platform, videoID, notes := analyzeResolvedURL(resolvedURL)
	if platform == "unknown" {
		return LinkParseResult{}, errors.New("当前仅支持解析抖音和 TikTok 链接")
	}

	return LinkParseResult{
		Platform:        platform,
		InputURL:        rawURL,
		ResolvedURL:     resolvedURL,
		CanonicalURL:    canonicalURL,
		Host:            host,
		VideoID:         videoID,
		IsShortLink:     isShortLinkHost(parsed.Host),
		MatchedKeywords: detectKeywords(rawText),
		Notes:           notes,
	}, nil
}

func extractURL(rawText string) string {
	match := urlPattern.FindString(strings.TrimSpace(rawText))
	return strings.TrimRight(match, "。；;，,)")
}

func isShortLinkHost(host string) bool {
	host = strings.ToLower(host)
	switch host {
	case "v.douyin.com", "vm.tiktok.com", "vt.tiktok.com":
		return true
	default:
		return false
	}
}

func resolveURL(rawURL string) (string, error) {
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("redirect too many times")
			}
			return nil
		},
	}

	response, err := client.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	return response.Request.URL.String(), nil
}

func analyzeResolvedURL(rawURL string) (canonicalURL, host, platform, videoID string, notes []string) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", "", "unknown", "", []string{"解析跳转后的 URL 失败"}
	}

	host = strings.ToLower(parsed.Host)
	path := parsed.Path

	switch {
	case strings.Contains(host, "douyin.com"):
		platform = "douyin"
		videoID = findVideoID(path, douyinIDRegex)
		canonicalURL = buildCanonicalURL("https://www.douyin.com", videoID)
		notes = append(notes, "已识别为抖音链接")
	case strings.Contains(host, "tiktok.com"):
		platform = "tiktok"
		videoID = findVideoID(path, tiktokIDRegex)
		canonicalURL = buildCanonicalURL("https://www.tiktok.com", videoID)
		notes = append(notes, "已识别为 TikTok 链接")
	default:
		return rawURL, host, "unknown", "", []string{"当前链接不属于支持的平台"}
	}

	if videoID == "" {
		notes = append(notes, "未能从链接路径中提取视频 ID，可能是图文、合集或受平台跳转策略影响")
		canonicalURL = rawURL
	} else {
		notes = append(notes, "已成功提取视频 ID，可继续接入下载、入库或数据采集流程")
	}

	return canonicalURL, host, platform, videoID, notes
}

func findVideoID(path string, pattern *regexp.Regexp) string {
	matches := pattern.FindStringSubmatch(path)
	if len(matches) == 2 {
		return matches[1]
	}
	return ""
}

func buildCanonicalURL(baseURL, videoID string) string {
	if videoID == "" {
		return baseURL
	}
	return fmt.Sprintf("%s/video/%s", baseURL, videoID)
}

func detectKeywords(rawText string) []string {
	lower := strings.ToLower(rawText)
	keywords := make([]string, 0, 4)

	for _, candidate := range []string{"douyin", "抖音", "tiktok", "video"} {
		if strings.Contains(lower, candidate) {
			keywords = append(keywords, candidate)
		}
	}

	return keywords
}
