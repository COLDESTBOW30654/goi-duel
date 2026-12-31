package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
				Version:     "2.1.0",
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
