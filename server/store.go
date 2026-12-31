package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	AppVersion          = "2.0.0"
	DefaultVocabVersion = "2026.12.31-r1"
	MaxBackups          = 10
)

var (
	BuildTime = "dev"

	validIDRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	validAudioEx = map[string]bool{
		".mp3":  true,
		".m4a":  true,
		".aac":  true,
		".wav":  true,
		".ogg":  true,
		".oga":  true,
		".opus": true,
		".flac": true,
		".weba": true,
		".webm": true,
	}
	validSfxSlots = map[string]bool{
		"combo1":  true,
		"combo2":  true,
		"combo3":  true,
		"combo4":  true,
		"combo5":  true,
		"combo6":  true,
		"correct": true,
		"wrong":   true,
		"start":   true,
		"finish":  true,
	}
	sfxSlotOrder = []string{
		"combo1", "combo2", "combo3", "combo4", "combo5", "combo6",
		"correct", "wrong", "start", "finish",
	}
)

type Config struct {
	RangeMode              string           `json:"rangeMode"` // current | review | learned | all | mistakes | custom
	ProgressStart          int              `json:"progressStart"`
	GroupSize              int              `json:"groupSize"`
	CustomFrom             int              `json:"customFrom"`
	CustomTo               int              `json:"customTo"`
	LevelFilter            string           `json:"levelFilter"` // all | 义务 | 高中
	PosFilter              string           `json:"posFilter"`   // all | 名词 | 动词 | 形容词 | 副词 | 其他
	RoundSize              int              `json:"roundSize"`   // 10 | 15 | 20 | 30
	QuestionMode           string           `json:"questionMode"` // mixed | kana2zh | zh2kana
	TimeLimit              int              `json:"timeLimit"`    // 0 | 10 | 15 | 20
	ShowExp                bool             `json:"showExp"`
	ComboTheme             string           `json:"comboTheme"` // wa | hok
	ActiveSfxPack          string           `json:"activeSfxPack"`
	SfxVolume              float64          `json:"sfxVolume"`
	SfxEnabled             bool             `json:"sfxEnabled"`
	BgmVolume              float64          `json:"bgmVolume"`
	BgmEnabled             bool             `json:"bgmEnabled"`
	BgmDucking             bool             `json:"bgmDucking"`
	TtsRepeat              int              `json:"ttsRepeat"` // 1 | 2 | 3
	TtsRate                float64          `json:"ttsRate"`   // 0.65 | 0.82 | 1.0
	ShuffleBags            map[string][]int `json:"shuffleBags"`
	UpdateSource           string           `json:"updateSource"` // gitee | github | gitea | custom
	GiteeRepo              string           `json:"giteeRepo"`
	GiteeBranch            string           `json:"giteeBranch"`
	GithubRepo             string           `json:"githubRepo"`
	GithubBranch           string           `json:"githubBranch"`
	GiteaBaseUrl           string           `json:"giteaBaseUrl"`
	GiteaRepo              string           `json:"giteaRepo"`
	GiteaBranch            string           `json:"giteaBranch"`
	CustomAppManifestUrl   string           `json:"customAppManifestUrl"`
	CustomVocabManifestUrl string           `json:"customVocabManifestUrl"`
	UpdateFallback         bool             `json:"updateFallback"`
	AutoCheckUpdates       bool             `json:"autoCheckUpdates"`
}

func defaultConfig() Config {
	return Config{
		RangeMode:        "current",
		ProgressStart:    1442,
		GroupSize:        30,
		CustomFrom:       1442,
		CustomTo:         1471,
		LevelFilter:      "all",
		PosFilter:        "all",
		RoundSize:        15,
		QuestionMode:     "mixed",
		TimeLimit:        0,
		ShowExp:          true,
		ComboTheme:       "wa",
		ActiveSfxPack:    "wa_synth",
		SfxVolume:        0.85,
		SfxEnabled:       true,
		BgmVolume:        0.26,
		BgmEnabled:       true,
		BgmDucking:       true,
		TtsRepeat:        2,
		TtsRate:          0.85,
		ShuffleBags:      map[string][]int{},
		UpdateSource:     "gitee",
		GiteeRepo:        "COLDESTBOW30654/goi-duel",
		GiteeBranch:      "main",
		GithubRepo:       "COLDESTBOW30654/goi-duel",
		GithubBranch:     "main",
		GiteaBranch:      "main",
		UpdateFallback:   true,
		AutoCheckUpdates: false,
	}
}

type VocabEntry struct {
	ID       int    `json:"id"`
	Word     string `json:"word"`
	Kana     string `json:"kana"`
	Pos      string `json:"pos"`
	Zh       string `json:"zh"`
	Level    string `json:"level"`
	Disabled bool   `json:"disabled"`
	Note     string `json:"note"`
}

