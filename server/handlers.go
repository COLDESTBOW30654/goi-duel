package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	store    *Store
	port     int
	shutdown func()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSONBody(r *http.Request, dst any, maxBytes int64) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	return dec.Decode(dst)
}

func (srv *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Health & version
	mux.HandleFunc("GET /api/health", srv.handleHealth)
	mux.HandleFunc("GET /api/version", srv.handleVersion)
	mux.HandleFunc("POST /api/shutdown", srv.handleShutdown)

	// Config
	mux.HandleFunc("GET /api/config", srv.handleGetConfig)
	mux.HandleFunc("PUT /api/config", srv.handlePutConfig)

	// Vocab & backups & import
	mux.HandleFunc("GET /api/vocab", srv.handleGetVocab)
	mux.HandleFunc("PUT /api/vocab", srv.handlePutVocab)
	mux.HandleFunc("POST /api/vocab/reset", srv.handleResetVocab)
	mux.HandleFunc("POST /api/vocab/import/preview", srv.handleVocabImportPreview)
	mux.HandleFunc("POST /api/vocab/import/apply", srv.handleVocabImportApply)
	mux.HandleFunc("GET /api/vocab/backups", srv.handleListBackups)
	mux.HandleFunc("POST /api/vocab/backups/{name}/restore", srv.handleRestoreBackup)

	// Multi-mirror updates, releases, announcements & changelog
	mux.HandleFunc("GET /api/updates/status", srv.handleGetUpdateStatus)
	mux.HandleFunc("GET /api/updates/progress", srv.handleGetUpdateProgress)
	mux.HandleFunc("POST /api/updates/apply-error/dismiss", srv.handleDismissApplyError)
	mux.HandleFunc("POST /api/updates/bootstrap", srv.handleBootstrapUpdates)
	mux.HandleFunc("POST /api/update/check", srv.handleCheckAppUpdate)
	mux.HandleFunc("POST /api/update/stage", srv.handleStageAppUpdate)
	mux.HandleFunc("POST /api/update/apply", srv.handleApplyAppUpdate)
	mux.HandleFunc("GET /api/announcements", srv.handleGetAnnouncements)
	mux.HandleFunc("POST /api/announcements/refresh", srv.handleRefreshAnnouncements)
	mux.HandleFunc("POST /api/announcements/read", srv.handleMarkAnnouncementsRead)
	mux.HandleFunc("GET /api/changelog", srv.handleGetChangelog)
	mux.HandleFunc("POST /api/vocab/update/check", srv.handleCheckVocabUpdate)
	mux.HandleFunc("POST /api/vocab/update/apply", srv.handleApplyVocabUpdate)

	// Data snapshot export & import
	mux.HandleFunc("GET /api/snapshot/export", srv.handleExportSnapshot)
	mux.HandleFunc("POST /api/snapshot/import", srv.handleImportSnapshot)

	// Mistakes
	mux.HandleFunc("GET /api/mistakes", srv.handleGetMistakes)
	mux.HandleFunc("POST /api/mistakes/record", srv.handleRecordMistake)
	mux.HandleFunc("DELETE /api/mistakes/{id}", srv.handleDeleteMistake)
	mux.HandleFunc("DELETE /api/mistakes", srv.handleClearMistakes)

	// BGM & Word audio
	mux.HandleFunc("GET /api/audio/bgm", srv.handleListBgm)
	mux.HandleFunc("POST /api/audio/bgm", srv.handleUploadBgm)
	mux.HandleFunc("DELETE /api/audio/bgm/{name}", srv.handleDeleteBgm)
	mux.HandleFunc("GET /api/audio/bgm/file/{name}", srv.handleServeBgm)
	mux.HandleFunc("GET /api/audio/word/{id}", srv.handleServeWordAudio)

	// SFX Packs
	mux.HandleFunc("GET /api/sfx/packs", srv.handleListSfxPacks)
	mux.HandleFunc("POST /api/sfx/packs", srv.handleCreateSfxPack)
	mux.HandleFunc("DELETE /api/sfx/packs/{packId}", srv.handleDeleteSfxPack)
	mux.HandleFunc("POST /api/sfx/packs/{packId}/slot/{slot}", srv.handleUploadSfxSlot)
	mux.HandleFunc("DELETE /api/sfx/packs/{packId}/slot/{slot}", srv.handleDeleteSfxSlot)
	mux.HandleFunc("GET /api/sfx/packs/{packId}/file/{slot}", srv.handleServeSfxFile)

	// Static embedded frontend with SPA fallback
	webFS, err := fs.Sub(embeddedWeb, "embedded/web")
	if err != nil {
		panic(err)
	}
	fileSrv := http.FileServer(http.FS(webFS))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "接口不存在")
			return
		}
		clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(r.URL.Path)), "/")
		if clean == "" {
			clean = "index.html"
		}
		if _, err := fs.Stat(webFS, clean); err != nil {
			indexBytes, iErr := fs.ReadFile(webFS, "index.html")
			if iErr != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(indexBytes)
			return
		}
		if strings.HasSuffix(clean, ".html") {
			w.Header().Set("Cache-Control", "no-store")
		}
		fileSrv.ServeHTTP(w, r)
	})

	return mux
}

