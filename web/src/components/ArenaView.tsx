import type { AppConfig, QuizQuestion } from "../types";
import type { SpeakSource } from "../audio/engine";
import type { BattlePhase, SideBannerState } from "../game/useBattle";
import { COMBO_LABELS } from "../game/questionGen";
import {
  IconChevronLeft,
  IconFlag,
  IconFullscreen,
  IconMusic,
  IconPause,
  IconPlay,
  IconSkip,
  IconVolume,
  IconVolumeOff,
} from "./Icons";

interface ArenaViewProps {
  cfg: AppConfig;
  phase: BattlePhase;
  index: number;
  total: number;
  question: QuizQuestion | null;
  scores: [number, number];
  streaks: [number, number];
  wrongOpts: [number[], number[]];
  cooldowns: [boolean, boolean];
  correctReveal: { side: 0 | 1 | null; idx: number } | null;
  banner: SideBannerState | null;
  timeLeft: number;
  winFlashSide: 0 | 1 | null;
  speakSource: SpeakSource;
  roundLabel: string;
  onAnswer: (side: 0 | 1, optIdx: number) => void;
  onReplay: () => void;
  onTogglePause: () => void;
  onSkip: () => void;
  onFinishEarly: () => void;
  onBackHome: () => void;
  onToggleBgm: () => void;
  onToggleSfx: () => void;
  onToggleFullscreen: () => void;
}

const SIDE_KEYS: readonly [readonly string[], readonly string[]] = [
  ["A", "S", "D", "F"],
  ["J", "K", "L", ";"],
];