type VocabMeta struct {
	VocabVersion string `json:"vocabVersion"`
	UpdatedAt    string `json:"updatedAt"`
	Source       string `json:"source"`
	WordCount    int    `json:"wordCount"`
}

type BackupInfo struct {
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
	Size      int64  `json:"size"`
	WordCount int    `json:"wordCount"`
}

type DiffSample struct {
	ID     int         `json:"id"`
	Kind   string      `json:"kind"` // add | modify
	Before *VocabEntry `json:"before,omitempty"`
	After  VocabEntry  `json:"after"`
}

type ImportPreview struct {
	TotalIncoming int          `json:"totalIncoming"`
	Added         int          `json:"added"`
	Modified      int          `json:"modified"`
	Unchanged     int          `json:"unchanged"`
	Invalid       int          `json:"invalid"`
	InvalidErrors []string     `json:"invalidErrors"`
	Samples       []DiffSample `json:"samples"`
}

type MistakeEntry struct {
	ID          int    `json:"id"`
	Count       int    `json:"count"`
	LastWrongAt string `json:"lastWrongAt"`
}

type BgmTrack struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Builtin bool   `json:"builtin"`
	Size    int64  `json:"size"`
}

type SfxSlotInfo struct {
	Slot     string `json:"slot"`
	Label    string `json:"label"`
	FileName string `json:"fileName,omitempty"`
	URL      string `json:"url,omitempty"`
	Builtin  bool   `json:"builtin"`
}

type SfxPack struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Kind        string        `json:"kind"` // builtin_audio | builtin_synth | custom
	Editable    bool          `json:"editable"`
	Deletable   bool          `json:"deletable"`
	Slots       []SfxSlotInfo `json:"slots"`
}

type customPackMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type AppManifest struct {
	Version     string `json:"version"`
	ReleaseDate string `json:"releaseDate"`
	Notes       string `json:"notes"`
	DownloadURL string `json:"downloadUrl"`
	SHA256      string `json:"sha256"`
}

type VocabManifest struct {
	VocabVersion string `json:"vocabVersion"`
	UpdatedAt    string `json:"updatedAt"`
	WordCount    int    `json:"wordCount"`
	Path         string `json:"path"`
	URL          string `json:"url"`
	SHA256       string `json:"sha256"`
	Notes        string `json:"notes"`
}

type Store struct {
	mu           sync.Mutex
	dataDir      string
	defaultVocab []VocabEntry
	httpClient   *http.Client
}

func NewStore(dataDir string) (*Store, error) {
	s := &Store{
		dataDir: dataDir,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
		},
	}
	for _, sub := range []string{
		"",
		"backups",
		filepath.Join("audio", "bgm"),
		filepath.Join("audio", "words"),
		filepath.Join("sfx", "miniworld"),
	} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create data subdir %q: %w", sub, err)
		}
	}

	raw, err := embeddedAssets.ReadFile("embedded/vocab.json")
	if err != nil {
		return nil, fmt.Errorf("read embedded vocab: %w", err)
	}
	var vocab []VocabEntry
	if err := json.Unmarshal(raw, &vocab); err != nil {
		return nil, fmt.Errorf("parse embedded vocab: %w", err)
	}
	s.defaultVocab = vocab

	// Ensure pre-wired Mini World custom slot metadata exists.
	mwMeta := filepath.Join(dataDir, "sfx", "miniworld", "meta.json")
	if _, err := os.Stat(mwMeta); errors.Is(err, os.ErrNotExist) {
		_ = writeJSONAtomic(mwMeta, customPackMeta{
			ID:          "miniworld",
			Name:        "迷你世界风（自定义槽位）",
			Description: "已预留 10 个音效槽位，可导入 MP3 / WAV / M4A / OGG，未导入槽位自动回退和风清韵合成音。",
		})
	}

	// Ensure config exists on disk so D:/USB holds defaults explicitly.
	cfgPath := filepath.Join(dataDir, "config.json")
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		_ = writeJSONAtomic(cfgPath, defaultConfig())
	}

	return s, nil
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return writeFileAtomic(path, b)
}

func safeBaseName(name string) (string, error) {
	base := filepath.Base(name)
	if base == "" || base == "." || base == ".." || base != name {
		return "", errors.New("invalid filename")
	}
	if strings.ContainsAny(base, `/\:*?"<>|`) {
		return "", errors.New("filename contains forbidden characters")
	}
	return base, nil
}

func (s *Store) LoadConfig() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadConfigLocked()
}

func (s *Store) loadConfigLocked() (Config, error) {
	cfg := defaultConfig()
	path := filepath.Join(s.dataDir, "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return defaultConfig(), nil
	}
	normalizeConfig(&cfg)
	return cfg, nil
}

