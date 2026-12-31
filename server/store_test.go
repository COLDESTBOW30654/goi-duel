package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreConfigAndVocabLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	cfg, err := s.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.ProgressStart != 1442 || cfg.UpdateSource != "gitee" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	cfg.ProgressStart = 1472
	cfg.ShuffleBags["test"] = []int{1472, 1473, 1474}
	if _, err := s.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	cfg2, _ := s.LoadConfig()
	if cfg2.ProgressStart != 1472 || len(cfg2.ShuffleBags["test"]) != 3 {
		t.Fatalf("config did not persist: %+v", cfg2)
	}

	words, meta, err := s.LoadVocab()
	if err != nil || len(words) != 1999 || meta.Source != "builtin" {
		t.Fatalf("unexpected builtin vocab: len=%d meta=%+v err=%v", len(words), meta, err)
	}

	// Verify exact OCR fixes and preserved katakana words.
	var w1446, w1596, w1472, w1474, w1958, w1851 VocabEntry
	for _, w := range words {
		switch w.ID {
		case 1446:
			w1446 = w
		case 1596:
			w1596 = w
		case 1472:
			w1472 = w
		case 1474:
			w1474 = w
		case 1958:
			w1958 = w
		case 1851:
			w1851 = w
		}
	}
	if w1446.Word != "ノート" || w1596.Word != "ピアノ" {
		t.Fatalf("katakana words corrupted: %+v / %+v", w1446, w1596)
	}
	if w1472.Kana != "はこぶ" || w1474.Word != "橋" || w1958.Word != "零" {
		t.Fatalf("OCR fixes missing: %+v / %+v / %+v", w1472, w1474, w1958)
	}
	if !w1851.Disabled {
		t.Fatalf("duplicate #1851 should be disabled")
	}

	// CSV merge import + preview + backup restore
	csvData := []byte("id,word,kana,pos,zh,level\n1472,運ぶ,はこぶ,动词,搬运；运输,义务\n2000,試験,しけん,名词,考试,高中\n")
	prev, err := s.PreviewImport(csvData, "csv")
	if err != nil || prev.Added != 1 || prev.Modified != 1 {
		t.Fatalf("unexpected preview: %+v err=%v", prev, err)
	}
	_, meta2, err := s.ApplyImport(csvData, "csv", "merge", "test", "v-test")
	if err != nil || meta2.WordCount != 2000 {
		t.Fatalf("unexpected merge meta: %+v err=%v", meta2, err)
	}
	backups, err := s.ListBackups()
	if err != nil || len(backups) == 0 {
		t.Fatalf("expected backup after import: %+v err=%v", backups, err)
	}
	restored, _, err := s.RestoreBackup(backups[0].Name)
	if err != nil || len(restored) != 1999 {
		t.Fatalf("restore failed: len=%d err=%v", len(restored), err)
	}
}