func (srv *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"appVersion":   AppVersion,
		"vocabVersion": DefaultVocabVersion,
		"dataDir":      srv.store.DataDir(),
	})
}

func (srv *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	_, meta, _ := srv.store.LoadVocab()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":      AppVersion,
		"buildTime":    BuildTime,
		"vocabVersion": meta.VocabVersion,
		"vocabUpdated": meta.UpdatedAt,
		"vocabSource":  meta.Source,
		"wordCount":    meta.WordCount,
		"dataDir":      srv.store.DataDir(),
	})
}

func (srv *Server) handleShutdown(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	if srv.shutdown != nil {
		go func() {
			time.Sleep(120 * time.Millisecond)
			srv.shutdown()
		}()
	}
}

func (srv *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := srv.store.LoadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (srv *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg Config
	if err := readJSONBody(r, &cfg, 4<<20); err != nil {
		writeErr(w, http.StatusBadRequest, "配置 JSON 无效: "+err.Error())
		return
	}
	saved, err := srv.store.SaveConfig(cfg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (srv *Server) handleGetVocab(w http.ResponseWriter, _ *http.Request) {
	words, meta, err := srv.store.LoadVocab()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"words": words, "meta": meta})
}

func (srv *Server) handlePutVocab(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Words   []VocabEntry `json:"words"`
		Version string       `json:"version"`
		Source  string       `json:"source"`
	}
	if err := readJSONBody(r, &body, 12<<20); err != nil {
		writeErr(w, http.StatusBadRequest, "词库 JSON 无效: "+err.Error())
		return
	}
	if body.Source == "" {
		body.Source = "manual"
	}
	meta, err := srv.store.SaveVocab(body.Words, body.Source, body.Version)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	words, _, _ := srv.store.LoadVocab()
	writeJSON(w, http.StatusOK, map[string]any{"words": words, "meta": meta})
}

func (srv *Server) handleResetVocab(w http.ResponseWriter, _ *http.Request) {
	words, meta, err := srv.store.ResetVocab()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"words": words, "meta": meta})
}

func readImportPayload(r *http.Request) ([]byte, string, string, string, error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			return nil, "", "", "", err
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			return nil, "", "", "", errors.New("缺少上传文件")
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 12<<20))
		if err != nil {
			return nil, "", "", "", err
		}
		format := strings.ToLower(strings.TrimPrefix(filepath.Ext(hdr.Filename), "."))
		if format != "json" && format != "csv" {
			format = ""
		}
		return data, format, r.FormValue("mode"), hdr.Filename, nil
	}
	var body struct {
		Content string `json:"content"`
		Format  string `json:"format"`
		Mode    string `json:"mode"`
		Name    string `json:"name"`
	}
	if err := readJSONBody(r, &body, 12<<20); err != nil {
		return nil, "", "", "", err
	}
	return []byte(body.Content), body.Format, body.Mode, body.Name, nil
}

func (srv *Server) handleVocabImportPreview(w http.ResponseWriter, r *http.Request) {
	data, format, _, _, err := readImportPayload(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	prev, err := srv.store.PreviewImport(data, format)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "preview": prev})
		return
	}
	writeJSON(w, http.StatusOK, prev)
}