func normalizeConfig(cfg *Config) {
	if cfg.ShuffleBags == nil {
		cfg.ShuffleBags = map[string][]int{}
	}
	if cfg.GroupSize < 5 || cfg.GroupSize > 200 {
		cfg.GroupSize = 30
	}
	if cfg.ProgressStart < 1 {
		cfg.ProgressStart = 1
	}
	if cfg.CustomFrom < 1 {
		cfg.CustomFrom = 1
	}
	if cfg.CustomTo < cfg.CustomFrom {
		cfg.CustomTo = cfg.CustomFrom
	}
	switch cfg.RoundSize {
	case 10, 15, 20, 30:
	default:
		cfg.RoundSize = 15
	}
	switch cfg.QuestionMode {
	case "mixed", "kana2zh", "zh2kana":
	default:
		cfg.QuestionMode = "mixed"
	}
	switch cfg.TimeLimit {
	case 0, 10, 15, 20:
	default:
		cfg.TimeLimit = 0
	}
	if cfg.ComboTheme != "wa" && cfg.ComboTheme != "hok" {
		cfg.ComboTheme = "wa"
	}
	if cfg.ActiveSfxPack == "" {
		cfg.ActiveSfxPack = "wa_synth"
	}
	if cfg.SfxVolume < 0 || cfg.SfxVolume > 1 {
		cfg.SfxVolume = 0.85
	}
	if cfg.BgmVolume < 0 || cfg.BgmVolume > 1 {
		cfg.BgmVolume = 0.26
	}
	if cfg.TtsRepeat < 1 || cfg.TtsRepeat > 3 {
		cfg.TtsRepeat = 2
	}
	if cfg.TtsRate < 0.5 || cfg.TtsRate > 1.5 {
		cfg.TtsRate = 0.85
	}
	switch cfg.UpdateSource {
	case "gitee", "github", "gitea", "custom":
	default:
		cfg.UpdateSource = "gitee"
	}
	if strings.TrimSpace(cfg.GiteeBranch) == "" {
		cfg.GiteeBranch = "main"
	}
	if strings.TrimSpace(cfg.GithubBranch) == "" {
		cfg.GithubBranch = "main"
	}
	if strings.TrimSpace(cfg.GiteaBranch) == "" {
		cfg.GiteaBranch = "main"
	}
}

func (s *Store) SaveConfig(cfg Config) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	normalizeConfig(&cfg)
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "config.json"), cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// --- Vocab ---

func (s *Store) LoadVocab() ([]VocabEntry, VocabMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadVocabLocked()
}

func (s *Store) loadVocabLocked() ([]VocabEntry, VocabMeta, error) {
	vocabPath := filepath.Join(s.dataDir, "vocab.json")
	metaPath := filepath.Join(s.dataDir, "vocab_meta.json")

	if raw, err := os.ReadFile(vocabPath); err == nil {
		var list []VocabEntry
		if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
			meta := VocabMeta{
				VocabVersion: "custom",
				UpdatedAt:    time.Now().Format("2006-01-02 15:04"),
				Source:       "local",
				WordCount:    len(list),
			}
			if mRaw, err := os.ReadFile(metaPath); err == nil {
				_ = json.Unmarshal(mRaw, &meta)
			}
			meta.WordCount = len(list)
			return list, meta, nil
		}
	}

	cp := make([]VocabEntry, len(s.defaultVocab))
	copy(cp, s.defaultVocab)
	meta := VocabMeta{
		VocabVersion: DefaultVocabVersion,
		UpdatedAt:    "2026-12-31",
		Source:       "builtin",
		WordCount:    len(cp),
	}
	return cp, meta, nil
}

func (s *Store) backupCurrentVocabLocked() (string, error) {
	cur, _, err := s.loadVocabLocked()
	if err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	name := fmt.Sprintf("vocab_%s.json", time.Now().Format("20060102_150405.000"))
	out := filepath.Join(s.dataDir, "backups", name)
	if err := writeFileAtomic(out, b); err != nil {
		return "", err
	}
	s.pruneBackupsLocked()
	return name, nil
}

func (s *Store) pruneBackupsLocked() {
	dir := filepath.Join(s.dataDir, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "vocab_") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i := MaxBackups; i < len(names); i++ {
		_ = os.Remove(filepath.Join(dir, names[i]))
	}
}

func (s *Store) SaveVocab(list []VocabEntry, source string, version string) (VocabMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(list) == 0 {
		return VocabMeta{}, errors.New("vocab list cannot be empty")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	if _, err := s.backupCurrentVocabLocked(); err != nil {
		return VocabMeta{}, err
	}
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "vocab.json"), list); err != nil {
		return VocabMeta{}, err
	}
	if version == "" {
		version = "local-" + time.Now().Format("20060102-1504")
	}
	meta := VocabMeta{
		VocabVersion: version,
		UpdatedAt:    time.Now().Format("2006-01-02 15:04"),
		Source:       source,
		WordCount:    len(list),
	}
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "vocab_meta.json"), meta); err != nil {
		return meta, err
	}
	return meta, nil
}