export function ArenaView({
  cfg,
  phase,
  index,
  total,
  question,
  scores,
  streaks,
  wrongOpts,
  cooldowns,
  correctReveal,
  banner,
  timeLeft,
  winFlashSide,
  speakSource,
  roundLabel,
  onAnswer,
  onReplay,
  onTogglePause,
  onSkip,
  onFinishEarly,
  onBackHome,
  onToggleBgm,
  onToggleSfx,
  onToggleFullscreen,
}: ArenaViewProps) {
  const labels = COMBO_LABELS[cfg.comboTheme] || COMBO_LABELS.wa;
  const pct = total > 0 ? Math.min(100, ((index + (phase === "revealing" ? 1 : 0)) / total) * 100) : 0;
  const revealed = phase === "revealing" && correctReveal !== null;

  const sourceBadge =
    speakSource === "local" ? (
      <span className="chip take">本地语音</span>
    ) : speakSource === "system" ? (
      <span className="chip ai">系统朗读</span>
    ) : speakSource === "none" ? (
      <span className="chip shu">未检测到日语语音包</span>
    ) : null;

  return (
    <>
      <header className="arena-header">
        <button className="btn sm subtle" onClick={onBackHome} title="返回首页">
          <IconChevronLeft size={14} />
          返回
        </button>

        <div className="arena-progress">
          <span className="prog-num">
            第 {Math.min(index + 1, total)} / {total} 题
          </span>
          <div className="prog-track">
            <div className="prog-fill" style={{ width: `${pct}%` }} />
          </div>
        </div>

        <span className="chip ochre">{roundLabel}</span>

        {cfg.timeLimit > 0 && (
          <span className={`timer-badge ${timeLeft <= 3 && phase === "playing" ? "urgent" : ""}`}>
            {timeLeft}s
          </span>
        )}

        <div className="spacer" />

        <button className="btn sm" onClick={onTogglePause} title="暂停/继续 (空格)">
          {phase === "paused" ? <IconPlay size={14} /> : <IconPause size={14} />}
          {phase === "paused" ? "继续" : "暂停"}
        </button>
        <button className="btn sm" onClick={onSkip} disabled={phase !== "playing" && phase !== "revealing"}>
          <IconSkip size={14} />
          跳过
        </button>
        <button className="btn sm" onClick={onFinishEarly}>
          <IconFlag size={14} />
          结束
        </button>
        <button className={`btn sm ${cfg.bgmEnabled ? "active" : ""}`} onClick={onToggleBgm} title="背景音乐">
          <IconMusic size={14} />
        </button>
        <button className={`btn sm ${cfg.sfxEnabled ? "active" : ""}`} onClick={onToggleSfx} title="音效">
          {cfg.sfxEnabled ? <IconVolume size={14} /> : <IconVolumeOff size={14} />}
        </button>
        <button className="btn sm subtle" onClick={onToggleFullscreen} title="全屏">
          <IconFullscreen size={14} />
        </button>
      </header>

      <main className="arena-body">
        <section className="question-stage">
          {question && (
            <>
              <div className="q-meta">
                <span className="chip">#{question.entry.id}</span>
                <span className={`chip ${question.type === "kana2zh" ? "ai" : "shu"}`}>
                  {question.typeLabel}
                </span>
                <span className="chip">{question.entry.pos}</span>
                <span className="chip">{question.entry.level}</span>
              </div>

              <div className="q-prompt">{question.prompt}</div>

              {question.type === "kana2zh" && (
                <div className="q-audio-row">
                  <button className="btn sm" onClick={onReplay}>
                    <IconVolume size={14} />
                    重听假名读音
                  </button>
                  {sourceBadge}
                </div>
              )}

              <div className={`q-hint ${revealed && cfg.showExp ? "revealed" : ""}`}>
                {revealed && cfg.showExp ? `正解：${question.explain}` : question.hint}
              </div>
            </>
          )}
        </section>

        <div className="duel-grid">
          {([0, 1] as const).map((side) => {
            const isBlue = side === 0;
            const sideClass = isBlue ? "ai" : "shu";
            const sideName = isBlue ? "藍方" : "紅方";
            const sealChar = isBlue ? "藍" : "紅";
            const showBanner = banner?.side === side;

            return (
              <div key={side} style={{ display: "contents" }}>
                <section
                  className={`side-panel ${sideClass} ${winFlashSide === side ? "flash-win" : ""}`}
                >
                  <div className="side-top">
                    <div className={`hanko side-seal ${isBlue ? "ai" : ""}`}>{sealChar}</div>
                    <span className="side-label">{sideName}</span>
                    {cooldowns[side] && <span className="side-cooldown">答错冷却中</span>}
                    <span className="side-score">{scores[side]}</span>
                  </div>

                  <div className="streak-row">
                    {labels.map((lb, li) => (
                      <span
                        key={lb.zh}
                        className={`streak-pip ${streaks[side] > li ? "lit" : ""} ${
                          li === 5 && streaks[side] >= 6 ? "max" : ""
                        }`}
                      >
                        {lb.zh}
                      </span>
                    ))}
                  </div>

                  <div className="opts-grid">
                    {question?.options.map((optText, optIdx) => {
                      const isWrong = wrongOpts[side].includes(optIdx);
                      const isCorrect =
                        revealed &&
                        correctReveal?.idx === optIdx &&
                        (correctReveal.side === side || correctReveal.side === null);
                      const isRevealCorrectOther =
                        revealed && correctReveal?.idx === optIdx && correctReveal.side !== side;
                      const isDim = revealed && !isCorrect && !isRevealCorrectOther;
                      const cls = [
                        "opt-card",
                        isWrong ? "wrong" : "",
                        isCorrect || isRevealCorrectOther ? "correct" : "",
                        isDim ? "dim" : "",
                      ]
                        .filter(Boolean)
                        .join(" ");

                      return (
                        <button
                          key={`${index}-${side}-${optIdx}`}
                          className={cls}
                          disabled={phase !== "playing" || isWrong || cooldowns[side]}
                          onClick={() => onAnswer(side, optIdx)}
                        >
                          <span className="opt-key">{SIDE_KEYS[side][optIdx]}</span>
                          <span className="opt-text">{optText}</span>
                        </button>
                      );
                    })}
                  </div>

                  {showBanner && (
                    <div className={`side-stamp-banner ${isBlue ? "ai" : ""}`}>{banner.text}</div>
                  )}
                </section>

                {side === 0 && (
                  <div className="vs-divider">
                    <div className="vs-line" />
                    <div className="hanko ink vs-seal">対</div>
                    <div className="vs-line" />
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </main>

      {phase === "paused" && (
        <div className="pause-overlay">
          <div className="pause-card">
            <div className="hanko" style={{ width: 52, height: 52, fontSize: 26 }}>
              休
            </div>
            <h2>対局一時停止</h2>
            <p className="muted-note">按空格键或点击下方按钮继续比赛</p>
            <div className="flex-row">
              <button className="btn primary" onClick={onTogglePause}>
                <IconPlay size={14} />
                继续对战
              </button>
              <button className="btn" onClick={onSkip}>
                <IconSkip size={14} />
                跳过本题
              </button>
              <button className="btn danger" onClick={onBackHome}>
                返回首页
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
