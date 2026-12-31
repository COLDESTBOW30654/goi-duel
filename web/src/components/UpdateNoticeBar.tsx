import type { UpdateProgress } from "../types";

interface UpdateNoticeBarProps {
  progress: UpdateProgress | null;
  pendingVocabVersion: string | null;
  stagedVersion: string | null;
  applyError: string;
  restarting: boolean;
  onRefreshVocabNow: () => void;
  onApplyRestart: () => void;
  onDismissApplyError: () => void;
  onDismiss: () => void;
}

export function UpdateNoticeBar({
  progress,
  pendingVocabVersion,
  stagedVersion,
  applyError,
  restarting,
  onRefreshVocabNow,
  onApplyRestart,
  onDismissApplyError,
  onDismiss,
}: UpdateNoticeBarProps) {
  if (restarting) {
    return (
      <div className="goi-dialog-scrim" style={{ zIndex: 450 }}>
        <div className="modal-panel" style={{ width: "min(440px, 92vw)" }}>
          <div className="modal-head">
            <h2 className="modal-title">
              <span className="hanko" style={{ width: 32, height: 32, fontSize: 16 }}>
                更
              </span>
              正在应用更新并重启
            </h2>
          </div>
          <div className="modal-body" style={{ textAlign: "center", padding: "24px 20px" }}>
            <div style={{ fontSize: 14, fontWeight: 700, marginBottom: 10 }}>
              完成后将自动安全刷新当前页面，请稍候…
            </div>
            <div className="goi-progress-track">
              <div className="goi-progress-fill indeterminate" />
            </div>
          </div>
        </div>
      </div>
    );
  }

  const showActive = progress && progress.active && progress.stage !== "idle";
  const showPendingVocab = !!pendingVocabVersion;
  const showStaged = !showActive && !!stagedVersion;
  const showApplyErr = !showActive && !!applyError;
  const showErr = !showActive && !showApplyErr && progress?.stage === "error";

  if (!showActive && !showPendingVocab && !showStaged && !showApplyErr && !showErr) {
    return null;
  }

  return (
    <div
      className={`goi-update-pill ${showErr || showApplyErr ? "is-error" : showPendingVocab || showStaged ? "is-ready" : ""}`}
    >
      {showActive && (
        <>
          <div style={{ fontWeight: 800, fontSize: 12 }}>{progress.message || "正在更新…"}</div>
          {(progress.stage === "downloading" || progress.stage === "extracting") && (
            <div className="goi-progress-track" style={{ marginTop: 6 }}>
              <div
                className={`goi-progress-fill ${progress.percent ? "" : "indeterminate"}`}
                style={progress.percent ? { width: `${progress.percent}%` } : undefined}
              />
            </div>
          )}
        </>
      )}

      {!showActive && showPendingVocab && (
        <div className="flex-row">
          <span style={{ fontWeight: 800, fontSize: 12 }}>
            词库已更新至 {pendingVocabVersion}，本局结束后自动生效
          </span>
          <button className="btn sm subtle" onClick={onRefreshVocabNow}>
            回首页刷新
          </button>
        </div>
      )}

      {!showActive && !showPendingVocab && showStaged && (
        <div className="flex-row">
          <span style={{ fontWeight: 800, fontSize: 12 }}>
            新版本 v{stagedVersion} 已校验就绪
          </span>
          <button className="btn sm primary" onClick={onApplyRestart}>
            重启更新
          </button>
        </div>
      )}

      {showApplyErr && (
        <div className="flex-row">
          <span style={{ fontSize: 12, color: "var(--shu)" }}>
            上次更新替换失败：{applyError}
          </span>
          <button className="btn sm subtle" onClick={onDismissApplyError}>
            关闭
          </button>
        </div>
      )}

      {showErr && !showPendingVocab && !showStaged && (
        <div className="flex-row">
          <span style={{ fontSize: 12, color: "var(--shu)" }}>
            更新失败：{progress?.message}
          </span>
          <button className="btn sm subtle" onClick={onDismiss}>
            关闭
          </button>
        </div>
      )}
    </div>
  );
}