func (s *Store) ResetVocab() ([]VocabEntry, VocabMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.backupCurrentVocabLocked()
	_ = os.Remove(filepath.Join(s.dataDir, "vocab.json"))
	_ = os.Remove(filepath.Join(s.dataDir, "vocab_meta.json"))
	return s.loadVocabLocked()
}

func (s *Store) ListBackups() ([]BackupInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.dataDir, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []BackupInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "vocab_") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		count := 0
		if raw, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			var list []VocabEntry
			if json.Unmarshal(raw, &list) == nil {
				count = len(list)
			}
		}
		out = append(out, BackupInfo{
			Name:      e.Name(),
			CreatedAt: info.ModTime().Format("2006-01-02 15:04:05"),
			Size:      info.Size(),
			WordCount: count,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

func (s *Store) RestoreBackup(name string) ([]VocabEntry, VocabMeta, error) {
	safe, err := safeBaseName(name)
	if err != nil || !strings.HasPrefix(safe, "vocab_") || !strings.HasSuffix(safe, ".json") {
		return nil, VocabMeta{}, errors.New("invalid backup name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(s.dataDir, "backups", safe))
	if err != nil {
		return nil, VocabMeta{}, err
	}
	var list []VocabEntry
	if err := json.Unmarshal(raw, &list); err != nil || len(list) == 0 {
		return nil, VocabMeta{}, errors.New("backup file is invalid")
	}
	_, _ = s.backupCurrentVocabLocked()
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "vocab.json"), list); err != nil {
		return nil, VocabMeta{}, err
	}
	meta := VocabMeta{
		VocabVersion: "restored-" + strings.TrimSuffix(strings.TrimPrefix(safe, "vocab_"), ".json"),
		UpdatedAt:    time.Now().Format("2006-01-02 15:04"),
		Source:       "backup:" + safe,
		WordCount:    len(list),
	}
	_ = writeJSONAtomic(filepath.Join(s.dataDir, "vocab_meta.json"), meta)
	return list, meta, nil
}

func parseVocabBytes(data []byte, format string) ([]VocabEntry, []string) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, []string{"文件内容为空"}
	}
	if format == "" {
		if trimmed[0] == '[' || trimmed[0] == '{' {
			format = "json"
		} else {
			format = "csv"
		}
	}
	if format == "json" {
		var list []VocabEntry
		if err := json.Unmarshal(trimmed, &list); err == nil {
			return cleanIncomingVocab(list)
		}
		var wrapped struct {
			Words []VocabEntry `json:"words"`
		}
		if err := json.Unmarshal(trimmed, &wrapped); err == nil && len(wrapped.Words) > 0 {
			return cleanIncomingVocab(wrapped.Words)
		}
		return nil, []string{"JSON 格式无法解析为词条数组"}
	}

	r := csv.NewReader(bytes.NewReader(trimmed))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, []string{"CSV 解析失败: " + err.Error()}
	}
	if len(rows) == 0 {
		return nil, []string{"CSV 内容为空"}
	}

	var list []VocabEntry
	var errs []string
	startRow := 0
	if len(rows[0]) > 0 {
		h0 := strings.ToLower(strings.TrimSpace(rows[0][0]))
		if h0 == "id" || h0 == "序号" {
			startRow = 1
		}
	}
	for i := startRow; i < len(rows); i++ {
		row := rows[i]
		if len(row) < 5 {
			errs = append(errs, fmt.Sprintf("第 %d 行列数不足（至少需要 id,word,kana,pos,zh）", i+1))
			continue
		}
		id, err := strconv.Atoi(strings.TrimSpace(row[0]))
		if err != nil || id <= 0 {
			errs = append(errs, fmt.Sprintf("第 %d 行 ID 无效: %q", i+1, row[0]))
			continue
		}
		entry := VocabEntry{
			ID:    id,
			Word:  strings.TrimSpace(row[1]),
			Kana:  strings.TrimSpace(row[2]),
			Pos:   strings.TrimSpace(row[3]),
			Zh:    strings.TrimSpace(row[4]),
			Level: "义务",
		}
		if len(row) >= 6 && strings.TrimSpace(row[5]) != "" {
			entry.Level = strings.TrimSpace(row[5])
		}
		if len(row) >= 7 {
			v := strings.ToLower(strings.TrimSpace(row[6]))
			entry.Disabled = v == "true" || v == "1" || v == "yes" || v == "停用"
		}
		if len(row) >= 8 {
			entry.Note = strings.TrimSpace(row[7])
		}
		if entry.Kana == "" || entry.Zh == "" {
			errs = append(errs, fmt.Sprintf("第 %d 行（#%d）假名或释义为空", i+1, id))
			continue
		}
		if entry.Word == "" {
			entry.Word = entry.Kana
		}
		list = append(list, entry)
	}
	return list, errs
}