func (srv *Server) handleVocabImportApply(w http.ResponseWriter, r *http.Request) {
	data, format, mode, name, err := readImportPayload(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if mode != "replace" {
		mode = "merge"
	}
	source := "import"
	if name != "" {
		source = "import:" + name
	}
	prev, meta, err := srv.store.ApplyImport(data, format, mode, source, "")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	words, _, _ := srv.store.LoadVocab()
	writeJSON(w, http.StatusOK, map[string]any{"preview": prev, "meta": meta, "words": words})
}

func (srv *Server) handleListBackups(w http.ResponseWriter, _ *http.Request) {
	list, err := srv.store.ListBackups()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []BackupInfo{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (srv *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	words, meta, err := srv.store.RestoreBackup(name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"words": words, "meta": meta})
}

// --- Multi-mirror Updates, Releases, Announcements & Changelog ---

func (srv *Server) handleGetUpdateStatus(w http.ResponseWriter, _ *http.Request) {
	cfg, _ := srv.store.LoadConfig()
	st := srv.store.LoadUpdateState()
	writeJSON(w, http.StatusOK, map[string]any{
		"currentVersion": AppVersion,
		"state":          st,
		"sources":        srv.store.ResolveSources(cfg),
		"applyError":     srv.store.ReadApplyError(),
	})
}

func (srv *Server) handleDismissApplyError(w http.ResponseWriter, _ *http.Request) {
	if err := srv.store.ClearApplyError(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (srv *Server) handleExportSnapshot(w http.ResponseWriter, r *http.Request) {
	includeAudio := r.URL.Query().Get("includeAudio") == "1" || strings.EqualFold(r.URL.Query().Get("includeAudio"), "true")
	filename := fmt.Sprintf("goi-duel-data-%s.zip", time.Now().Format("20060102-1504"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if err := srv.store.ExportSnapshot(w, includeAudio); err != nil {
		writeErr(w, http.StatusInternalServerError, "导出快照失败: "+err.Error())
	}
}

func (srv *Server) handleImportSnapshot(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(MaxSnapshotBytes); err != nil {
		writeErr(w, http.StatusBadRequest, "解析快照上传失败: "+err.Error())
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "缺少快照文件")
		return
	}
	defer file.Close()

	tmp, err := os.CreateTemp("", "goi-snapshot-*.zip")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	written, err := io.Copy(tmp, io.LimitReader(file, MaxSnapshotBytes+1))
	_ = tmp.Close()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取快照失败: "+err.Error())
		return
	}
	if written > MaxSnapshotBytes {
		writeErr(w, http.StatusBadRequest, "快照超过 256MB 限制")
		return
	}
	rf, err := os.Open(tmpPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rf.Close()

	res, err := srv.store.ImportSnapshot(rf, written)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = hdr
	writeJSON(w, http.StatusOK, res)
}

func (srv *Server) handleCheckAppUpdate(w http.ResponseWriter, _ *http.Request) {
	cfg, _ := srv.store.LoadConfig()
	res := srv.store.CheckAppUpdate(cfg)
	st := srv.store.LoadUpdateState()
	writeJSON(w, http.StatusOK, map[string]any{
		"result": res,
		"state":  st,
	})
}

func (srv *Server) handleStageAppUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PreferredURL string `json:"preferredUrl"`
	}
	_ = readJSONBody(r, &body, 1<<16)
	cfg, _ := srv.store.LoadConfig()
	// Always re-fetch remote first to ensure we stage the latest version.
	res := srv.store.CheckAppUpdate(cfg)
	if !res.OK {
		writeErr(w, http.StatusBadGateway, res.Error)
		return
	}
	if !res.HasUpdate {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"message": "当前已是最新版本",
			"result":  res,
			"state":   srv.store.LoadUpdateState(),
		})
		return
	}
	st, err := srv.store.StageAppUpdate(res.LatestVersion, res.Downloads, body.PreferredURL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": res,
		"state":  st,
	})
}

func (srv *Server) handleGetUpdateProgress(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, srv.store.GetProgress())
}

