package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const MaxSnapshotBytes = 256 << 20 // 256 MB

var snapshotCoreFiles = map[string]bool{
	"config.json":       true,
	"vocab.json":        true,
	"vocab_meta.json":   true,
	"mistakes.json":     true,
	"update_state.json": true,
}

type SnapshotManifest struct {
	App          string `json:"app"`
	AppVersion   string `json:"appVersion"`
	CreatedAt    string `json:"createdAt"`
	IncludeAudio bool   `json:"includeAudio"`
}

type SnapshotImportResult struct {
	RestoredFiles   int    `json:"restoredFiles"`
	RestoredAudio   bool   `json:"restoredAudio"`
	SafetyBackup    string `json:"safetyBackup,omitempty"`
	ManifestCreated string `json:"manifestCreated,omitempty"`
}

func isAllowedSnapshotPath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") || strings.Contains(name, "\\") {
		return false
	}
	if strings.Contains(name, ":") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(name))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return false
	}
	if clean == "manifest.json" {
		return false
	}
	if snapshotCoreFiles[clean] {
		return true
	}
	parts := strings.Split(clean, "/")
	if parts[0] == "backups" {
		return false
	}
	if strings.HasPrefix(clean, "audio/bgm/") && len(parts) == 3 && isAudioFile(parts[2]) {
		return true
	}
	if strings.HasPrefix(clean, "audio/words/") && len(parts) == 3 && isAudioFile(parts[2]) {
		return true
	}
	if strings.HasPrefix(clean, "sfx/") && len(parts) == 3 {
		if !validIDRe.MatchString(parts[1]) {
			return false
		}
		return parts[2] == "meta.json" || isAudioFile(parts[2])
	}
	return false
}

func isAudioFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return validAudioEx[ext]
}

func (s *Store) addFileToZip(zw *zip.Writer, diskPath, zipName string) error {
	info, err := os.Stat(diskPath)
	if err != nil || info.IsDir() {
		return nil
	}
	f, err := os.Open(diskPath)
	if err != nil {
		return err
	}
	defer f.Close()

	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(zipName)
	hdr.Method = zip.Deflate
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

func (s *Store) ExportSnapshot(w io.Writer, includeAudio bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exportSnapshotLocked(w, includeAudio)
}

func (s *Store) exportSnapshotLocked(w io.Writer, includeAudio bool) error {
	zw := zip.NewWriter(w)
	defer zw.Close()

	manifest := SnapshotManifest{
		App:          "goi-duel",
		AppVersion:   AppVersion,
		CreatedAt:    time.Now().Format("2006-01-02 15:04:05"),
		IncludeAudio: includeAudio,
	}
	if mb, err := json.MarshalIndent(manifest, "", "  "); err == nil {
		if mw, err := zw.Create("manifest.json"); err == nil {
			_, _ = mw.Write(append(mb, '\n'))
		}
	}

	for _, name := range []string{"config.json", "vocab.json", "vocab_meta.json", "mistakes.json", "update_state.json"} {
		if err := s.addFileToZip(zw, filepath.Join(s.dataDir, name), name); err != nil {
			return err
		}
	}

	if includeAudio {
		for _, sub := range []string{filepath.Join("audio", "bgm"), filepath.Join("audio", "words"), "sfx"} {
			root := filepath.Join(s.dataDir, sub)
			if _, err := os.Stat(root); err != nil {
				continue
			}
			err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				lower := strings.ToLower(d.Name())
				if strings.HasSuffix(lower, ".tmp") || strings.HasSuffix(lower, ".bak") {
					return nil
				}
				rel, err := filepath.Rel(s.dataDir, p)
				if err != nil {
					return nil
				}
				rel = filepath.ToSlash(rel)
				if !isAllowedSnapshotPath(rel) {
					return nil
				}
				return s.addFileToZip(zw, p, rel)
			})
			if err != nil {
				return err
			}
		}
	}
	return zw.Close()
}

