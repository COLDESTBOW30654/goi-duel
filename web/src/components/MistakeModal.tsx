import type { MistakeEntry, VocabEntry } from "../types";
import { IconClose, IconDownload, IconPlay, IconTrash } from "./Icons";

interface MistakeModalProps {
  mistakes: MistakeEntry[];
  vocab: VocabEntry[];
  onClose: () => void;
  onDelete: (id: number) => void;
  onClearAll: () => void;
  onPracticeAll: () => void;
}

export function MistakeModal({
  mistakes,
  vocab,
  onClose,
  onDelete,
  onClearAll,
  onPracticeAll,
}: MistakeModalProps) {
  const byId = new Map(vocab.map((w) => [w.id, w]));

  const exportCsv = () => {
    if (!mistakes.length) return;
    const esc = (v: string | number) => `"${String(v).replace(/"/g, '""')}"`;
    const lines = [
      ["序号", "汉字", "假名", "词性", "释义", "级别", "错误次数", "最近错答时间"].map(esc).join(","),
      ...mistakes.map((m) => {
        const w = byId.get(m.id);
        return [
          m.id,
          w?.word || "",
          w?.kana || "",
          w?.pos || "",
          w?.zh || "",
          w?.level || "",
          m.count,
          m.lastWrongAt,
        ]
          .map(esc)
          .join(",");
      }),
    ];
    const blob = new Blob(["\ufeff" + lines.join("\r\n")], { type: "text/csv;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "日语单词错题本.csv";
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(a.href), 2000);
  };

  return (
    <div className="modal-backdrop" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal-panel wide">
        <div className="modal-head">
          <h2 className="modal-title">
            <span className="hanko" style={{ width: 32, height: 32, fontSize: 16 }}>
              誤
            </span>
            错题本（{mistakes.length} 词）
          </h2>
          <button className="btn sm subtle" onClick={onClose}>
            <IconClose size={16} />
          </button>
        </div>

        <div className="modal-body">
          <div className="flex-row" style={{ marginBottom: 12 }}>
            <span className="muted-note">
              保存位置：data/mistakes.json（重启 C 盘不丢失，答错或超时自动累计）
            </span>
            <div className="spacer" />
            <button className="btn sm" onClick={exportCsv} disabled={mistakes.length === 0}>
              <IconDownload size={14} />
              导出 CSV
            </button>
            <button
              className="btn sm danger"
              onClick={() => {
                if (mistakes.length && window.confirm("确定清空全部错题记录吗？")) {
                  onClearAll();
                }
              }}
              disabled={mistakes.length === 0}
            >
              <IconTrash size={14} />
              清空
            </button>
          </div>

          {mistakes.length === 0 ? (
            <div style={{ padding: "48px 0", textAlign: "center" }} className="muted-note">
              暂无错题记录。开始一局对战后，答错或超时的单词会自动收录到这里。
            </div>
          ) : (
            <div style={{ border: "1.5px solid var(--ink)", borderRadius: 4, overflow: "hidden" }}>
              <table className="data-table">
                <thead>
                  <tr>
                    <th>#</th>
                    <th>汉字 / 写法</th>
                    <th>假名</th>
                    <th>词性</th>
                    <th>释义</th>
                    <th>错次</th>
                    <th>最近错答</th>
                    <th>操作</th>
                  </tr>
                </thead>
                <tbody>
                  {mistakes.map((m) => {
                    const w = byId.get(m.id);
                    return (
                      <tr key={m.id}>
                        <td style={{ fontVariantNumeric: "tabular-nums" }}>#{m.id}</td>
                        <td style={{ fontWeight: 800 }}>{w?.word || "(词条已删除)"}</td>
                        <td>{w?.kana || "—"}</td>
                        <td>{w?.pos || "—"}</td>
                        <td>{w?.zh || "—"}</td>
                        <td>
                          <span className="chip shu">{m.count} 次</span>
                        </td>
                        <td className="muted-note">{m.lastWrongAt}</td>
                        <td>
                          <button className="btn sm subtle" onClick={() => onDelete(m.id)}>
                            移除
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="modal-foot">
          <button className="btn subtle" onClick={onClose}>
            关闭
          </button>
          <button className="btn accent-shu" onClick={onPracticeAll} disabled={mistakes.length === 0}>
            <IconPlay size={14} />
            开始错题专练
          </button>
        </div>
      </div>
    </div>
  );
}
