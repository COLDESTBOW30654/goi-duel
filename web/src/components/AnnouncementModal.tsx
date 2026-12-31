import { useState } from "react";
import type { AnnouncementItem, ChangelogEntry } from "../types";
import { IconClose, IconRefresh } from "./Icons";

interface AnnouncementModalProps {
  announcements: AnnouncementItem[];
  annUpdatedAt: string;
  readIds: string[];
  changelog: ChangelogEntry[];
  onRefresh: () => void;
  onMarkRead: (ids: string[]) => void;
  onClose: () => void;
}

export function AnnouncementModal({
  announcements,
  annUpdatedAt,
  readIds,
  changelog,
  onRefresh,
  onMarkRead,
  onClose,
}: AnnouncementModalProps) {
  const [tab, setTab] = useState<"ann" | "changelog">("ann");
  const readSet = new Set(readIds);
  const unreadIds = announcements.filter((a) => !readSet.has(a.id)).map((a) => a.id);

  const levelBadge = (level: AnnouncementItem["level"]) => {
    if (level === "urgent") return <span className="chip shu">紧急</span>;
    if (level === "important") return <span className="chip ochre">重要</span>;
    return <span className="chip">通知</span>;
  };

  return (
    <div className="goi-dialog-scrim" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal-panel wide">
        <div className="modal-head">
          <h2 className="modal-title">
            <span className="hanko" style={{ width: 32, height: 32, fontSize: 16 }}>
              告
            </span>
            公告与更新日志
          </h2>
          <button className="btn sm subtle" onClick={onClose}>
            <IconClose size={16} />
          </button>
        </div>

        <div className="modal-body">
          <div className="tabs">
            <button
              className={`tab-btn ${tab === "ann" ? "active" : ""}`}
              onClick={() => setTab("ann")}
            >
              仓库公告（{announcements.length}）
              {unreadIds.length > 0 && <span className="unread-dot" style={{ marginLeft: 6 }} />}
            </button>
            <button
              className={`tab-btn ${tab === "changelog" ? "active" : ""}`}
              onClick={() => setTab("changelog")}
            >
              更新日志（{changelog.length}）
            </button>
          </div>

          {tab === "ann" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
              <div className="flex-row">
                <span className="muted-note">
                  {annUpdatedAt ? `更新于 ${annUpdatedAt}` : "尚未拉取远端公告"}
                </span>
                <div className="spacer" />
                {unreadIds.length > 0 && (
                  <button className="btn sm subtle" onClick={() => onMarkRead(unreadIds)}>
                    全部标为已读
                  </button>
                )}
                <button className="btn sm" onClick={onRefresh}>
                  <IconRefresh size={14} />
                  刷新
                </button>
              </div>

              {announcements.length === 0 ? (
                <div className="muted-note" style={{ textAlign: "center", padding: "36px 0" }}>
                  暂无公告
                </div>
              ) : (
                announcements.map((a) => {
                  const unread = !readSet.has(a.id);
                  return (
                    <article
                      key={a.id}
                      style={{
                        border: `1.5px solid ${a.level === "urgent" ? "var(--shu)" : "var(--ink)"}`,
                        borderRadius: 4,
                        padding: "12px 14px",
                        background: a.level === "urgent" ? "var(--shu-tint)" : "var(--washi)",
                      }}
                    >
                      <div className="flex-row" style={{ marginBottom: 6 }}>
                        {unread && <span className="unread-dot" />}
                        {levelBadge(a.level)}
                        {a.pinned && <span className="chip ai">置顶</span>}
                        <strong style={{ fontSize: 14 }}>{a.title}</strong>
                        <div className="spacer" />
                        <span className="muted-note">{a.date}</span>
                      </div>
                      <div style={{ fontSize: 13, lineHeight: 1.65, whiteSpace: "pre-wrap" }}>
                        {a.content}
                      </div>
                      <div className="flex-row" style={{ marginTop: 8 }}>
                        {a.linkUrl && (
                          <a
                            href={a.linkUrl}
                            target="_blank"
                            rel="noreferrer"
                            className="btn sm"
                            style={{ textDecoration: "none" }}
                          >
                            {a.linkText || "打开链接"}
                          </a>
                        )}
                        <div className="spacer" />
                        {unread && (
                          <button className="btn sm subtle" onClick={() => onMarkRead([a.id])}>
                            我知道了
                          </button>
                        )}
                      </div>
                    </article>
                  );
                })
              )}
            </div>
          )}

          {tab === "changelog" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
              <div className="flex-row">
                <span className="muted-note">来源：仓库 CHANGELOG.md / manifests/app.json</span>
                <div className="spacer" />
                <button className="btn sm" onClick={onRefresh}>
                  <IconRefresh size={14} />
                  刷新
                </button>
              </div>
              {changelog.length === 0 ? (
                <div className="muted-note" style={{ textAlign: "center", padding: "36px 0" }}>
                  暂无更新日志
                </div>
              ) : (
                changelog.map((c) => (
                  <div
                    key={`${c.version}-${c.date}`}
                    style={{
                      border: "1.5px solid var(--ink)",
                      borderRadius: 4,
                      padding: "12px 14px",
                      background: "var(--washi)",
                    }}
                  >
                    <div className="flex-row" style={{ marginBottom: 6 }}>
                      <span className="chip ochre mono-path">v{c.version.replace(/^v/, "")}</span>
                      <span className="muted-note">{c.date}</span>
                    </div>
                    <ul style={{ margin: 0, paddingLeft: 20, fontSize: 13, lineHeight: 1.7 }}>
                      {c.items.map((it, idx) => (
                        <li key={idx}>{it}</li>
                      ))}
                    </ul>
                  </div>
                ))
              )}
            </div>
          )}
        </div>

        <div className="modal-foot">
          <button className="btn primary" onClick={onClose}>
            关闭
          </button>
        </div>
      </div>
    </div>
  );
}