func validateSnapshotCoreJSON(name string, data []byte) error {
	switch name {
	case "config.json":
		var c Config
		return json.Unmarshal(data, &c)
	case "vocab.json":
		var v []VocabEntry
		if err := json.Unmarshal(data, &v); err != nil {
			return err
		}
		if len(v) == 0 {
			return errors.New("vocab.json 不能为空")
		}
		return nil
	case "vocab_meta.json":
		var vm VocabMeta
		return json.Unmarshal(data, &vm)
	case "mistakes.json":
		var m []MistakeEntry
		return json.Unmarshal(data, &m)
	case "update_state.json":
		var u UpdateState
		return json.Unmarshal(data, &u)
	}
	return nil
}

func (s *Store) ImportSnapshot(r io.ReaderAt, size int64) (SnapshotImportResult, error) {
	if size <= 0 || size > MaxSnapshotBytes {
		return SnapshotImportResult{}, errors.New("快照文件大小无效或超过 256MB 限制")
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return SnapshotImportResult{}, fmt.Errorf("快照压缩包无效: %w", err)
	}

	var manifestCreated string
	var validFiles []*zip.File
	corePayload := map[string][]byte{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.Contains(f.Name, "\\") {
			return SnapshotImportResult{}, fmt.Errorf("快照包含非法路径: %s", f.Name)
		}
		if norm == "manifest.json" {
			rc, err := f.Open()
			if err == nil {
				var m SnapshotManifest
				if json.NewDecoder(io.LimitReader(rc, 64<<10)).Decode(&m) == nil {
					manifestCreated = m.CreatedAt
				}
				_ = rc.Close()
			}
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(norm))
		if !isAllowedSnapshotPath(clean) {
			if strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") || strings.HasPrefix(norm, "/") {
				return SnapshotImportResult{}, fmt.Errorf("快照包含越界路径: %s", f.Name)
			}
			continue
		}
		if snapshotCoreFiles[clean] {
			rc, err := f.Open()
			if err != nil {
				return SnapshotImportResult{}, err
			}
			b, err := io.ReadAll(io.LimitReader(rc, 20<<20))
			_ = rc.Close()
			if err != nil {
				return SnapshotImportResult{}, err
			}
			if err := validateSnapshotCoreJSON(clean, b); err != nil {
				return SnapshotImportResult{}, fmt.Errorf("%s 校验失败: %w", clean, err)
			}
			corePayload[clean] = b
		}
		validFiles = append(validFiles, f)
	}

	if len(validFiles) == 0 {
		return SnapshotImportResult{}, errors.New("快照中未找到可恢复的有效数据文件")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Create automatic safety backup of current core files before restoring.
	backupDir := filepath.Join(s.dataDir, "backups")
	_ = os.MkdirAll(backupDir, 0o755)
	backupName := fmt.Sprintf("snapshot_%s.zip", time.Now().Format("20060102_150405"))
	backupPath := filepath.Join(backupDir, backupName)
	if bf, err := os.Create(backupPath); err == nil {
		if err := s.exportSnapshotLocked(bf, false); err != nil {
			_ = bf.Close()
			_ = os.Remove(backupPath)
			backupName = ""
		} else {
			_ = bf.Close()
		}
	} else {
		backupName = ""
	}

	restored := 0
	restoredAudio := false
	for _, f := range validFiles {
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		dest := filepath.Join(s.dataDir, filepath.FromSlash(clean))
		if b, ok := corePayload[clean]; ok {
			if clean == "config.json" {
				var cfg Config
				_ = json.Unmarshal(b, &cfg)
				normalizeConfig(&cfg)
				if err := writeJSONAtomic(dest, cfg); err != nil {
					return SnapshotImportResult{}, err
				}
			} else {
				if err := writeFileAtomic(dest, b); err != nil {
					return SnapshotImportResult{}, err
				}
			}
			restored++
			continue
		}

		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		_ = rc.Close()
		if err != nil {
			continue
		}
		if err := writeFileAtomic(dest, data); err != nil {
			return SnapshotImportResult{}, err
		}
		restored++
		if strings.HasPrefix(clean, "audio/") || strings.HasPrefix(clean, "sfx/") {
			restoredAudio = true
		}
	}

	return SnapshotImportResult{
		RestoredFiles:   restored,
		RestoredAudio:   restoredAudio,
		SafetyBackup:    backupName,
		ManifestCreated: manifestCreated,
	}, nil
}