func TestMistakesAndSfxAndTraversal(t *testing.T) {
	s, err := NewStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	if _, err := s.RecordMistake(1443); err != nil {
		t.Fatal(err)
	}
	list, err := s.RecordMistake(1443)
	if err != nil || len(list) != 1 || list[0].Count != 2 {
		t.Fatalf("unexpected mistakes: %+v err=%v", list, err)
	}

	if _, err := safeBaseName("../evil.mp3"); err == nil {
		t.Fatalf("expected path traversal rejection")
	}

	// SFX pack creation, upload, delete
	if _, err := s.CreateSfxPack("custom1", "测试包", "desc"); err != nil {
		t.Fatalf("CreateSfxPack: %v", err)
	}
	if err := s.SaveSfxSlot("custom1", "combo1", "hit.mp3", bytes.NewReader([]byte("ID3fakemp3"))); err != nil {
		t.Fatalf("SaveSfxSlot: %v", err)
	}
	if p, ok := s.FindSfxFile("custom1", "combo1"); !ok || filepath.Ext(p) != ".mp3" {
		t.Fatalf("FindSfxFile failed: %s %v", p, ok)
	}
	if _, err := s.CreateSfxPack("hok", "王者原声", "连击击杀播报音效"); err != nil {
		t.Fatalf("CreateSfxPack hok: %v", err)
	}
	if err := s.SaveSfxSlot("hok", "combo1", "combo1.m4a", bytes.NewReader([]byte("fakem4adata"))); err != nil {
		t.Fatalf("SaveSfxSlot hok combo1: %v", err)
	}
	srv := &Server{store: s}
	req := httptest.NewRequest(http.MethodGet, "/api/sfx/packs/hok/file/combo1", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "fakem4adata" {
		t.Fatalf("expected hok combo1 from data dir, got status=%d body=%q", rec.Code, rec.Body.String())
	}

	if err := s.DeleteSfxPack("wa_synth"); err == nil {
		t.Fatalf("wa_synth built-in pack should not be deletable")
	}
	if err := s.DeleteSfxPack("custom1"); err != nil {
		t.Fatalf("DeleteSfxPack custom1: %v", err)
	}
}

func TestMultiMirrorVocabUpdateAndSHA256(t *testing.T) {
	incoming := []VocabEntry{
		{ID: 1442, Word: "残る", Kana: "のこる", Pos: "动词", Zh: "留下；剩余", Level: "义务"},
	}
	vBytes, _ := json.Marshal(incoming)
	sum := sha256.Sum256(vBytes)
	sha := hex.EncodeToString(sum[:])

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/vocab.json":
			_, _ = w.Write(vBytes)
		case "/manifests/vocab.json":
			_ = json.NewEncoder(w).Encode(VocabManifest{
				VocabVersion: "2027.01.01-r1",
				WordCount:    1,
				URL:          ts.URL + "/vocab.json",
				SHA256:       sha,
			})
		case "/manifests/app.json":
			_ = json.NewEncoder(w).Encode(AppManifest{
				Version:     "2.3.0",
				ReleaseDate: "2027-01-01",
				Notes:       "test update",
				DownloadURL: ts.URL + "/dl",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	s, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	cfg, _ := s.LoadConfig()
	cfg.UpdateSource = "custom"
	cfg.UpdateFallback = false
	cfg.UseReleasesApiFallback = false
	cfg.CustomVocabManifestUrl = ts.URL + "/manifests/vocab.json"
	cfg.CustomAppManifestUrl = ts.URL + "/manifests/app.json"
	_, _ = s.SaveConfig(cfg)

	srv := &Server{store: s}
	req := httptest.NewRequest(http.MethodPost, "/api/vocab/update/apply", bytes.NewBufferString(`{"mode":"merge"}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply update status=%d body=%s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/update/check", nil)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if !bytes.Contains(rec2.Body.Bytes(), []byte(`"hasUpdate":true`)) {
		t.Fatalf("expected hasUpdate=true, got %s", rec2.Body.String())
	}
}

func TestFullRepoURLParsingAndMigration(t *testing.T) {
	p1, ok := parseRepoURL("gitee", "https://gitee.com/coldestbow30654/goi-duel.git/", "main")
	if !ok || p1.RawURL("manifests/app.json") != "https://gitee.com/coldestbow30654/goi-duel/raw/main/manifests/app.json" {
		t.Fatalf("unexpected gitee parse: %+v ok=%v", p1, ok)
	}
	p2, ok := parseRepoURL("gitea", "https://git.blym.top/COLDESTBOW30654/goi-duel", "main")
	if !ok || p2.RawURL("manifests/vocab.json") != "https://git.blym.top/COLDESTBOW30654/goi-duel/raw/branch/main/manifests/vocab.json" {
		t.Fatalf("unexpected gitea parse: %+v ok=%v", p2, ok)
	}
	if p2.ReleasesAPIURL() != "https://git.blym.top/api/v1/repos/COLDESTBOW30654/goi-duel/releases/latest" {
		t.Fatalf("unexpected gitea release api: %s", p2.ReleasesAPIURL())
	}
	p3, ok := parseRepoURL("github", "COLDESTBOW30654/goi-duel", "main")
	if !ok || p3.RawURL("CHANGELOG.md") != "https://raw.githubusercontent.com/COLDESTBOW30654/goi-duel/main/CHANGELOG.md" {
		t.Fatalf("unexpected github shorthand parse: %+v ok=%v", p3, ok)
	}

	cfg := defaultConfig()
	cfg.GiteeRepo = "coldestbow30654/goi-duel"
	cfg.GiteaRepo = ""
	normalizeConfig(&cfg)
	if cfg.GiteeRepo != "https://gitee.com/coldestbow30654/goi-duel" || cfg.GiteaRepo != DefaultGiteaRepoURL {
		t.Fatalf("migration failed: gitee=%q gitea=%q", cfg.GiteeRepo, cfg.GiteaRepo)
	}
}

func TestStageZipSkipsDataAndSupersedesStaleStaged(t *testing.T) {
	// Build a valid test zip containing both 日语单词对战.exe and data/config.json.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fExe, _ := zw.Create("goi-duel/日语单词对战.exe")
	_, _ = fExe.Write([]byte("NEW_EXE_BINARY_V22"))
	fData, _ := zw.Create("goi-duel/data/config.json")
	_, _ = fData.Write([]byte(`{"overwrite":true}`))
	fBat, _ := zw.Create("goi-duel/打开游戏.bat")
	_, _ = fBat.Write([]byte("@echo off\r\n"))
	_ = zw.Close()

	zipBytes := buf.Bytes()
	sum := sha256.Sum256(zipBytes)
	zipSHA := hex.EncodeToString(sum[:])

	remoteVer := "2.3.0"
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/release.zip"):
			_, _ = w.Write(zipBytes)
		case strings.HasPrefix(r.URL.Path, "/manifests/app.json"):
			_ = json.NewEncoder(w).Encode(AppManifest{
				Version:      remoteVer,
				MinVersion:   remoteVer,
				ForceUpdate:  true,
				SilentUpdate: true,
				DownloadURL:  ts.URL + "/release.zip",
				SHA256:       zipSHA,
			})
		case strings.HasPrefix(r.URL.Path, "/manifests/announcements.json"):
			_ = json.NewEncoder(w).Encode(AnnouncementsManifest{
				UpdatedAt: "2026-12-31",
				Items: []AnnouncementItem{
					{ID: "a1", Title: "普通通知", Level: "info", Date: "2026-12-30"},
					{ID: "a2", Title: "紧急通知", Level: "urgent", Pinned: true, Date: "2026-12-31"},
				},
			})
		case strings.HasPrefix(r.URL.Path, "/CHANGELOG.md"):
			_, _ = w.Write([]byte("## 2.2.0 (2027-01-02)\n- test item\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	dataDir := filepath.Join(t.TempDir(), "data")
	s, _ := NewStore(dataDir)
	cfg, _ := s.LoadConfig()
	cfg.UpdateSource = "custom"
	cfg.UpdateFallback = false
	cfg.UseReleasesApiFallback = false
	cfg.CustomAppManifestUrl = ts.URL + "/manifests/app.json"
	cfg.CustomAnnouncementsUrl = ts.URL + "/manifests/announcements.json"
	cfg.CustomChangelogUrl = ts.URL + "/CHANGELOG.md"
	_, _ = s.SaveConfig(cfg)

	// Check + stage v2.3.0 zip
	res1 := s.CheckAppUpdate(cfg)
	if !res1.OK || !res1.IsForced || res1.LatestVersion != "2.3.0" {
		t.Fatalf("unexpected check res1: %+v", res1)
	}
	st, err := s.StageAppUpdate("2.3.0", res1.Downloads, "")
	if err != nil {
		t.Fatalf("StageAppUpdate zip failed: %v", err)
	}
	if st.StagedVersion != "2.3.0" || st.StagedKind != "zip" {
		t.Fatalf("unexpected staged state: %+v", st)
	}
	// Ensure user's data/config.json was NOT overwritten.
	rawCfg, _ := os.ReadFile(filepath.Join(dataDir, "config.json"))
	if strings.Contains(string(rawCfg), `"overwrite":true`) {
		t.Fatalf("zip extraction must never overwrite data/config.json")
	}

	// Refuse missing SHA256
	if _, err := s.StageAppUpdate("2.3.0", []DownloadOption{{Label: "bad", Kind: "exe", URL: ts.URL + "/release.zip"}}, ""); err == nil {
		t.Fatalf("expected missing sha256 rejection")
	}

	// Remote publishes v2.4.0 -> re-check must supersede staged v2.3.0!
	remoteVer = "2.4.0"
	res2 := s.CheckAppUpdate(cfg)
	if !res2.Superseded || res2.LatestVersion != "2.4.0" {
		t.Fatalf("expected supersede to 2.4.0, got %+v", res2)
	}
	if st2 := s.LoadUpdateState(); st2.StagedVersion != "" {
		t.Fatalf("expected stale staged package cleared, got %+v", st2)
	}

	// Announcements & changelog
	anns, _, _, err := s.RefreshAnnouncements(cfg)
	if err != nil || len(anns) != 2 || anns[0].ID != "a2" {
		t.Fatalf("unexpected announcements: %+v err=%v", anns, err)
	}
	cl, _, err := s.RefreshChangelog(cfg)
	if err != nil || len(cl) != 1 || cl[0].Version != "2.2.0" {
		t.Fatalf("unexpected changelog: %+v err=%v", cl, err)
	}
}

func TestFetchLatestReleaseSkipsSourceArchives(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v2.2.0",
			"html_url": "https://example.com/releases/tag/v2.2.0",
			"assets": []map[string]any{
				{"name": "goi-duel-2.2.0-win-x64.zip", "browser_download_url": "https://example.com/releases/download/v2.2.0/goi-duel-2.2.0-win-x64.zip"},
				{"name": "v2.2.0.zip", "browser_download_url": "https://example.com/archive/refs/tags/v2.2.0.zip"},
				{"name": "v2.2.0.tar.gz", "browser_download_url": "https://example.com/archive/refs/tags/v2.2.0.tar.gz"},
			},
		})
	}))
	defer ts.Close()

	s, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	cfg := defaultConfig()
	_, opts, err := s.fetchLatestReleaseAPI(cfg, ResolvedSourceURLs{Source: "gitee", ReleasesAPI: ts.URL})
	if err != nil {
		t.Fatalf("fetchLatestReleaseAPI: %v", err)
	}
	var zipCount int
	for _, o := range opts {
		if o.Kind == "zip" {
			zipCount++
			if !strings.Contains(o.URL, "goi-duel-2.2.0-win-x64.zip") {
				t.Fatalf("unexpected zip option: %+v", o)
			}
		}
	}
	if zipCount != 1 {
		t.Fatalf("expected exactly 1 zip asset (source archive skipped), got %d: %+v", zipCount, opts)
	}

	// Ensure Releases API tag page upgrades manifest generic /releases link instead of duplicating.
	merged := mergeDownloads(
		[]DownloadOption{
			{Label: "Gitee 最新发行", Source: "gitee", Kind: "page", URL: "https://gitee.com/coldestbow30654/goi-duel/releases"},
			{Label: "自建 Gitea 发行", Source: "gitea", Kind: "page", URL: "https://git.blym.top/COLDESTBOW30654/goi-duel/releases"},
			{Label: "GitHub 全量发行", Source: "github", Kind: "page", URL: "https://github.com/COLDESTBOW30654/goi-duel/releases"},
			{Label: "网盘备用", Source: "custom", Kind: "page", URL: "https://pan.example.com/goi"},
		},
		[]DownloadOption{
			{Label: "gitea 发行页 (v2.2.0)", Source: "gitea", Kind: "page", URL: "https://git.blym.top/COLDESTBOW30654/goi-duel/releases/tag/v2.2.0"},
		},
		"",
	)
	if len(merged) != 4 {
		t.Fatalf("expected 4 unique pages (3 repos + 1 custom), got %d: %+v", len(merged), merged)
	}
	if merged[1].Label != "自建 Gitea 发行" || !strings.HasSuffix(merged[1].URL, "/releases/tag/v2.2.0") {
		t.Fatalf("expected gitea entry upgraded in place, got %+v", merged[1])
	}
}

func TestManifestAuthoritativeSkipsReleasesAPI(t *testing.T) {
	apiHit := false
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/manifests/app.json"):
			_ = json.NewEncoder(w).Encode(AppManifest{
				Version: "2.3.0",
				Downloads: []DownloadOption{
					{Label: "Gitee 直链更新 (ZIP)", Source: "gitee", Kind: "zip", URL: ts.URL + "/goi-duel.zip", SHA256: "abc123"},
				},
			})
		default:
			apiHit = true
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	s, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	cfg, _ := s.LoadConfig()
	cfg.UpdateSource = "custom"
	cfg.UpdateFallback = false
	cfg.UseReleasesApiFallback = true
	cfg.CustomAppManifestUrl = ts.URL + "/manifests/app.json"
	cfg.GiteeRepo = ts.URL + "/o/r"
	_, _ = s.SaveConfig(cfg)

	res := s.CheckAppUpdate(cfg)
	if !res.OK || len(res.Downloads) != 1 || res.Downloads[0].Label != "Gitee 直链更新 (ZIP)" {
		t.Fatalf("unexpected manifest-authoritative result: %+v", res)
	}
	if apiHit {
		t.Fatalf("expected Releases API not called when manifest already has downloads")
	}
}

func TestConfigMigrationAndVocabSilentGuard(t *testing.T) {
	// Old config without configVersion should enable SilentVocabUpdate once.
	old := Config{SilentVocabUpdate: false, ConfigVersion: 0}
	normalizeConfig(&old)
	if !old.SilentVocabUpdate || old.ConfigVersion != CurrentConfigVersion {
		t.Fatalf("expected v1->v2 migration to enable silentVocabUpdate, got %+v", old)
	}

	// Explicit opt-out on v2 must stay false.
	explicitOff := Config{SilentVocabUpdate: false, ConfigVersion: CurrentConfigVersion}
	normalizeConfig(&explicitOff)
	if explicitOff.SilentVocabUpdate {
		t.Fatalf("expected explicit opt-out to stay false, got %+v", explicitOff)
	}

	// Real v1 config.json on disk without configVersion should migrate via LoadConfig.
	sMig, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	v1Path := filepath.Join(sMig.DataDir(), "config.json")
	if err := os.WriteFile(v1Path, []byte(`{"silentVocabUpdate":false,"progressStart":1500}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := sMig.LoadConfig()
	if err != nil || !loaded.SilentVocabUpdate || loaded.ConfigVersion != CurrentConfigVersion || loaded.ProgressStart != 1500 {
		t.Fatalf("expected disk v1->v2 migration to enable silentVocabUpdate and keep progressStart, got %+v err=%v", loaded, err)
	}
	// After migration, an explicit opt-out persisted to disk must remain false.
	loaded.SilentVocabUpdate = false
	if _, err := sMig.SaveConfig(loaded); err != nil {
		t.Fatal(err)
	}
	loaded2, err := sMig.LoadConfig()
	if err != nil || loaded2.SilentVocabUpdate {
		t.Fatalf("expected explicit opt-out on disk to stay false, got %+v err=%v", loaded2, err)
	}

	// Teacher manually edits vocab -> LastAppliedRemoteVocabVersion still matches remote, so no clobber!
	incoming := []VocabEntry{{ID: 1442, Word: "残る", Kana: "のこる", Pos: "动词", Zh: "远端旧义", Level: "义务"}}
	vBytes, _ := json.Marshal(incoming)
	sum := sha256.Sum256(vBytes)
	sha := hex.EncodeToString(sum[:])

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/vocab.json"):
			_, _ = w.Write(vBytes)
		case strings.HasPrefix(r.URL.Path, "/manifests/vocab.json"):
			_ = json.NewEncoder(w).Encode(VocabManifest{
				VocabVersion:   DefaultVocabVersion,
				SilentEligible: true,
				URL:            ts.URL + "/vocab.json",
				SHA256:         sha,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	s, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	cfg, _ := s.LoadConfig()
	cfg.UpdateSource = "custom"
	cfg.UpdateFallback = false
	cfg.UseReleasesApiFallback = false
	cfg.CustomVocabManifestUrl = ts.URL + "/manifests/vocab.json"
	_, _ = s.SaveConfig(cfg)

	words, _, _ := s.LoadVocab()
	words[1441].Zh = "老师手动修改"
	if _, err := s.SaveVocab(words, "manual", ""); err != nil {
		t.Fatal(err)
	}

	srv := &Server{store: s, port: 0}
	req := httptest.NewRequest(http.MethodPost, "/api/updates/bootstrap", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if bytes.Contains(rec.Body.Bytes(), []byte(`"vocabUpdated":true`)) {
		t.Fatalf("expected silent update skipped for already-applied remote version, got %s", rec.Body.String())
	}

	s.SetProgress(UpdateProgress{Active: true, Stage: "downloading", Message: "test", Percent: 55})
	reqP := httptest.NewRequest(http.MethodGet, "/api/updates/progress", nil)
	recP := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recP, reqP)
	if !bytes.Contains(recP.Body.Bytes(), []byte(`"percent":55`)) {
		t.Fatalf("expected progress 55, got %s", recP.Body.String())
	}
}

func TestApplyErrorReadAndClear(t *testing.T) {
	s, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	if got := s.ReadApplyError(); got != "" {
		t.Fatalf("expected empty apply error initially, got %q", got)
	}
	if err := os.MkdirAll(s.UpdateDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(s.UpdateDir(), "apply_error.log")
	if err := os.WriteFile(logPath, []byte("\xef\xbb\xbf2026-12-31 19:00:00 file locked"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := &Server{store: s}
	req := httptest.NewRequest(http.MethodGet, "/api/updates/status", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if !bytes.Contains(rec.Body.Bytes(), []byte(`file locked`)) {
		t.Fatalf("expected applyError in status, got %s", rec.Body.String())
	}
	reqD := httptest.NewRequest(http.MethodPost, "/api/updates/apply-error/dismiss", nil)
	recD := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recD, reqD)
	if recD.Code != http.StatusOK || s.ReadApplyError() != "" {
		t.Fatalf("expected apply_error.log cleared, status=%d err=%q", recD.Code, s.ReadApplyError())
	}
}

func TestSnapshotExportImportAndZipSlip(t *testing.T) {
	srcDir := filepath.Join(t.TempDir(), "data")
	s1, _ := NewStore(srcDir)
	cfg, _ := s1.LoadConfig()
	cfg.ProgressStart = 1520
	_, _ = s1.SaveConfig(cfg)
	_, _ = s1.RecordMistake(1445)
	if err := os.WriteFile(filepath.Join(srcDir, "audio", "words", "1445.mp3"), []byte("FAKE_MP3"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Lightweight export excludes audio.
	var liteBuf bytes.Buffer
	if err := s1.ExportSnapshot(&liteBuf, false); err != nil {
		t.Fatalf("ExportSnapshot lite: %v", err)
	}
	zrLite, err := zip.NewReader(bytes.NewReader(liteBuf.Bytes()), int64(liteBuf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zrLite.File {
		if strings.HasPrefix(f.Name, "audio/") {
			t.Fatalf("lite snapshot must exclude audio, got %s", f.Name)
		}
	}

	// 2. Full export includes audio.
	var fullBuf bytes.Buffer
	if err := s1.ExportSnapshot(&fullBuf, true); err != nil {
		t.Fatalf("ExportSnapshot full: %v", err)
	}
	zrFull, err := zip.NewReader(bytes.NewReader(fullBuf.Bytes()), int64(fullBuf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	foundAudio := false
	for _, f := range zrFull.File {
		if f.Name == "audio/words/1445.mp3" {
			foundAudio = true
		}
	}
	if !foundAudio {
		t.Fatalf("full snapshot should include audio/words/1445.mp3")
	}

	// 3. Import full snapshot into fresh store + verify safety backup created.
	s2, _ := NewStore(filepath.Join(t.TempDir(), "data"))
	res, err := s2.ImportSnapshot(bytes.NewReader(fullBuf.Bytes()), int64(fullBuf.Len()))
	if err != nil {
		t.Fatalf("ImportSnapshot: %v", err)
	}
	if !res.RestoredAudio || res.SafetyBackup == "" || res.RestoredFiles < 3 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	cfg2, _ := s2.LoadConfig()
	if cfg2.ProgressStart != 1520 {
		t.Fatalf("expected restored progressStart=1520, got %d", cfg2.ProgressStart)
	}
	if _, err := os.Stat(filepath.Join(s2.DataDir(), "audio", "words", "1445.mp3")); err != nil {
		t.Fatalf("expected restored audio file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s2.DataDir(), "backups", res.SafetyBackup)); err != nil {
		t.Fatalf("expected safety backup zip: %v", err)
	}

	// 4. Reject Zip Slip path traversal.
	var badBuf bytes.Buffer
	bw := zip.NewWriter(&badBuf)
	bf, _ := bw.Create("../evil.json")
	_, _ = bf.Write([]byte(`{}`))
	_ = bw.Close()
	if _, err := s2.ImportSnapshot(bytes.NewReader(badBuf.Bytes()), int64(badBuf.Len())); err == nil {
		t.Fatalf("expected zip slip rejection")
	}

	// 5. Reject malformed core JSON.
	var badJsonBuf bytes.Buffer
	jw := zip.NewWriter(&badJsonBuf)
	jf, _ := jw.Create("config.json")
	_, _ = jf.Write([]byte(`{not valid json`))
	_ = jw.Close()
	if _, err := s2.ImportSnapshot(bytes.NewReader(badJsonBuf.Bytes()), int64(badJsonBuf.Len())); err == nil {
		t.Fatalf("expected invalid config.json rejection")
	}
}

func TestSameInstanceHealthProbe(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	otherDir := filepath.Join(t.TempDir(), "other")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "dataDir": dataDir})
	}))
	defer ts.Close()
	var port int
	parts := strings.Split(ts.URL, ":")
	for _, ch := range parts[len(parts)-1] {
		port = port*10 + int(ch-'0')
	}
	if !probeExistingInstance(port, dataDir) {
		t.Fatalf("expected same dataDir to match existing instance")
	}
	if probeExistingInstance(port, otherDir) {
		t.Fatalf("expected different dataDir not to match existing instance")
	}
}
