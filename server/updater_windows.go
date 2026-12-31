//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const winSynchronize = 0x00100000

type applyUpdateExtra struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
}

type applyUpdatePlan struct {
	PID         int                `json:"pid"`
	CurrentExe  string             `json:"currentExe"`
	StagedPath  string             `json:"stagedPath"`
	BackupPath  string             `json:"backupPath"`
	UpdateDir   string             `json:"updateDir"`
	ExeDir      string             `json:"exeDir"`
	ErrorLog    string             `json:"errorLog"`
	RestartArgs []string           `json:"restartArgs"`
	Extras      []applyUpdateExtra `json:"extras"`
}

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

func copyFileOverwrite(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func waitForPIDExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	h, err := syscall.OpenProcess(winSynchronize, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	_, _ = syscall.WaitForSingleObject(h, uint32(timeout/time.Millisecond))
}

func runApplyUpdateHelper(planPath string) error {
	raw, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	var plan applyUpdatePlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return err
	}

	writeErrLog := func(e error) error {
		if plan.ErrorLog != "" {
			msg := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), e.Error())
			_ = os.MkdirAll(filepath.Dir(plan.ErrorLog), 0o755)
			_ = os.WriteFile(plan.ErrorLog, []byte(msg), 0o644)
		}
		return e
	}

	waitForPIDExit(plan.PID, 20*time.Second)

	if err := copyFileOverwrite(plan.CurrentExe, plan.BackupPath); err != nil {
		return writeErrLog(fmt.Errorf("backup failed: %w", err))
	}

	var lastErr error
	copied := false
	for i := 0; i < 12; i++ {
		if err := copyFileOverwrite(plan.StagedPath, plan.CurrentExe); err == nil {
			copied = true
			break
		} else {
			lastErr = err
			time.Sleep(350 * time.Millisecond)
		}
	}
	if !copied {
		return writeErrLog(fmt.Errorf("replace executable failed: %w", lastErr))
	}

	for _, ex := range plan.Extras {
		if _, err := os.Stat(ex.Src); err == nil {
			if err := copyFileOverwrite(ex.Src, ex.Dst); err != nil {
				return writeErrLog(fmt.Errorf("copy extra %s failed: %w", filepath.Base(ex.Dst), err))
			}
		}
	}

	cmd := exec.Command(plan.CurrentExe, plan.RestartArgs...)
	cmd.Dir = plan.ExeDir
	if err := cmd.Start(); err != nil {
		return writeErrLog(fmt.Errorf("relaunch failed: %w", err))
	}
	return nil
}

func cleanupFinishedUpdateFiles(exePath string) {
	updateDir := filepath.Join(filepath.Dir(exePath), "update")
	planPath := filepath.Join(updateDir, "apply_update.json")
	if _, err := os.Stat(planPath); err != nil {
		return
	}
	// Give the just-finished staged.exe helper a moment to exit before deleting it.
	for i := 0; i < 10; i++ {
		staged := filepath.Join(updateDir, "staged.exe")
		err := os.Remove(staged)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	_ = os.Remove(planPath)
	_ = os.Remove(filepath.Join(updateDir, "apply_update.ps1"))
	if entries, err := os.ReadDir(updateDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "extra_") {
				_ = os.Remove(filepath.Join(updateDir, e.Name()))
			}
		}
	}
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
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		return err
	}
	exeDir := filepath.Dir(currentExe)
	backupPath := filepath.Join(s.dataDir, "backups", fmt.Sprintf("app_%s.exe.bak", AppVersion))
	planPath := filepath.Join(updateDir, "apply_update.json")
	errorLog := filepath.Join(updateDir, "apply_error.log")
	_ = os.Remove(errorLog)

	var extras []applyUpdateExtra
	for _, base := range []string{"打开游戏.bat", "使用说明.txt"} {
		extra := filepath.Join(updateDir, "extra_"+base)
		if _, err := os.Stat(extra); err == nil {
			extras = append(extras, applyUpdateExtra{
				Src: extra,
				Dst: filepath.Join(exeDir, base),
			})
		}
	}

	restartArgs := []string{"-no-open"}
	if port > 0 {
		restartArgs = append(restartArgs, "-port", fmt.Sprintf("%d", port))
	}

	plan := applyUpdatePlan{
		PID:         os.Getpid(),
		CurrentExe:  currentExe,
		StagedPath:  st.StagedPath,
		BackupPath:  backupPath,
		UpdateDir:   updateDir,
		ExeDir:      exeDir,
		ErrorLog:    errorLog,
		RestartArgs: restartArgs,
		Extras:      extras,
	}
	planBytes, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(planPath, planBytes, 0o644); err != nil {
		return err
	}

	s.SetProgress(UpdateProgress{
		Active:        true,
		Stage:         "restarting",
		Message:       fmt.Sprintf("正在应用 v%s 并重启…", st.StagedVersion),
		TargetVersion: st.StagedVersion,
		Percent:       100,
	})

	cmd := exec.Command(st.StagedPath, "-apply-update", planPath)
	cmd.Dir = exeDir
	return cmd.Start()
}
