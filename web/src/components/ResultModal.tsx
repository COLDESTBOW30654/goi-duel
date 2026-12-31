import type { RoundItemResult } from "../types";
import { IconAlert, IconChevronLeft, IconPlay } from "./Icons";

interface ResultModalProps {
  scores: [number, number];
  bestStreaks: [number, number];
  wrongCounts: [number, number];
  results: RoundItemResult[];
  roundLabel: string;
  canNextGroup?: boolean;
  nextGroupLabel?: string;
  onNextGroup?: () => void;
  onAgain: () => void;
  onPracticeMistakes: (ids: number[]) => void;
  onBackHome: () => void;
}

export function ResultModal({
  scores,
  bestStreaks,
  wrongCounts,
  results,
  roundLabel,
  canNextGroup,
  nextGroupLabel,
  onNextGroup,
  onAgain,
  onPracticeMistakes,
  onBackHome,
}: ResultModalProps) {
  const isDraw = scores[0] === scores[1];
  const blueWins = scores[0] > scores[1];
  const winnerLabel = isDraw ? "引き分け" : blueWins ? "藍方 勝" : "紅方 勝";
  const roundWrongIds = Array.from(
    new Set(
      results
        .filter((r) => r.wrongSides.length > 0 || r.timedOut)
        .map((r) => r.question.entry.id),
    ),
  );

  return (
    <div className="goi-dialog-scrim">
      <div className="modal-panel wide">
        <div className="modal-head">
          <h2 className="modal-title">
            <span className="hanko" style={{ width: 32, height: 32, fontSize: 16 }}>
              終
            </span>
            对局结算 · {roundLabel}
          </h2>
          <span
            className={`chip ${isDraw ? "ochre" : blueWins ? "ai" : "shu"}`}
            style={{ fontSize: 13, padding: "4px 12px" }}
          >
            {winnerLabel}
          </span>
        </div>

        <div className="modal-body">
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 14, marginBottom: 18 }}>
            {([0, 1] as const).map((s) => {
              const isBlue = s === 0;
              const isWinner = !isDraw && scores[s] > scores[1 - s];
              return (
                <div
                  key={s}
                  style={{
                    border: `2px solid ${isWinner ? "var(--take)" : "var(--ink)"}`,
                    borderTop: `6px solid ${isBlue ? "var(--ai)" : "var(--shu)"}`,
                    borderRadius: 6,
                    background: isBlue ? "var(--ai-tint)" : "var(--shu-tint)",
                    padding: "14px 18px",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                  }}
                >
                  <div>
                    <div
                      style={{
                        fontFamily: "var(--font-serif)",
                        fontSize: 22,
                        fontWeight: 900,
                        color: isBlue ? "var(--ai)" : "var(--shu)",
                      }}
                    >
                      {isBlue ? "藍方" : "紅方"} {isWinner ? "· 勝" : ""}
                    </div>
                    <div className="muted-note" style={{ marginTop: 4 }}>
                      最高连对 {bestStreaks[s]} · 答错 {wrongCounts[s]} 次
                    </div>
                  </div>
                  <div
                    style={{
                      fontFamily: "var(--font-serif)",
                      fontSize: 48,
                      fontWeight: 900,
                      lineHeight: 1,
                      fontVariantNumeric: "tabular-nums",
                    }}
                  >
                    {scores[s]}
                  </div>
                </div>
              );
            })}
          </div>

          <div className="section-label" style={{ marginBottom: 8 }}>
            本轮词表（含汉字写法，便于课后复核）
          </div>
          <div style={{ maxHeight: "42vh", overflowY: "auto", border: "1.5px solid var(--ink)", borderRadius: 4 }}>
            <table className="data-table">
              <thead>
                <tr>
                  <th>#</th>
                  <th>汉字 / 写法</th>
                  <th>假名</th>
                  <th>词性</th>
                  <th>释义</th>
                  <th>结果</th>
                </tr>
              </thead>
              <tbody>
                {results.map((r, i) => {
                  const e = r.question.entry;
                  const wrong = r.wrongSides.length > 0 || r.timedOut;
                  return (
                    <tr key={`${e.id}-${i}`}>
                      <td style={{ fontVariantNumeric: "tabular-nums" }}>#{e.id}</td>
                      <td className="jp-text" style={{ fontWeight: 800 }}>{e.word}</td>
                      <td className="jp-text">{e.kana}</td>
                      <td>{e.pos}</td>
                      <td>{e.zh}</td>
                      <td>
                        {r.winner === 0 && <span className="chip ai">藍方得分</span>}
                        {r.winner === 1 && <span className="chip shu">紅方得分</span>}
                        {r.winner === null && r.timedOut && <span className="chip ochre">超时未答</span>}
                        {r.winner === null && r.skipped && <span className="chip">已跳过</span>}
                        {r.winner === null && !r.timedOut && !r.skipped && (
                          <span className="chip">未作答</span>
                        )}
                        {wrong && r.winner !== null && (
                          <span className="chip shu" style={{ marginLeft: 4 }}>
                            有错答
                          </span>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>

        <div className="modal-foot">
          <button className="btn subtle" onClick={onBackHome}>
            <IconChevronLeft size={14} />
            返回设置
          </button>
          {roundWrongIds.length > 0 && (
            <button className="btn" onClick={() => onPracticeMistakes(roundWrongIds)}>
              <IconAlert size={14} />
              专练本轮错题 ({roundWrongIds.length})
            </button>
          )}
          <button className="btn accent-shu" onClick={onAgain}>
            <IconPlay size={14} />
            再来一局
          </button>
          {canNextGroup && onNextGroup && (
            <button className="btn primary" onClick={onNextGroup}>
              <IconPlay size={14} />
              {nextGroupLabel ? `下一组开战 (${nextGroupLabel})` : "切到下一组开战"}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