func cleanIncomingVocab(in []VocabEntry) ([]VocabEntry, []string) {
	var out []VocabEntry
	var errs []string
	for i, e := range in {
		e.Word = strings.TrimSpace(e.Word)
		e.Kana = strings.TrimSpace(e.Kana)
		e.Pos = strings.TrimSpace(e.Pos)
		e.Zh = strings.TrimSpace(e.Zh)
		e.Level = strings.TrimSpace(e.Level)
		e.Note = strings.TrimSpace(e.Note)
		if e.ID <= 0 {
			errs = append(errs, fmt.Sprintf("第 %d 条 ID 无效", i+1))
			continue
		}
		if e.Kana == "" || e.Zh == "" {
			errs = append(errs, fmt.Sprintf("#%d 假名或释义为空", e.ID))
			continue
		}
		if e.Word == "" {
			e.Word = e.Kana
		}
		if e.Level == "" {
			e.Level = "义务"
		}
		if e.Pos == "" {
			e.Pos = "名词"
		}
		out = append(out, e)
	}
	return out, errs
}

func computePreview(current, incoming []VocabEntry, invalidErrs []string) ImportPreview {
	curMap := make(map[int]VocabEntry, len(current))
	for _, c := range current {
		curMap[c.ID] = c
	}
	p := ImportPreview{
		TotalIncoming: len(incoming),
		Invalid:       len(invalidErrs),
		InvalidErrors: invalidErrs,
		Samples:       []DiffSample{},
	}
	if len(p.InvalidErrors) > 20 {
		p.InvalidErrors = p.InvalidErrors[:20]
	}
	for _, inc := range incoming {
		old, ok := curMap[inc.ID]
		if !ok {
			p.Added++
			if len(p.Samples) < 40 {
				p.Samples = append(p.Samples, DiffSample{ID: inc.ID, Kind: "add", After: inc})
			}
			continue
		}
		if old != inc {
			p.Modified++
			if len(p.Samples) < 40 {
				oldCopy := old
				p.Samples = append(p.Samples, DiffSample{ID: inc.ID, Kind: "modify", Before: &oldCopy, After: inc})
			}
		} else {
			p.Unchanged++
		}
	}
	return p
}

func (s *Store) PreviewImport(data []byte, format string) (ImportPreview, error) {
	incoming, errs := parseVocabBytes(data, format)
	if len(incoming) == 0 {
		return ImportPreview{Invalid: len(errs), InvalidErrors: errs}, errors.New("no valid entries parsed")
	}
	cur, _, err := s.LoadVocab()
	if err != nil {
		return ImportPreview{}, err
	}
	return computePreview(cur, incoming, errs), nil
}

func (s *Store) ApplyImport(data []byte, format, mode, source, version string) (ImportPreview, VocabMeta, error) {
	incoming, errs := parseVocabBytes(data, format)
	if len(incoming) == 0 {
		return ImportPreview{Invalid: len(errs), InvalidErrors: errs}, VocabMeta{}, errors.New("no valid entries parsed")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, _, err := s.loadVocabLocked()
	if err != nil {
		return ImportPreview{}, VocabMeta{}, err
	}
	preview := computePreview(cur, incoming, errs)
	var next []VocabEntry
	if mode == "replace" {
		seen := map[int]VocabEntry{}
		for _, e := range incoming {
			seen[e.ID] = e
		}
		for _, e := range seen {
			next = append(next, e)
		}
	} else {
		merged := make(map[int]VocabEntry, len(cur)+len(incoming))
		for _, e := range cur {
			merged[e.ID] = e
		}
		for _, e := range incoming {
			merged[e.ID] = e
		}
		for _, e := range merged {
			next = append(next, e)
		}
	}
	sort.Slice(next, func(i, j int) bool { return next[i].ID < next[j].ID })
	if _, err := s.backupCurrentVocabLocked(); err != nil {
		return preview, VocabMeta{}, err
	}
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "vocab.json"), next); err != nil {
		return preview, VocabMeta{}, err
	}
	if version == "" {
		version = "import-" + time.Now().Format("20060102-1504")
	}
	meta := VocabMeta{
		VocabVersion: version,
		UpdatedAt:    time.Now().Format("2006-01-02 15:04"),
		Source:       source,
		WordCount:    len(next),
	}
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "vocab_meta.json"), meta); err != nil {
		return preview, meta, err
	}
	return preview, meta, nil
}

// --- Mistakes ---