func (srv *Server) handleApplyAppUpdate(w http.ResponseWriter, _ *http.Request) {
	exe, err := os.Executable()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := srv.store.ApplyStagedUpdateAndRestart(exe, srv.port); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	if srv.shutdown != nil {
		go func() {
			time.Sleep(180 * time.Millisecond)
			srv.shutdown()
		}()
	}
}

func (srv *Server) handleGetAnnouncements(w http.ResponseWriter, _ *http.Request) {
	st := srv.store.LoadUpdateState()
	items := st.Announcements
	if items == nil {
		items = []AnnouncementItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"updatedAt": st.AnnUpdatedAt,
	})
}

func (srv *Server) handleRefreshAnnouncements(w http.ResponseWriter, _ *http.Request) {
	cfg, _ := srv.store.LoadConfig()
	items, updatedAt, src, err := srv.store.RefreshAnnouncements(cfg)
	if err != nil {
		st := srv.store.LoadUpdateState()
		cached := st.Announcements
		if cached == nil {
			cached = []AnnouncementItem{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        false,
			"error":     err.Error(),
			"items":     cached,
			"updatedAt": st.AnnUpdatedAt,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"source":    src,
		"items":     items,
		"updatedAt": updatedAt,
	})
}

func (srv *Server) handleMarkAnnouncementsRead(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := readJSONBody(r, &body, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, "参数无效")
		return
	}
	cfg, err := srv.store.LoadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	seen := map[string]bool{}
	for _, id := range cfg.ReadAnnouncementIDs {
		seen[id] = true
	}
	for _, id := range body.IDs {
		if id != "" && !seen[id] {
			seen[id] = true
			cfg.ReadAnnouncementIDs = append(cfg.ReadAnnouncementIDs, id)
		}
	}
	saved, err := srv.store.SaveConfig(cfg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (srv *Server) handleGetChangelog(w http.ResponseWriter, _ *http.Request) {
	cfg, _ := srv.store.LoadConfig()
	entries, src, err := srv.store.RefreshChangelog(cfg)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"entries": entries,
			"error":   err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"source":  src,
		"entries": entries,
	})
}

