package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultGiteeRepoURL  = "https://gitee.com/coldestbow30654/goi-duel"
	DefaultGiteaRepoURL  = "https://git.blym.top/COLDESTBOW30654/goi-duel"
	DefaultGithubRepoURL = "https://github.com/COLDESTBOW30654/goi-duel"
)

var (
	sha256Re    = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
	digestShaRe = regexp.MustCompile(`sha256:([a-fA-F0-9]{64})`)
)

type ChangelogEntry struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Items   []string `json:"items"`
}

type DownloadOption struct {
	Label  string `json:"label"`
	Source string `json:"source"` // gitee | gitea | github | external
	Kind   string `json:"kind"`   // exe | zip | page
	URL    string `json:"url"`
	SHA256 string `json:"sha256,omitempty"`
}

type AppManifest struct {
	Version      string           `json:"version"`
	MinVersion   string           `json:"minVersion"`
	ForceUpdate  bool             `json:"forceUpdate"`
	SilentUpdate bool             `json:"silentUpdate"`
	ReleaseDate  string           `json:"releaseDate"`
	Notes        string           `json:"notes"`
	Changelog    []ChangelogEntry `json:"changelog"`
	DownloadURL  string           `json:"downloadUrl"`
	SHA256       string           `json:"sha256"`
	Downloads    []DownloadOption `json:"downloads"`
}

type VocabManifest struct {
	VocabVersion   string `json:"vocabVersion"`
	UpdatedAt      string `json:"updatedAt"`
	WordCount      int    `json:"wordCount"`
	Path           string `json:"path"`
	URL            string `json:"url"`
	SHA256         string `json:"sha256"`
	SilentEligible bool   `json:"silentEligible"`
	Notes          string `json:"notes"`
}

type AnnouncementItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Level    string `json:"level"` // info | important | urgent
	Pinned   bool   `json:"pinned"`
	Date     string `json:"date"`
	Content  string `json:"content"`
	LinkURL  string `json:"linkUrl,omitempty"`
	LinkText string `json:"linkText,omitempty"`
}

type AnnouncementsManifest struct {
	UpdatedAt string             `json:"updatedAt"`
	Items     []AnnouncementItem `json:"items"`
}

type UpdateCheckResult struct {
	Configured     bool             `json:"configured"`
	OK             bool             `json:"ok"`
	Source         string           `json:"source,omitempty"`
	ManifestURL    string           `json:"manifestUrl,omitempty"`
	CurrentVersion string           `json:"currentVersion"`
	LatestVersion  string           `json:"latestVersion,omitempty"`
	MinVersion     string           `json:"minVersion,omitempty"`
	HasUpdate      bool             `json:"hasUpdate"`
	ForceUpdate    bool             `json:"forceUpdate"`
	IsForced       bool             `json:"isForced"`
	SilentUpdate   bool             `json:"silentUpdate"`
	ReleaseDate    string           `json:"releaseDate,omitempty"`
	Notes          string           `json:"notes,omitempty"`
	Changelog      []ChangelogEntry `json:"changelog,omitempty"`
	DownloadURL    string           `json:"downloadUrl,omitempty"`
	SHA256         string           `json:"sha256,omitempty"`
	Downloads      []DownloadOption `json:"downloads,omitempty"`
	Superseded     bool             `json:"superseded,omitempty"`
	CheckedAt      string           `json:"checkedAt,omitempty"`
	Message        string           `json:"message,omitempty"`
	Error          string           `json:"error,omitempty"`
}