func (s *Store) LoadMistakes() ([]MistakeEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadMistakesLocked()
}

func (s *Store) loadMistakesLocked() ([]MistakeEntry, error) {
	raw, err := os.ReadFile(filepath.Join(s.dataDir, "mistakes.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []MistakeEntry{}, nil
		}
		return nil, err
	}
	var list []MistakeEntry
	if err := json.Unmarshal(raw, &list); err != nil {
		return []MistakeEntry{}, nil
	}
	return list, nil
}

func (s *Store) RecordMistake(wordID int) ([]MistakeEntry, error) {
	if wordID <= 0 {
		return nil, errors.New("invalid word id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.loadMistakesLocked()
	if err != nil {
		return nil, err
	}
	now := time.Now().Format("2006-01-02 15:04")
	found := false
	for i := range list {
		if list[i].ID == wordID {
			list[i].Count++
			list[i].LastWrongAt = now
			found = true
			break
		}
	}
	if !found {
		list = append(list, MistakeEntry{ID: wordID, Count: 1, LastWrongAt: now})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].LastWrongAt > list[j].LastWrongAt
	})
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "mistakes.json"), list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) DeleteMistake(wordID int) ([]MistakeEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.loadMistakesLocked()
	if err != nil {
		return nil, err
	}
	var next []MistakeEntry
	for _, m := range list {
		if m.ID != wordID {
			next = append(next, m)
		}
	}
	if next == nil {
		next = []MistakeEntry{}
	}
	if err := writeJSONAtomic(filepath.Join(s.dataDir, "mistakes.json"), next); err != nil {
		return nil, err
	}
	return next, nil
}

func (s *Store) ClearMistakes() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONAtomic(filepath.Join(s.dataDir, "mistakes.json"), []MistakeEntry{})
}

// --- Audio: BGM ---

func (s *Store) ListBgm() ([]BgmTrack, error) {
	tracks := []BgmTrack{}
	for _, bi := range []struct {
		file string
		name string
	}{
		{"bgm_gurenge.m4a", "红莲华（纯音乐·无人声）"},
		{"bgm_classic.mp3", "内置经典背景音乐"},
	} {
		if info, err := fs.Stat(embeddedAssets, "embedded/audio/bgm/"+bi.file); err == nil {
			tracks = append(tracks, BgmTrack{
				ID:      "builtin:" + bi.file,
				Name:    bi.name,
				URL:     "/api/audio/bgm/file/builtin:" + bi.file,
				Builtin: true,
				Size:    info.Size(),
			})
		}
	}
	dir := filepath.Join(s.dataDir, "audio", "bgm")
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if !validAudioEx[ext] {
				continue
			}
			info, _ := e.Info()
			var sz int64
			if info != nil {
				sz = info.Size()
			}
			stem := strings.TrimSuffix(e.Name(), ext)
			tracks = append(tracks, BgmTrack{
				ID:      e.Name(),
				Name:    stem,
				URL:     "/api/audio/bgm/file/" + urlEscapeSegment(e.Name()),
				Builtin: false,
				Size:    sz,
			})
		}
	}
	return tracks, nil
}

func urlEscapeSegment(seg string) string {
	var b strings.Builder
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == ':' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (s *Store) SaveBgmFile(origName string, r io.Reader) (BgmTrack, error) {
	safe, err := safeBaseName(origName)
	if err != nil {
		return BgmTrack{}, err
	}
	ext := strings.ToLower(filepath.Ext(safe))
	if !validAudioEx[ext] {
		return BgmTrack{}, errors.New("不支持的音频格式（支持 mp3/m4a/wav/ogg/flac）")
	}
	data, err := io.ReadAll(io.LimitReader(r, 40<<20))
	if err != nil {
		return BgmTrack{}, err
	}
	if len(data) == 0 {
		return BgmTrack{}, errors.New("空文件")
	}
	target := filepath.Join(s.dataDir, "audio", "bgm", safe)
	if err := writeFileAtomic(target, data); err != nil {
		return BgmTrack{}, err
	}
	return BgmTrack{
		ID:      safe,
		Name:    strings.TrimSuffix(safe, ext),
		URL:     "/api/audio/bgm/file/" + urlEscapeSegment(safe),
		Builtin: false,
		Size:    int64(len(data)),
	}, nil
}

func (s *Store) DeleteBgmFile(name string) error {
	if strings.HasPrefix(name, "builtin:") {
		return errors.New("内置背景音乐不可删除")
	}
	safe, err := safeBaseName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(s.dataDir, "audio", "bgm", safe))
}

func (s *Store) FindWordAudio(id int) (string, bool) {
	if id <= 0 {
		return "", false
	}
	dir := filepath.Join(s.dataDir, "audio", "words")
	for _, ext := range []string{".mp3", ".m4a", ".wav", ".ogg"} {
		p := filepath.Join(dir, strconv.Itoa(id)+ext)
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 100 {
			return p, true
		}
	}
	return "", false
}

