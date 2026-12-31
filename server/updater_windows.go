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
)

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

const applyUpdatePS1 = "param([Parameter(Mandatory=$true)][string]$ConfigPath)\r\n" +
	"$ErrorActionPreference = 'Stop'\r\n" +
	"$plan = $null\r\n" +
	"try {\r\n" +
	"  $raw = [System.IO.File]::ReadAllText($ConfigPath, [System.Text.Encoding]::UTF8)\r\n" +
	"  $plan = $raw | ConvertFrom-Json\r\n" +
	"  $deadline = (Get-Date).AddSeconds(20)\r\n" +
	"  while ((Get-Date) -lt $deadline) {\r\n" +
	"    $proc = Get-Process -Id $plan.pid -ErrorAction SilentlyContinue\r\n" +
	"    if (-not $proc) { break }\r\n" +
	"    Start-Sleep -Milliseconds 250\r\n" +
	"  }\r\n" +
	"  $backupDir = Split-Path -Parent $plan.backupPath\r\n" +
	"  if ($backupDir -and -not (Test-Path -LiteralPath $backupDir)) {\r\n" +
	"    New-Item -ItemType Directory -Force -Path $backupDir | Out-Null\r\n" +
	"  }\r\n" +
	"  Copy-Item -LiteralPath $plan.currentExe -Destination $plan.backupPath -Force\r\n" +
	"  $copied = $false\r\n" +
	"  $lastErr = $null\r\n" +
	"  for ($i = 0; $i -lt 12; $i++) {\r\n" +
	"    try {\r\n" +
	"      Copy-Item -LiteralPath $plan.stagedPath -Destination $plan.currentExe -Force\r\n" +
	"      $copied = $true\r\n" +
	"      break\r\n" +
	"    } catch {\r\n" +
	"      $lastErr = $_\r\n" +
	"      Start-Sleep -Milliseconds 350\r\n" +
	"    }\r\n" +
	"  }\r\n" +
	"  if (-not $copied) { throw $lastErr }\r\n" +
	"  foreach ($ex in $plan.extras) {\r\n" +
	"    if (Test-Path -LiteralPath $ex.src) {\r\n" +
	"      Copy-Item -LiteralPath $ex.src -Destination $ex.dst -Force\r\n" +
	"    }\r\n" +
	"  }\r\n" +
	"  Remove-Item -LiteralPath $plan.stagedPath -Force -ErrorAction SilentlyContinue\r\n" +
	"  foreach ($ex in $plan.extras) {\r\n" +
	"    Remove-Item -LiteralPath $ex.src -Force -ErrorAction SilentlyContinue\r\n" +
	"  }\r\n" +
	"  if ($plan.restartArgs -and $plan.restartArgs.Count -gt 0) {\r\n" +
	"    Start-Process -FilePath $plan.currentExe -ArgumentList $plan.restartArgs -WorkingDirectory $plan.exeDir | Out-Null\r\n" +
	"  } else {\r\n" +
	"    Start-Process -FilePath $plan.currentExe -WorkingDirectory $plan.exeDir | Out-Null\r\n" +
	"  }\r\n" +
	"  Remove-Item -LiteralPath $ConfigPath -Force -ErrorAction SilentlyContinue\r\n" +
	"  Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue\r\n" +
	"} catch {\r\n" +
	"  $msg = \"$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss') $($_.Exception.Message)\"\r\n" +
	"  if ($plan -and $plan.errorLog) {\r\n" +
	"    [System.IO.File]::WriteAllText($plan.errorLog, $msg, [System.Text.Encoding]::UTF8)\r\n" +
	"  }\r\n" +
	"  exit 1\r\n" +
	"}\r\n"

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
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		return err
	}
	exeDir := filepath.Dir(currentExe)
	backupPath := filepath.Join(s.dataDir, "backups", fmt.Sprintf("app_%s.exe.bak", AppVersion))
	psPath := filepath.Join(updateDir, "apply_update.ps1")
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
	if err := os.WriteFile(psPath, []byte(applyUpdatePS1), 0o644); err != nil {
		return err
	}

	s.SetProgress(UpdateProgress{
		Active:        true,
		Stage:         "restarting",
		Message:       fmt.Sprintf("正在应用 v%s 并重启…", st.StagedVersion),
		TargetVersion: st.StagedVersion,
		Percent:       100,
	})

	cmd := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-ExecutionPolicy", "Bypass",
		"-WindowStyle", "Hidden",
		"-File", psPath,
		"-ConfigPath", planPath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW (do not combine with DETACHED_PROCESS)
	}
	return cmd.Start()
}
