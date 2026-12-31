import type { AppUpdateCheckResult, UpdateState } from "../types";
import { IconDownload, IconPower, IconRefresh } from "./Icons";

interface ForceUpdateModalProps {
  currentVersion: string;
  state: UpdateState;
  result: AppUpdateCheckResult | null;
  busy: boolean;
  onRecheck: () => void;
  onStage: (preferredUrl?: string) => void;
  onApply: () => void;
  onShutdown: () => void;
}

export function ForceUpdateModal({
  currentVersion,
  state,
  result,
  busy,
  onRecheck,
  onStage,
  onApply,
  onShutdown,
}: ForceUpdateModalProps) {
  const targetVersion = result?.latestVersion || state.forcedVersion || "";
  const minVersion = result?.minVersion || state.minVersion || "";
  const notes = result?.notes || state.forcedNotes || "";
  const downloads = result?.downloads || [];
  const directLinks = downloads.filter((d) => d.kind === "exe" || d.kind === "zip");
  const pageLinks = downloads.filter((d) => d.kind === "page");
  const hasStagedForLatest =
    !!state.stagedVersion && (!targetVersion || state.stagedVersion === targetVersion);

  return (
    <div className="goi-dialog-scrim" style={{ zIndex: 400 }}>
      <div className="modal-panel">
        <div className="modal-head" style={{ background: "var(--shu-tint)" }}>
          <h2 className="modal-title" style={{ color: "var(--shu-deep)" }}>
            <span className="hanko" style={{ width: 32, height: 32, fontSize: 16 }}>
              更
            </span>
            需要更新后继续使用
          </h2>
          <span className="chip shu mono-path">
            v{currentVersion} → v{targetVersion}
          </span>
        </div>

        <div className="modal-body" style={{ display: "flex", flexDirection: "column", gap: 12 }}>
          <div className="flex-row">
            <span className="chip">当前版本 v{currentVersion}</span>
            {minVersion && <span className="chip shu">最低要求 v{minVersion}</span>}
            {targetVersion && <span className="chip ochre">最新版本 v{targetVersion}</span>}
          </div>

          {notes && (
            <div
              style={{
                border: "1.5px solid var(--ink)",
                borderRadius: 4,
                padding: "10px 12px",
                background: "var(--washi)",
                fontSize: 13,
                lineHeight: 1.65,
                whiteSpace: "pre-wrap",
              }}
            >
              {notes}
            </div>
          )}

          {hasStagedForLatest && (
            <div className="chip take" style={{ padding: "8px 12px", fontSize: 13 }}>
              已校验暂存 v{state.stagedVersion}，点击「立即重启应用更新」完成替换。
            </div>
          )}

          {directLinks.length > 0 && !hasStagedForLatest && (
            <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
              <div className="section-label">直链更新（SHA256 校验）</div>
              <div className="flex-row">
                {directLinks.map((d) => (
                  <button
                    key={d.url}
                    className="btn sm primary"
                    disabled={busy || !d.sha256}
                    onClick={() => onStage(d.url)}
                    title={d.sha256 ? `SHA256: ${d.sha256}` : "缺少 SHA256"}
                  >
                    <IconDownload size={14} />
                    {d.label}
                  </button>
                ))}
              </div>
            </div>
          )}

          {(pageLinks.length > 0 || state.forcedUrl) && (
            <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
              <div className="section-label">外部下载页面</div>
              <div className="flex-row">
                {pageLinks.map((d) => (
                  <a
                    key={d.url}
                    href={d.url}
                    target="_blank"
                    rel="noreferrer"
                    className="btn sm"
                    style={{ textDecoration: "none" }}
                  >
                    {d.label}
                  </a>
                ))}
                {pageLinks.length === 0 && state.forcedUrl && (
                  <a
                    href={state.forcedUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="btn sm"
                    style={{ textDecoration: "none" }}
                  >
                    前往下载页
                  </a>
                )}
              </div>
            </div>
          )}
        </div>

        <div className="modal-foot">
          <button className="btn sm danger" onClick={onShutdown}>
            <IconPower size={14} />
            退出程序
          </button>
          <button className="btn sm" onClick={onRecheck} disabled={busy}>
            <IconRefresh size={14} />
            重新检查
          </button>
          {hasStagedForLatest && (
            <button className="btn accent-shu" onClick={onApply} disabled={busy}>
              立即重启应用更新
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