type UpdateProgress struct {
	Active        bool   `json:"active"`
	Stage         string `json:"stage"` // idle | checking | vocab_updating | downloading | extracting | ready | restarting | done | error
	Message       string `json:"message"`
	TargetVersion string `json:"targetVersion,omitempty"`
	ReceivedBytes int64  `json:"receivedBytes,omitempty"`
	TotalBytes    int64  `json:"totalBytes,omitempty"`
	Percent       int    `json:"percent,omitempty"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
}

func (s *Store) SetProgress(p UpdateProgress) {
	p.UpdatedAt = time.Now().Format("15:04:05")
	s.progMu.Lock()
	s.progress = p
	s.progMu.Unlock()
}

func (s *Store) GetProgress() UpdateProgress {
	s.progMu.RLock()
	p := s.progress
	s.progMu.RUnlock()
	if p.Stage == "" {
		p.Stage = "idle"
	}
	return p
}

type UpdateState struct {
	LastCheckedAt                 string             `json:"lastCheckedAt"`
	LastAppliedRemoteVocabVersion string             `json:"lastAppliedRemoteVocabVersion,omitempty"`
	LastAppCheck                  *UpdateCheckResult `json:"lastAppCheck,omitempty"`
	ForcedVersion string             `json:"forcedVersion,omitempty"`
	MinVersion    string             `json:"minVersion,omitempty"`
	ForcedNotes   string             `json:"forcedNotes,omitempty"`
	ForcedURL     string             `json:"forcedUrl,omitempty"`
	ForcedSHA256  string             `json:"forcedSha256,omitempty"`
	StagedVersion string             `json:"stagedVersion,omitempty"`
	StagedPath    string             `json:"stagedPath,omitempty"`
	StagedSHA256  string             `json:"stagedSha256,omitempty"`
	StagedKind    string             `json:"stagedKind,omitempty"`
	StagedAt      string             `json:"stagedAt,omitempty"`
	Announcements []AnnouncementItem `json:"announcements,omitempty"`
	AnnUpdatedAt  string             `json:"annUpdatedAt,omitempty"`
	Changelog     []ChangelogEntry   `json:"changelog,omitempty"`
}

type MirrorCandidate struct {
	Source string `json:"source"`
	URL    string `json:"url"`
}

type ParsedRepo struct {
	Source string `json:"source"`
	Origin string `json:"origin"`
	Owner  string `json:"owner"`
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
}

type ResolvedSourceURLs struct {
	Source          string `json:"source"`
	RepoURL         string `json:"repoUrl"`
	Branch          string `json:"branch"`
	AppManifest     string `json:"appManifest"`
	VocabManifest   string `json:"vocabManifest"`
	Announcements   string `json:"announcements"`
	Changelog       string `json:"changelog"`
	ReleasesAPI     string `json:"releasesApi"`
	ReleasesPageURL string `json:"releasesPageUrl"`
}

func parseRepoURL(source, raw, branch string) (ParsedRepo, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ParsedRepo{}, false
	}
	if strings.TrimSpace(branch) == "" {
		branch = "main"
	} else {
		branch = strings.TrimSpace(branch)
	}

	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return ParsedRepo{}, false
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 {
			return ParsedRepo{}, false
		}
		owner := parts[0]
		repo := strings.TrimSuffix(parts[1], ".git")
		if owner == "" || repo == "" {
			return ParsedRepo{}, false
		}
		return ParsedRepo{
			Source: source,
			Origin: u.Scheme + "://" + u.Host,
			Owner:  owner,
			Repo:   repo,
			Branch: branch,
		}, true
	}

	// Backward-compatible owner/repo shorthand
	parts := strings.Split(strings.Trim(raw, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ParsedRepo{}, false
	}
	origin := ""
	switch source {
	case "gitee":
		origin = "https://gitee.com"
	case "github":
		origin = "https://github.com"
	case "gitea":
		origin = "https://git.blym.top"
	default:
		return ParsedRepo{}, false
	}
	return ParsedRepo{
		Source: source,
		Origin: origin,
		Owner:  parts[0],
		Repo:   strings.TrimSuffix(parts[1], ".git"),
		Branch: branch,
	}, true
}

func normalizeRepoFullURL(source, raw, defaultURL string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultURL
	}
	if p, ok := parseRepoURL(source, raw, "main"); ok {
		return fmt.Sprintf("%s/%s/%s", p.Origin, p.Owner, p.Repo)
	}
	return raw
}

func (p ParsedRepo) RawURL(relPath string) string {
	relPath = strings.TrimPrefix(strings.TrimSpace(relPath), "/")
	switch p.Source {
	case "gitee":
		return fmt.Sprintf("%s/%s/%s/raw/%s/%s", p.Origin, p.Owner, p.Repo, p.Branch, relPath)
	case "gitea":
		return fmt.Sprintf("%s/%s/%s/raw/branch/%s/%s", p.Origin, p.Owner, p.Repo, p.Branch, relPath)
	case "github":
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", p.Owner, p.Repo, p.Branch, relPath)
	default:
		return ""
	}
}

func (p ParsedRepo) ReleasesAPIURL() string {
	switch p.Source {
	case "gitee":
		return fmt.Sprintf("%s/api/v5/repos/%s/%s/releases/latest", p.Origin, p.Owner, p.Repo)
	case "gitea":
		return fmt.Sprintf("%s/api/v1/repos/%s/%s/releases/latest", p.Origin, p.Owner, p.Repo)
	case "github":
		return fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", p.Owner, p.Repo)
	default:
		return ""
	}
}

func (p ParsedRepo) ReleasesPageURL() string {
	return fmt.Sprintf("%s/%s/%s/releases", p.Origin, p.Owner, p.Repo)
}

func (s *Store) ResolveSources(cfg Config) []ResolvedSourceURLs {
	order := []string{cfg.UpdateSource}
	if cfg.UpdateFallback {
		for _, src := range []string{"gitee", "gitea", "github"} {
			if src != cfg.UpdateSource {
				order = append(order, src)
			}
		}
	}
	var out []ResolvedSourceURLs
	for _, src := range order {
		var raw, br string
		switch src {
		case "gitee":
			raw, br = cfg.GiteeRepo, cfg.GiteeBranch
		case "gitea":
			raw, br = cfg.GiteaRepo, cfg.GiteaBranch
		case "github":
			raw, br = cfg.GithubRepo, cfg.GithubBranch
		default:
			continue
		}
		p, ok := parseRepoURL(src, raw, br)
		if !ok {
			continue
		}
		out = append(out, ResolvedSourceURLs{
			Source:          src,
			RepoURL:         fmt.Sprintf("%s/%s/%s", p.Origin, p.Owner, p.Repo),
			Branch:          p.Branch,
			AppManifest:     p.RawURL("manifests/app.json"),
			VocabManifest:   p.RawURL("manifests/vocab.json"),
			Announcements:   p.RawURL("manifests/announcements.json"),
			Changelog:       p.RawURL("CHANGELOG.md"),
			ReleasesAPI:     p.ReleasesAPIURL(),
			ReleasesPageURL: p.ReleasesPageURL(),
		})
	}
	return out
}

func (s *Store) UpdateCandidates(cfg Config, kind string) []MirrorCandidate {
	var file string
	switch kind {
	case "app":
		file = "manifests/app.json"
	case "vocab":
		file = "manifests/vocab.json"
	case "announcements":
		file = "manifests/announcements.json"
	case "changelog":
		file = "CHANGELOG.md"
	default:
		file = "manifests/" + kind + ".json"
	}

	order := []string{cfg.UpdateSource}
	if cfg.UpdateFallback {
		for _, src := range []string{"gitee", "gitea", "github", "custom"} {
			if src != cfg.UpdateSource {
				order = append(order, src)
			}
		}
	}

	var out []MirrorCandidate
	for _, src := range order {
		var u string
		switch src {
		case "gitee":
			if p, ok := parseRepoURL("gitee", cfg.GiteeRepo, cfg.GiteeBranch); ok {
				u = p.RawURL(file)
			}
		case "gitea":
			if p, ok := parseRepoURL("gitea", cfg.GiteaRepo, cfg.GiteaBranch); ok {
				u = p.RawURL(file)
			}
		case "github":
			if p, ok := parseRepoURL("github", cfg.GithubRepo, cfg.GithubBranch); ok {
				u = p.RawURL(file)
			}
		case "custom":
			switch kind {
			case "app":
				u = strings.TrimSpace(cfg.CustomAppManifestUrl)
			case "vocab":
				u = strings.TrimSpace(cfg.CustomVocabManifestUrl)
			case "announcements":
				u = strings.TrimSpace(cfg.CustomAnnouncementsUrl)
			case "changelog":
				u = strings.TrimSpace(cfg.CustomChangelogUrl)
			}
		}
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			out = append(out, MirrorCandidate{Source: src, URL: u})
		}
	}
	return out
}

func appendCacheBuster(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := u.Query()
	q.Set("_ts", strconv.FormatInt(time.Now().UnixMilli(), 10))
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *Store) fetchURL(rawURL string, maxBytes int64, noCache bool) ([]byte, error) {
	return s.fetchURLWithTimeout(rawURL, maxBytes, noCache, 0)
}

func (s *Store) fetchURLWithTimeout(rawURL string, maxBytes int64, noCache bool, timeout time.Duration) ([]byte, error) {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return nil, errors.New("仅支持 http/https 地址")
	}
	target := rawURL
	if noCache {
		target = appendCacheBuster(rawURL)
	}
	ctx := context.Background()
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "goi-duel/"+AppVersion)
	if noCache {
		req.Header.Set("Cache-Control", "no-cache, no-store, must-revalidate")
		req.Header.Set("Pragma", "no-cache")
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func (s *Store) downloadToFile(rawURL, destPath string, maxBytes int64, onProgress func(received, total int64)) (string, int64, error) {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return "", 0, errors.New("仅支持 http/https 下载地址")
	}
	client := &http.Client{Timeout: 90 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", "goi-duel/"+AppVersion)
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", 0, err
	}
	f, err := os.Create(destPath)
	if err != nil {
		return "", 0, err
	}
	total := resp.ContentLength
	h := sha256.New()
	var received int64
	buf := make([]byte, 32*1024)
	var copyErr error
	for {
		nr, rErr := resp.Body.Read(buf)
		if nr > 0 {
			nw, wErr := f.Write(buf[:nr])
			if wErr != nil {
				copyErr = wErr
				break
			}
			_, _ = h.Write(buf[:nw])
			received += int64(nw)
			if received > maxBytes {
				copyErr = errors.New("下载文件超过大小限制")
				break
			}
			if onProgress != nil {
				onProgress(received, total)
			}
		}
		if rErr != nil {
			if rErr != io.EOF {
				copyErr = rErr
			}
			break
		}
	}
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return "", 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return "", 0, closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), received, nil
}

func verifySHA256(data []byte, expected string) error {
	expected = strings.ToLower(strings.TrimSpace(expected))
	if expected == "" {
		return nil
	}
	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("SHA256 校验失败（期望 %s，实际 %s）", expected[:12], actual[:12])
	}
	return nil
}

func compareSemver(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func inferDownloadKind(rawURL, declared string) string {
	d := strings.ToLower(strings.TrimSpace(declared))
	if d == "exe" || d == "zip" || d == "page" {
		return d
	}
	clean := rawURL
	if u, err := url.Parse(rawURL); err == nil {
		clean = u.Path
	}
	lower := strings.ToLower(clean)
	switch {
	case strings.HasSuffix(lower, ".exe"):
		return "exe"
	case strings.HasSuffix(lower, ".zip"):
		return "zip"
	default:
		return "page"
	}
}

func mergeDownloads(primary []DownloadOption, extra []DownloadOption, sharedSHA string) []DownloadOption {
	seen := map[string]bool{}
	pageIdxBySource := map[string]int{}
	isRepoSource := func(src string) bool {
		return src == "gitee" || src == "gitea" || src == "github"
	}
	var out []DownloadOption
	add := func(opt DownloadOption, fromExtra bool) {
		opt.URL = strings.TrimSpace(opt.URL)
		if opt.URL == "" || (!strings.HasPrefix(opt.URL, "http://") && !strings.HasPrefix(opt.URL, "https://")) {
			return
		}
		if seen[opt.URL] {
			return
		}
		opt.Kind = inferDownloadKind(opt.URL, opt.Kind)
		if fromExtra && opt.Kind == "page" && isRepoSource(opt.Source) {
			if idx, ok := pageIdxBySource[opt.Source]; ok {
				// Upgrade generic /releases link to specific /releases/tag/<ver> without duplicating the button.
				cur := strings.TrimRight(out[idx].URL, "/")
				if strings.HasSuffix(cur, "/releases") && strings.Contains(opt.URL, "/releases/tag/") {
					delete(seen, out[idx].URL)
					out[idx].URL = opt.URL
					seen[opt.URL] = true
				}
				return
			}
		}
		seen[opt.URL] = true
		if opt.SHA256 == "" && (opt.Kind == "exe" || opt.Kind == "zip") {
			opt.SHA256 = strings.ToLower(strings.TrimSpace(sharedSHA))
		} else {
			opt.SHA256 = strings.ToLower(strings.TrimSpace(opt.SHA256))
		}
		if opt.Label == "" {
			if opt.Kind == "page" {
				opt.Label = opt.Source + " 下载页"
			} else {
				opt.Label = fmt.Sprintf("%s (%s)", opt.Source, strings.ToUpper(opt.Kind))
			}
		}
		if opt.Kind == "page" && isRepoSource(opt.Source) {
			if _, ok := pageIdxBySource[opt.Source]; !ok {
				pageIdxBySource[opt.Source] = len(out)
			}
		}
		out = append(out, opt)
	}
	for _, d := range primary {
		add(d, false)
	}
	for _, d := range extra {
		add(d, true)
	}
	return out
}

type releaseAPIResp struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Digest             string `json:"digest"`
	} `json:"assets"`
	PublishedAt string `json:"published_at"`
}

func (s *Store) fetchLatestReleaseAPI(cfg Config, src ResolvedSourceURLs) (*releaseAPIResp, []DownloadOption, error) {
	if src.ReleasesAPI == "" {
		return nil, nil, errors.New("no releases api")
	}
	raw, err := s.fetchURL(src.ReleasesAPI, 2<<20, true)
	if err != nil {
		return nil, nil, err
	}
	var rel releaseAPIResp
	if err := json.Unmarshal(raw, &rel); err != nil {
		return nil, nil, err
	}
	var opts []DownloadOption
	for _, a := range rel.Assets {
		// Skip auto-generated source code archives (e.g. Gitee returns /archive/refs/tags/vX.Y.Z.zip in assets).
		lowerURL := strings.ToLower(a.BrowserDownloadURL)
		if strings.Contains(lowerURL, "/archive/") {
			continue
		}
		kind := inferDownloadKind(a.Name, "")
		if kind == "exe" || kind == "zip" {
			sha := ""
			if m := digestShaRe.FindStringSubmatch(a.Digest); len(m) == 2 {
				sha = strings.ToLower(m[1])
			}
			opts = append(opts, DownloadOption{
				Label:  fmt.Sprintf("%s 发行版 %s", src.Source, a.Name),
				Source: src.Source,
				Kind:   kind,
				URL:    a.BrowserDownloadURL,
				SHA256: sha,
			})
		}
	}
	if rel.HTMLURL != "" {
		opts = append(opts, DownloadOption{
			Label:  fmt.Sprintf("%s 发行页 (%s)", src.Source, rel.TagName),
			Source: src.Source,
			Kind:   "page",
			URL:    rel.HTMLURL,
		})
	}
	_ = cfg
	return &rel, opts, nil
}

// --- Update State Persistence ---

func (s *Store) updateStatePath() string {
	return filepath.Join(s.dataDir, "update_state.json")
}

func (s *Store) LoadUpdateState() UpdateState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadUpdateStateLocked()
}

func (s *Store) loadUpdateStateLocked() UpdateState {
	var st UpdateState
	raw, err := os.ReadFile(s.updateStatePath())
	if err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	if st.LastAppliedRemoteVocabVersion == "" {
		st.LastAppliedRemoteVocabVersion = DefaultVocabVersion
	}
	// If the currently running binary already caught up, clear forced/staged flags.
	if st.ForcedVersion != "" && compareSemver(AppVersion, st.ForcedVersion) >= 0 {
		if st.MinVersion == "" || compareSemver(AppVersion, st.MinVersion) >= 0 {
			st.ForcedVersion = ""
			st.MinVersion = ""
			st.ForcedNotes = ""
			st.ForcedURL = ""
			st.ForcedSHA256 = ""
		}
	}
	if st.StagedVersion != "" && compareSemver(AppVersion, st.StagedVersion) >= 0 {
		st.StagedVersion = ""
		st.StagedPath = ""
		st.StagedSHA256 = ""
		st.StagedKind = ""
		st.StagedAt = ""
	}
	if st.StagedPath != "" {
		if _, err := os.Stat(st.StagedPath); err != nil {
			st.StagedVersion = ""
			st.StagedPath = ""
			st.StagedSHA256 = ""
			st.StagedKind = ""
			st.StagedAt = ""
		}
	}
	return st
}

func (s *Store) SaveUpdateState(st UpdateState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONAtomic(s.updateStatePath(), st)
}

func (s *Store) UpdateDir() string {
	return filepath.Join(filepath.Dir(s.dataDir), "update")
}

func (s *Store) applyErrorLogPath() string {
	return filepath.Join(s.UpdateDir(), "apply_error.log")
}

func (s *Store) ReadApplyError() string {
	raw, err := os.ReadFile(s.applyErrorLogPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})))
}

func (s *Store) ClearApplyError() error {
	err := os.Remove(s.applyErrorLogPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) ClearStagedLocked(st *UpdateState) {
	if st.StagedPath != "" {
		_ = os.Remove(st.StagedPath)
	}
	_ = os.Remove(filepath.Join(s.UpdateDir(), "staged.exe"))
	_ = os.Remove(filepath.Join(s.UpdateDir(), "download.tmp"))
	st.StagedVersion = ""
	st.StagedPath = ""
	st.StagedSHA256 = ""
	st.StagedKind = ""
	st.StagedAt = ""
}

// --- Full App Update Check (always re-fetches remote) ---

func (s *Store) CheckAppUpdate(cfg Config) UpdateCheckResult {
	return s.checkAppUpdateWithTimeout(cfg, 0)
}

func (s *Store) checkAppUpdateWithTimeout(cfg Config, timeout time.Duration) UpdateCheckResult {
	now := time.Now().Format("2006-01-02 15:04:05")
	res := UpdateCheckResult{
		CurrentVersion: AppVersion,
		CheckedAt:      now,
	}
	cands := s.UpdateCandidates(cfg, "app")
	resolved := s.ResolveSources(cfg)
	if len(cands) == 0 && len(resolved) == 0 {
		res.Message = "尚未配置更新源"
		return res
	}
	res.Configured = true

	var manifest *AppManifest
	var hitSource, hitURL string
	var errs []string
	for _, c := range cands {
		data, err := s.fetchURLWithTimeout(c.URL, 2<<20, true, timeout)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", c.Source, err))
			continue
		}
		var m AppManifest
		if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), &m); err != nil {
			errs = append(errs, fmt.Sprintf("%s: 清单格式无效", c.Source))
			continue
		}
		manifest = &m
		hitSource = c.Source
		hitURL = c.URL
		break
	}

	var releaseOpts []DownloadOption
	var relLatest *releaseAPIResp
	manifestHasDownloads := manifest != nil && (len(manifest.Downloads) > 0 || strings.TrimSpace(manifest.DownloadURL) != "")
	if cfg.UseReleasesApiFallback && (manifest == nil || !manifestHasDownloads) {
		for _, rs := range resolved {
			rel, opts, err := s.fetchLatestReleaseAPI(cfg, rs)
			if err != nil {
				continue
			}
			releaseOpts = append(releaseOpts, opts...)
			if relLatest == nil || compareSemver(rel.TagName, relLatest.TagName) > 0 {
				relLatest = rel
			}
			if hitSource == "" {
				hitSource = rs.Source
			}
		}
	}

	if manifest == nil && relLatest == nil {
		res.Error = "更新源不可达：" + strings.Join(errs, "；")
		return res
	}

	res.OK = true
	res.Source = hitSource
	res.ManifestURL = hitURL

	var manifestDownloads []DownloadOption
	sharedSHA := ""
	if manifest != nil {
		res.LatestVersion = strings.TrimSpace(manifest.Version)
		res.MinVersion = strings.TrimSpace(manifest.MinVersion)
		res.ForceUpdate = manifest.ForceUpdate
		res.SilentUpdate = manifest.SilentUpdate
		res.ReleaseDate = manifest.ReleaseDate
		res.Notes = manifest.Notes
		res.Changelog = manifest.Changelog
		res.DownloadURL = strings.TrimSpace(manifest.DownloadURL)
		sharedSHA = strings.ToLower(strings.TrimSpace(manifest.SHA256))
		res.SHA256 = sharedSHA
		manifestDownloads = append(manifestDownloads, manifest.Downloads...)
		if res.DownloadURL != "" {
			manifestDownloads = append(manifestDownloads, DownloadOption{
				Label:  "默认下载链接",
				Source: hitSource,
				URL:    res.DownloadURL,
				SHA256: sharedSHA,
			})
		}
	}

	// If Releases Latest API exposes a newer tag than manifest, surface the newer version too.
	if relLatest != nil {
		relVer := strings.TrimPrefix(strings.TrimSpace(relLatest.TagName), "v")
		if res.LatestVersion == "" || compareSemver(relVer, res.LatestVersion) > 0 {
			res.LatestVersion = relVer
			if res.Notes == "" && relLatest.Body != "" {
				res.Notes = relLatest.Body
			}
			if res.DownloadURL == "" && relLatest.HTMLURL != "" {
				res.DownloadURL = relLatest.HTMLURL
			}
			if res.ReleaseDate == "" && len(relLatest.PublishedAt) >= 10 {
				res.ReleaseDate = relLatest.PublishedAt[:10]
			}
		}
	}

	res.Downloads = mergeDownloads(manifestDownloads, releaseOpts, sharedSHA)
	if res.DownloadURL == "" && len(res.Downloads) > 0 {
		res.DownloadURL = res.Downloads[0].URL
	}
	res.HasUpdate = compareSemver(res.LatestVersion, AppVersion) > 0
	res.IsForced = (res.ForceUpdate && res.HasUpdate) ||
		(res.MinVersion != "" && compareSemver(AppVersion, res.MinVersion) < 0)

	// Update persisted state and supersede stale staged package if remote is newer.
	s.mu.Lock()
	st := s.loadUpdateStateLocked()
	st.LastCheckedAt = now
	if st.StagedVersion != "" && res.LatestVersion != "" && compareSemver(res.LatestVersion, st.StagedVersion) > 0 {
		s.ClearStagedLocked(&st)
		res.Superseded = true
	}
	if res.IsForced {
		st.ForcedVersion = res.LatestVersion
		st.MinVersion = res.MinVersion
		st.ForcedNotes = res.Notes
		st.ForcedURL = res.DownloadURL
		st.ForcedSHA256 = res.SHA256
	} else {
		st.ForcedVersion = ""
		st.MinVersion = ""
		st.ForcedNotes = ""
		st.ForcedURL = ""
		st.ForcedSHA256 = ""
	}
	if len(res.Changelog) > 0 {
		st.Changelog = res.Changelog
	}
	cp := res
	st.LastAppCheck = &cp
	_ = writeJSONAtomic(s.updateStatePath(), st)
	s.mu.Unlock()

	return res
}

// --- Staging (.exe or .zip, mandatory SHA256, never touches data/) ---

func (s *Store) StageAppUpdate(targetVersion string, candidates []DownloadOption, preferredURL string) (UpdateState, error) {
	var ordered []DownloadOption
	if preferredURL != "" {
		for _, c := range candidates {
			if c.URL == preferredURL {
				ordered = append(ordered, c)
			}
		}
	}
	for _, c := range candidates {
		if c.URL != preferredURL {
			ordered = append(ordered, c)
		}
	}

	var direct []DownloadOption
	for _, c := range ordered {
		k := inferDownloadKind(c.URL, c.Kind)
		if k == "exe" || k == "zip" {
			c.Kind = k
			direct = append(direct, c)
		}
	}
	if len(direct) == 0 {
		return s.LoadUpdateState(), errors.New("当前没有可静默下载的 .exe 或 .zip 直链")
	}

	updateDir := s.UpdateDir()
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		return s.LoadUpdateState(), err
	}
	tmpDownload := filepath.Join(updateDir, "download.tmp")
	stagedExe := filepath.Join(updateDir, "staged.exe")

	var errs []string
	for _, opt := range direct {
		expected := strings.ToLower(strings.TrimSpace(opt.SHA256))
		if !sha256Re.MatchString(expected) {
			errs = append(errs, fmt.Sprintf("%s: 缺少有效 SHA256，已拒绝静默下载", opt.Label))
			continue
		}
		s.SetProgress(UpdateProgress{
			Active:        true,
			Stage:         "downloading",
			Message:       fmt.Sprintf("正在下载 v%s…", targetVersion),
			TargetVersion: targetVersion,
		})
		actual, _, err := s.downloadToFile(opt.URL, tmpDownload, 160<<20, func(rec, tot int64) {
			pct := 0
			if tot > 0 {
				pct = int(rec * 100 / tot)
				if pct > 100 {
					pct = 100
				}
			}
			s.SetProgress(UpdateProgress{
				Active:        true,
				Stage:         "downloading",
				Message:       fmt.Sprintf("正在下载 v%s（%d%%）", targetVersion, pct),
				TargetVersion: targetVersion,
				ReceivedBytes: rec,
				TotalBytes:    tot,
				Percent:       pct,
			})
		})
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", opt.Label, err))
			continue
		}
		if actual != expected {
			_ = os.Remove(tmpDownload)
			errs = append(errs, fmt.Sprintf("%s: SHA256 校验失败（期望 %s，实际 %s）", opt.Label, expected[:12], actual[:12]))
			continue
		}

		finalSHA := actual
		if opt.Kind == "zip" {
			s.SetProgress(UpdateProgress{
				Active:        true,
				Stage:         "extracting",
				Message:       fmt.Sprintf("正在校验解压 v%s…", targetVersion),
				TargetVersion: targetVersion,
				Percent:       100,
			})
			extractedSHA, err := extractReleaseZip(tmpDownload, updateDir, stagedExe)
			_ = os.Remove(tmpDownload)
			if err != nil {
				_ = os.Remove(stagedExe)
				errs = append(errs, fmt.Sprintf("%s: 解压失败 %v", opt.Label, err))
				continue
			}
			finalSHA = extractedSHA
		} else {
			if err := os.Rename(tmpDownload, stagedExe); err != nil {
				_ = os.Remove(tmpDownload)
				errs = append(errs, fmt.Sprintf("%s: %v", opt.Label, err))
				continue
			}
		}

		s.mu.Lock()
		st := s.loadUpdateStateLocked()
		st.StagedVersion = targetVersion
		st.StagedPath = stagedExe
		st.StagedSHA256 = finalSHA
		st.StagedKind = opt.Kind
		st.StagedAt = time.Now().Format("2006-01-02 15:04:05")
		_ = writeJSONAtomic(s.updateStatePath(), st)
		s.mu.Unlock()
		s.SetProgress(UpdateProgress{
			Active:        false,
			Stage:         "ready",
			Message:       fmt.Sprintf("新版本 v%s 已就绪", targetVersion),
			TargetVersion: targetVersion,
			Percent:       100,
		})
		return st, nil
	}

	errMsg := strings.Join(errs, "；")
	s.SetProgress(UpdateProgress{
		Active:        false,
		Stage:         "error",
		Message:       errMsg,
		TargetVersion: targetVersion,
	})
	return s.LoadUpdateState(), errors.New(errMsg)
}

// extractReleaseZip safely extracts the application executable (and optional
// launcher/docs) from a release archive while strictly skipping data/.
func extractReleaseZip(zipPath, updateDir, outExePath string) (string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer r.Close()

	var exeEntry *zip.File
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") || strings.HasPrefix(clean, "/") {
			return "", errors.New("压缩包包含非法路径")
		}
		// Strictly skip any data/ directory entries so user data is never overwritten.
		lower := strings.ToLower(clean)
		if strings.HasPrefix(lower, "data/") || strings.Contains(lower, "/data/") {
			continue
		}
		base := filepath.Base(clean)
		if strings.EqualFold(base, "日语单词对战.exe") {
			exeEntry = f
			break
		}
		if exeEntry == nil && strings.HasSuffix(strings.ToLower(base), ".exe") {
			exeEntry = f
		}
	}
	if exeEntry == nil {
		return "", errors.New("压缩包内未找到可执行文件 (.exe)")
	}

	rc, err := exeEntry.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	out, err := os.Create(outExePath)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(rc, 160<<20))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(outExePath)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(outExePath)
		return "", closeErr
	}

	// Optional accompanying launcher/docs (never overwrite data/).
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		lower := strings.ToLower(clean)
		if strings.HasPrefix(lower, "data/") || strings.Contains(lower, "/data/") || strings.HasPrefix(clean, "../") {
			continue
		}
		base := filepath.Base(clean)
		if base == "打开游戏.bat" || base == "使用说明.txt" {
			rc2, err := f.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(rc2, 2<<20))
			_ = rc2.Close()
			if err == nil {
				_ = writeFileAtomic(filepath.Join(updateDir, "extra_"+base), b)
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// --- Announcements & Changelog ---

func (s *Store) RefreshAnnouncements(cfg Config) ([]AnnouncementItem, string, string, error) {
	return s.RefreshAnnouncementsWithTimeout(cfg, 0)
}

func (s *Store) RefreshAnnouncementsWithTimeout(cfg Config, timeout time.Duration) ([]AnnouncementItem, string, string, error) {
	cands := s.UpdateCandidates(cfg, "announcements")
	if len(cands) == 0 {
		return nil, "", "", errors.New("未配置更新源")
	}
	var errs []string
	for _, c := range cands {
		raw, err := s.fetchURLWithTimeout(c.URL, 1<<20, true, timeout)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", c.Source, err))
			continue
		}
		var m AnnouncementsManifest
		if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), &m); err != nil {
			errs = append(errs, fmt.Sprintf("%s: 公告清单格式无效", c.Source))
			continue
		}
		sort.SliceStable(m.Items, func(i, j int) bool {
			if m.Items[i].Pinned != m.Items[j].Pinned {
				return m.Items[i].Pinned
			}
			return m.Items[i].Date > m.Items[j].Date
		})
		s.mu.Lock()
		st := s.loadUpdateStateLocked()
		st.Announcements = m.Items
		st.AnnUpdatedAt = m.UpdatedAt
		_ = writeJSONAtomic(s.updateStatePath(), st)
		s.mu.Unlock()
		return m.Items, m.UpdatedAt, c.Source, nil
	}
	return nil, "", "", errors.New(strings.Join(errs, "；"))
}

func parseChangelogMarkdown(md string) []ChangelogEntry {
	var out []ChangelogEntry
	var cur *ChangelogEntry
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## ") {
			header := strings.TrimPrefix(trim, "## ")
			ver := header
			date := ""
			if idx := strings.Index(header, "("); idx >= 0 && strings.HasSuffix(header, ")") {
				ver = strings.TrimSpace(header[:idx])
				date = strings.TrimSuffix(strings.TrimSpace(header[idx+1:]), ")")
			}
			out = append(out, ChangelogEntry{Version: ver, Date: date, Items: []string{}})
			cur = &out[len(out)-1]
			continue
		}
		if cur != nil && (strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ")) {
			cur.Items = append(cur.Items, strings.TrimSpace(trim[2:]))
		}
	}
	return out
}

func (s *Store) RefreshChangelog(cfg Config) ([]ChangelogEntry, string, error) {
	return s.RefreshChangelogWithTimeout(cfg, 0)
}

func (s *Store) RefreshChangelogWithTimeout(cfg Config, timeout time.Duration) ([]ChangelogEntry, string, error) {
	cands := s.UpdateCandidates(cfg, "changelog")
	for _, c := range cands {
		raw, err := s.fetchURLWithTimeout(c.URL, 1<<20, true, timeout)
		if err != nil {
			continue
		}
		entries := parseChangelogMarkdown(string(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})))
		if len(entries) > 0 {
			s.mu.Lock()
			st := s.loadUpdateStateLocked()
			st.Changelog = entries
			_ = writeJSONAtomic(s.updateStatePath(), st)
			s.mu.Unlock()
			return entries, c.Source, nil
		}
	}
	st := s.LoadUpdateState()
	if len(st.Changelog) > 0 {
		return st.Changelog, "cache", nil
	}
	return []ChangelogEntry{}, "", errors.New("暂无更新日志")
}
