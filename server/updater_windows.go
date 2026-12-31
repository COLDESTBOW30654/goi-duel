//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Store) ApplyStagedUpdateAndRestart(currentExe string, port int) error {
	st := s.LoadUpdateState()
	if st.StagedPath == "" || st.StagedSHA256 == "" {
		return errors.New("没有已就绪的暂存更新包")
	}
	actual, err := fileSHA256(st.StagedPath)
	if err != nil {
		return fmt.Errorf("读取暂存包失败: %w", err)
	}
	if !strings.EqualFold(actual, st.StagedSHA256) {
		return errors.New("暂存更新包校验失败，请重新下载")
	}

	updateDir := s.UpdateDir()
	exeDir := filepath.Dir(currentExe)
	backupPath := filepath.Join(s.dataDir, "backups", fmt.Sprintf("app_%s.exe.bak", AppVersion))
	batPath := filepath.Join(updateDir, "apply_update.bat")

	extraLines := ""
	for _, base := range []string{"打开游戏.bat", "使用说明.txt"} {
		extra := filepath.Join(updateDir, "extra_"+base)
		if _, err := os.Stat(extra); err == nil {
			extraLines += fmt.Sprintf("copy /y \"%s\" \"%s\" >nul\r\n", extra, filepath.Join(exeDir, base))
		}
	}

	restartArgs := "-no-open"
	if port > 0 {
		restartArgs = fmt.Sprintf("-no-open -port %d", port)
	}

	script := fmt.Sprintf(`@echo off
chcp 65001 >nul
set "PID=%d"
:waitloop
tasklist /FI "PID eq %%PID%%" 2>nul | find /I "%%PID%%" >nul
if not errorlevel 1 (
  timeout /t 1 /nobreak >nul
  goto waitloop
)
if not exist "%s" mkdir "%s"
copy /y "%s" "%s" >nul
copy /y "%s" "%s" >nul
if errorlevel 1 exit /b 1
%sdel /f /q "%s" >nul 2>&1
del /f /q "%s\extra_*" >nul 2>&1
start "" "%s" %s
del /f /q "%%~f0" >nul 2>&1
`,
		os.Getpid(),
		filepath.Dir(backupPath),
		filepath.Dir(backupPath),
		currentExe,
		backupPath,
		st.StagedPath,
		currentExe,
		extraLines,
		st.StagedPath,
		updateDir,
		currentExe,
		restartArgs,
	)

	if err := os.WriteFile(batPath, []byte(script), 0o755); err != nil {
		return err
	}
	s.SetProgress(UpdateProgress{
		Active:        true,
		Stage:         "restarting",
		Message:       fmt.Sprintf("正在应用 v%s 并重启…", st.StagedVersion),
		TargetVersion: st.StagedVersion,
		Percent:       100,
	})
	cmd := exec.Command("cmd.exe", "/c", "start", "", "/min", batPath)
	return cmd.Start()
}