func (srv *Server) handleBootstrapUpdates(w http.ResponseWriter, _ *http.Request) {
	cfg, err := srv.store.LoadConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !cfg.AutoCheckUpdates {
		writeJSON(w, http.StatusOK, map[string]any{
			"skipped": true,
			"state":   srv.store.LoadUpdateState(),
			"sources": srv.store.ResolveSources(cfg),
		})
		return
	}

	// Use per-request timeout so concurrent calls never race on shared httpClient.
	const bootTimeout = 4 * time.Second
	srv.store.SetProgress(UpdateProgress{
		Active:  true,
		Stage:   "checking",
		Message: "正在检查更新与公告…",
	})

	appRes := srv.store.checkAppUpdateWithTimeout(cfg, bootTimeout)
	annItems, annUpdatedAt, _, annErr := srv.store.RefreshAnnouncementsWithTimeout(cfg, bootTimeout)
	_, _, _ = srv.store.RefreshChangelogWithTimeout(cfg, bootTimeout)

	vocabUpdated := false
	vocabVersion := ""
	vocabError := ""
	var updatedWords []VocabEntry
	var updatedMeta *VocabMeta
	st := srv.store.LoadUpdateState()
	lastAppliedRemote := st.LastAppliedRemoteVocabVersion
	if lastAppliedRemote == "" {
		lastAppliedRemote = DefaultVocabVersion
	}

	if cfg.SilentVocabUpdate {
		if m, src, vBytes, err := srv.fetchVocabManifestAndDataWithTimeout(cfg, bootTimeout); err == nil {
			if m.SilentEligible &&
				sha256Re.MatchString(strings.ToLower(strings.TrimSpace(m.SHA256))) &&
				m.VocabVersion != "" &&
				m.VocabVersion != lastAppliedRemote {
				srv.store.SetProgress(UpdateProgress{
					Active:        true,
					Stage:         "vocab_updating",
					Message:       fmt.Sprintf("正在静默更新词库 %s…", m.VocabVersion),
					TargetVersion: m.VocabVersion,
				})
				if _, meta, err := srv.store.ApplyImport(vBytes, "json", "merge", "silent:"+src.Source, m.VocabVersion); err == nil {
					vocabUpdated = true
					vocabVersion = meta.VocabVersion
					updatedWords, _, _ = srv.store.LoadVocab()
					mCopy := meta
					updatedMeta = &mCopy
					srv.store.mu.Lock()
					st2 := srv.store.loadUpdateStateLocked()
					st2.LastAppliedRemoteVocabVersion = m.VocabVersion
					_ = writeJSONAtomic(srv.store.updateStatePath(), st2)
					st = st2
					srv.store.mu.Unlock()
				} else {
					vocabError = "词库静默更新写入失败：" + err.Error()
				}
			}
		} else {
			vocabError = "词库静默检查失败：" + err.Error()
		}
	}

	st = srv.store.LoadUpdateState()
	if cfg.SilentAppUpdate && appRes.OK && appRes.HasUpdate && appRes.SilentUpdate && st.StagedVersion != appRes.LatestVersion {
		if nextSt, err := srv.store.StageAppUpdate(appRes.LatestVersion, appRes.Downloads, ""); err == nil {
			st = nextSt
		}
	} else if st.StagedVersion != "" {
		srv.store.SetProgress(UpdateProgress{
			Active:        false,
			Stage:         "ready",
			Message:       fmt.Sprintf("新版本 v%s 已就绪", st.StagedVersion),
			TargetVersion: st.StagedVersion,
			Percent:       100,
		})
	} else if vocabUpdated {
		srv.store.SetProgress(UpdateProgress{
			Active:        false,
			Stage:         "done",
			Message:       fmt.Sprintf("词库已更新至 %s", vocabVersion),
			TargetVersion: vocabVersion,
			Percent:       100,
		})
	} else if vocabError != "" && appRes.OK {
		srv.store.SetProgress(UpdateProgress{
			Active:  false,
			Stage:   "error",
			Message: vocabError,
		})
	} else {
		srv.store.SetProgress(UpdateProgress{Active: false, Stage: "idle", Message: ""})
	}

	resp := map[string]any{
		"skipped":       false,
		"appCheck":      appRes,
		"state":         st,
		"sources":       srv.store.ResolveSources(cfg),
		"vocabUpdated":  vocabUpdated,
		"vocabVersion":  vocabVersion,
		"vocabError":    vocabError,
		"applyError":    srv.store.ReadApplyError(),
		"annRefreshed":  annErr == nil,
		"announcements": annItems,
		"annUpdatedAt":  annUpdatedAt,
	}
	if vocabUpdated && updatedMeta != nil {
		resp["words"] = updatedWords
		resp["meta"] = updatedMeta
	}
	writeJSON(w, http.StatusOK, resp)
}

func (srv *Server) fetchVocabManifestAndData(cfg Config) (*VocabManifest, MirrorCandidate, []byte, error) {
	return srv.fetchVocabManifestAndDataWithTimeout(cfg, 0)
}

func (srv *Server) fetchVocabManifestAndDataWithTimeout(cfg Config, timeout time.Duration) (*VocabManifest, MirrorCandidate, []byte, error) {
	cands := srv.store.UpdateCandidates(cfg, "vocab")
	if len(cands) == 0 {
		return nil, MirrorCandidate{}, nil, errors.New("未配置更新源")
	}
	var errs []string
	for _, c := range cands {
		raw, err := srv.store.fetchURLWithTimeout(c.URL, 1<<20, true, timeout)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", c.Source, err))
			continue
		}
		var m VocabManifest
		if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), &m); err != nil {
			errs = append(errs, fmt.Sprintf("%s: 清单格式无效", c.Source))
			continue
		}
		dataURL := strings.TrimSpace(m.URL)
		if dataURL == "" && strings.TrimSpace(m.Path) != "" {
			switch c.Source {
			case "gitee":
				if p, ok := parseRepoURL("gitee", cfg.GiteeRepo, cfg.GiteeBranch); ok {
					dataURL = p.RawURL(m.Path)
				}
			case "gitea":
				if p, ok := parseRepoURL("gitea", cfg.GiteaRepo, cfg.GiteaBranch); ok {
					dataURL = p.RawURL(m.Path)
				}
			case "github":
				if p, ok := parseRepoURL("github", cfg.GithubRepo, cfg.GithubBranch); ok {
					dataURL = p.RawURL(m.Path)
				}
			}
		}
		if dataURL == "" {
			errs = append(errs, fmt.Sprintf("%s: 清单缺少词库文件地址", c.Source))
			continue
		}
		vBytes, err := srv.store.fetchURLWithTimeout(dataURL, 15<<20, true, timeout)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s 词库下载失败: %v", c.Source, err))
			continue
		}
		if err := verifySHA256(vBytes, m.SHA256); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", c.Source, err))
			continue
		}
		return &m, c, vBytes, nil
	}
	return nil, MirrorCandidate{}, nil, errors.New(strings.Join(errs, "；"))
}