// --- Audio: SFX Packs ---

func slotLabel(slot string) string {
	switch slot {
	case "combo1":
		return "1 连击（一撃 / 首杀）"
	case "combo2":
		return "2 连击（二連 / 二杀）"
	case "combo3":
		return "3 连击（三連 / 三杀）"
	case "combo4":
		return "4 连击（四連 / 四杀）"
	case "combo5":
		return "5 连击（五連 / 五杀）"
	case "combo6":
		return "6 连击（神域 / 超神）"
	case "correct":
		return "答对提示音"
	case "wrong":
		return "答错提示音"
	case "start":
		return "开场提示音"
	case "finish":
		return "结算提示音"
	default:
		return slot
	}
}

func (s *Store) ListSfxPacks() ([]SfxPack, error) {
	synthSlots := make([]SfxSlotInfo, 0, len(sfxSlotOrder))
	for _, sl := range sfxSlotOrder {
		synthSlots = append(synthSlots, SfxSlotInfo{Slot: sl, Label: slotLabel(sl), Builtin: true})
	}

	packs := []SfxPack{
		{
			ID:          "wa_synth",
			Name:        "和风清韵（内置合成）",
			Description: "纯 Web Audio 实时合成的太鼓、木鱼、风铃与铜锣音效，无版权顾虑、零文件体积。",
			Kind:        "builtin_synth",
			Editable:    false,
			Deletable:   false,
			Slots:       synthSlots,
		},
	}

	// Only expose embedded "hok" pack if those optional files are present in embeddedAssets.
	hasEmbeddedHok := false
	hokSlots := make([]SfxSlotInfo, 0, len(sfxSlotOrder))
	for _, sl := range sfxSlotOrder {
		info := SfxSlotInfo{Slot: sl, Label: slotLabel(sl)}
		if strings.HasPrefix(sl, "combo") {
			fn := sl + ".m4a"
			if _, err := fs.Stat(embeddedAssets, "embedded/audio/sfx/hok/"+fn); err == nil {
				hasEmbeddedHok = true
				info.FileName = fn
				info.URL = "/api/sfx/packs/hok/file/" + sl
				info.Builtin = true
			}
		}
		hokSlots = append(hokSlots, info)
	}
	if hasEmbeddedHok {
		packs = append(packs, SfxPack{
			ID:          "hok",
			Name:        "王者原声（内嵌）",
			Description: "可选内嵌击杀原声，答对/答错/开场/结算使用轻量和风合成音。",
			Kind:        "builtin_audio",
			Editable:    false,
			Deletable:   false,
			Slots:       hokSlots,
		})
	}

	sfxDir := filepath.Join(s.dataDir, "sfx")
	entries, err := os.ReadDir(sfxDir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			pid := e.Name()
			if !validIDRe.MatchString(pid) {
				continue
			}
			meta := customPackMeta{ID: pid, Name: pid, Description: "自定义音效包"}
			if raw, err := os.ReadFile(filepath.Join(sfxDir, pid, "meta.json")); err == nil {
				_ = json.Unmarshal(raw, &meta)
				if meta.Name == "" {
					meta.Name = pid
				}
			}
			slots := make([]SfxSlotInfo, 0, len(sfxSlotOrder))
			packFiles, _ := os.ReadDir(filepath.Join(sfxDir, pid))
			for _, sl := range sfxSlotOrder {
				info := SfxSlotInfo{Slot: sl, Label: slotLabel(sl)}
				for _, pf := range packFiles {
					if pf.IsDir() {
						continue
					}
					ext := strings.ToLower(filepath.Ext(pf.Name()))
					stem := strings.TrimSuffix(pf.Name(), filepath.Ext(pf.Name()))
					if stem == sl && validAudioEx[ext] {
						info.FileName = pf.Name()
						info.URL = fmt.Sprintf("/api/sfx/packs/%s/file/%s", pid, sl)
						break
					}
				}
				slots = append(slots, info)
			}
			packs = append(packs, SfxPack{
				ID:          pid,
				Name:        meta.Name,
				Description: meta.Description,
				Kind:        "custom",
				Editable:    true,
				Deletable:   pid != "miniworld",
				Slots:       slots,
			})
		}
	}
	return packs, nil
}