func (srv *Server) handleCheckVocabUpdate(w http.ResponseWriter, _ *http.Request) {
	cfg, _ := srv.store.LoadConfig()
	_, curMeta, _ := srv.store.LoadVocab()
	cands := srv.store.UpdateCandidates(cfg, "vocab")
	if len(cands) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"configured":     false,
			"currentVersion": curMeta.VocabVersion,
			"message":        "尚未配置更新源仓库（Gitee / GitHub / Gitea / 自定义地址）",
		})
		return
	}
	m, src, vBytes, err := srv.fetchVocabManifestAndData(cfg)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"configured":     true,
			"ok":             false,
			"currentVersion": curMeta.VocabVersion,
			"error":          "检查词库更新失败：" + err.Error(),
		})
		return
	}
	prev, pErr := srv.store.PreviewImport(vBytes, "json")
	if pErr != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"configured": true,
			"ok":         false,
			"error":      "远端词库解析失败：" + pErr.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":     true,
		"ok":             true,
		"source":         src.Source,
		"currentVersion": curMeta.VocabVersion,
		"latestVersion":  m.VocabVersion,
		"hasUpdate":      m.VocabVersion != curMeta.VocabVersion || prev.Added > 0 || prev.Modified > 0,
		"updatedAt":      m.UpdatedAt,
		"notes":          m.Notes,
		"wordCount":      m.WordCount,
		"preview":        prev,
	})
}

func (srv *Server) handleApplyVocabUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"` // merge | replace
	}
	_ = readJSONBody(r, &body, 1<<20)
	if body.Mode != "replace" {
		body.Mode = "merge"
	}
	cfg, _ := srv.store.LoadConfig()
	m, src, vBytes, err := srv.fetchVocabManifestAndData(cfg)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "拉取词库更新失败："+err.Error())
		return
	}
	prev, meta, err := srv.store.ApplyImport(vBytes, "json", body.Mode, "remote:"+src.Source, m.VocabVersion)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	words, _, _ := srv.store.LoadVocab()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"source":  src.Source,
		"preview": prev,
		"meta":    meta,
		"words":   words,
	})
}

// --- Mistakes ---

func (srv *Server) handleGetMistakes(w http.ResponseWriter, _ *http.Request) {
	list, err := srv.store.LoadMistakes()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (srv *Server) handleRecordMistake(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID int `json:"id"`
	}
	if err := readJSONBody(r, &body, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, "参数无效")
		return
	}
	list, err := srv.store.RecordMistake(body.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (srv *Server) handleDeleteMistake(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "ID 无效")
		return
	}
	list, err := srv.store.DeleteMistake(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (srv *Server) handleClearMistakes(w http.ResponseWriter, _ *http.Request) {
	if err := srv.store.ClearMistakes(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, []MistakeEntry{})
}

// --- Audio ---

func (srv *Server) handleListBgm(w http.ResponseWriter, _ *http.Request) {
	tracks, err := srv.store.ListBgm()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tracks)
}

func (srv *Server) handleUploadBgm(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(40 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "上传解析失败: "+err.Error())
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		files = r.MultipartForm.File["file"]
	}
	if len(files) == 0 {
		writeErr(w, http.StatusBadRequest, "未选择音频文件")
		return
	}
	var added []BgmTrack
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		tr, err := srv.store.SaveBgmFile(fh.Filename, f)
		_ = f.Close()
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		added = append(added, tr)
	}
	all, _ := srv.store.ListBgm()
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "tracks": all})
}