func (s *Store) CreateSfxPack(id, name, desc string) (SfxPack, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.TrimSpace(name)
	if !validIDRe.MatchString(id) || id == "wa_synth" {
		return SfxPack{}, errors.New("音效包 ID 须为 1-32 位小写字母/数字/短横线，且不能与内置包重名")
	}
	if name == "" {
		return SfxPack{}, errors.New("音效包名称不能为空")
	}
	dir := filepath.Join(s.dataDir, "sfx", id)
	if _, err := os.Stat(dir); err == nil {
		return SfxPack{}, errors.New("同名音效包已存在")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return SfxPack{}, err
	}
	if err := writeJSONAtomic(filepath.Join(dir, "meta.json"), customPackMeta{
		ID:          id,
		Name:        name,
		Description: strings.TrimSpace(desc),
	}); err != nil {
		return SfxPack{}, err
	}
	packs, err := s.ListSfxPacks()
	if err != nil {
		return SfxPack{}, err
	}
	for _, p := range packs {
		if p.ID == id {
			return p, nil
		}
	}
	return SfxPack{ID: id, Name: name, Description: desc, Kind: "custom", Editable: true, Deletable: true}, nil
}

func (s *Store) SaveSfxSlot(packID, slot, origName string, r io.Reader) error {
	if !validIDRe.MatchString(packID) || packID == "wa_synth" {
		return errors.New("内置合成音效包不支持修改")
	}
	if !validSfxSlots[slot] {
		return errors.New("无效的音效槽位")
	}
	ext := strings.ToLower(filepath.Ext(origName))
	if !validAudioEx[ext] {
		return errors.New("不支持的音频格式（支持 mp3/m4a/wav/ogg/flac）")
	}
	dir := filepath.Join(s.dataDir, "sfx", packID)
	if _, err := os.Stat(dir); err != nil {
		return errors.New("音效包不存在")
	}
	data, err := io.ReadAll(io.LimitReader(r, 12<<20))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("空文件")
	}
	// Remove previous files for this slot.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())) == slot {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	return writeFileAtomic(filepath.Join(dir, slot+ext), data)
}

func (s *Store) DeleteSfxSlot(packID, slot string) error {
	if !validIDRe.MatchString(packID) || packID == "wa_synth" {
		return errors.New("内置合成音效包不支持修改")
	}
	if !validSfxSlots[slot] {
		return errors.New("无效的音效槽位")
	}
	dir := filepath.Join(s.dataDir, "sfx", packID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())) == slot {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

func (s *Store) DeleteSfxPack(packID string) error {
	if !validIDRe.MatchString(packID) || packID == "wa_synth" || packID == "miniworld" {
		return errors.New("内置/预留音效包不可删除")
	}
	return os.RemoveAll(filepath.Join(s.dataDir, "sfx", packID))
}

func (s *Store) FindSfxFile(packID, slot string) (string, bool) {
	if !validIDRe.MatchString(packID) || !validSfxSlots[slot] {
		return "", false
	}
	dir := filepath.Join(s.dataDir, "sfx", packID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if stem == slot && validAudioEx[ext] {
			return filepath.Join(dir, e.Name()), true
		}
	}
	return "", false
}

// --- Multi-mirror Update Helpers (Gitee / Gitea / GitHub / Custom) ---

type MirrorCandidate struct {
	Source string `json:"source"`
	URL    string `json:"url"`
}

func buildRepoRawURL(source, baseURL, repo, branch, relPath string) string {
	repo = strings.Trim(strings.TrimSpace(repo), "/")
	if repo == "" {
		return ""
	}
	if branch == "" {
		branch = "main"
	}
	relPath = strings.TrimPrefix(strings.TrimSpace(relPath), "/")
	switch source {
	case "gitee":
		return fmt.Sprintf("https://gitee.com/%s/raw/%s/%s", repo, branch, relPath)
	case "github":
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", repo, branch, relPath)
	case "gitea":
		base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if base == "" {
			return ""
		}
		return fmt.Sprintf("%s/%s/raw/branch/%s/%s", base, repo, branch, relPath)
	default:
		return ""
	}
}

func (s *Store) UpdateCandidates(cfg Config, kind string) []MirrorCandidate {
	file := "manifests/" + kind + ".json"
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
			u = buildRepoRawURL("gitee", "", cfg.GiteeRepo, cfg.GiteeBranch, file)
		case "github":
			u = buildRepoRawURL("github", "", cfg.GithubRepo, cfg.GithubBranch, file)
		case "gitea":
			u = buildRepoRawURL("gitea", cfg.GiteaBaseUrl, cfg.GiteaRepo, cfg.GiteaBranch, file)
		case "custom":
			if kind == "app" {
				u = strings.TrimSpace(cfg.CustomAppManifestUrl)
			} else {
				u = strings.TrimSpace(cfg.CustomVocabManifestUrl)
			}
		}
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			out = append(out, MirrorCandidate{Source: src, URL: u})
		}
	}
	return out
}

func (s *Store) fetchURL(u string, maxBytes int64) ([]byte, error) {
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return nil, errors.New("仅支持 http/https 更新源地址")
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "jp-word-battle/"+AppVersion)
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