func (srv *Server) handleDeleteBgm(w http.ResponseWriter, r *http.Request) {
	rawName, err := url.PathUnescape(r.PathValue("name"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "文件名无效")
		return
	}
	if err := srv.store.DeleteBgmFile(rawName); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	all, _ := srv.store.ListBgm()
	writeJSON(w, http.StatusOK, all)
}

func serveAudioContentType(ext string) string {
	switch strings.ToLower(ext) {
	case ".m4a":
		return "audio/mp4"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".flac":
		return "audio/flac"
	default:
		if ct := mime.TypeByExtension(ext); ct != "" {
			return ct
		}
		return "application/octet-stream"
	}
}

func (srv *Server) handleServeBgm(w http.ResponseWriter, r *http.Request) {
	name, err := url.PathUnescape(r.PathValue("name"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(name, "builtin:") {
		fn := strings.TrimPrefix(name, "builtin:")
		safe, err := safeBaseName(fn)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data, err := embeddedAssets.ReadFile("embedded/audio/bgm/" + safe)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", serveAudioContentType(filepath.Ext(safe)))
		http.ServeContent(w, r, safe, time.Time{}, bytes.NewReader(data))
		return
	}
	safe, err := safeBaseName(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(srv.store.DataDir(), "audio", "bgm", safe)
	if _, err := os.Stat(full); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", serveAudioContentType(filepath.Ext(safe)))
	http.ServeFile(w, r, full)
}

func (srv *Server) handleServeWordAudio(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	full, ok := srv.store.FindWordAudio(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", serveAudioContentType(filepath.Ext(full)))
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

// --- SFX Packs ---

func (srv *Server) handleListSfxPacks(w http.ResponseWriter, _ *http.Request) {
	packs, err := srv.store.ListSfxPacks()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, packs)
}

func (srv *Server) handleCreateSfxPack(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSONBody(r, &body, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, "参数无效")
		return
	}
	p, err := srv.store.CreateSfxPack(body.ID, body.Name, body.Description)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	packs, _ := srv.store.ListSfxPacks()
	writeJSON(w, http.StatusOK, map[string]any{"pack": p, "packs": packs})
}

func (srv *Server) handleDeleteSfxPack(w http.ResponseWriter, r *http.Request) {
	if err := srv.store.DeleteSfxPack(r.PathValue("packId")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	packs, _ := srv.store.ListSfxPacks()
	writeJSON(w, http.StatusOK, packs)
}

func (srv *Server) handleUploadSfxSlot(w http.ResponseWriter, r *http.Request) {
	packID := r.PathValue("packId")
	slot := r.PathValue("slot")
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "上传解析失败")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "未选择音频文件")
		return
	}
	defer f.Close()
	if err := srv.store.SaveSfxSlot(packID, slot, hdr.Filename, f); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	packs, _ := srv.store.ListSfxPacks()
	writeJSON(w, http.StatusOK, packs)
}

func (srv *Server) handleDeleteSfxSlot(w http.ResponseWriter, r *http.Request) {
	if err := srv.store.DeleteSfxSlot(r.PathValue("packId"), r.PathValue("slot")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	packs, _ := srv.store.ListSfxPacks()
	writeJSON(w, http.StatusOK, packs)
}

func (srv *Server) handleServeSfxFile(w http.ResponseWriter, r *http.Request) {
	packID := r.PathValue("packId")
	slot := r.PathValue("slot")
	if packID == "hok" && validSfxSlots[slot] && strings.HasPrefix(slot, "combo") {
		fn := slot + ".m4a"
		if data, err := embeddedAssets.ReadFile("embedded/audio/sfx/hok/" + fn); err == nil {
			w.Header().Set("Content-Type", "audio/mp4")
			http.ServeContent(w, r, fn, time.Time{}, bytes.NewReader(data))
			return
		}
	}
	full, ok := srv.store.FindSfxFile(packID, slot)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", serveAudioContentType(filepath.Ext(full)))
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}
