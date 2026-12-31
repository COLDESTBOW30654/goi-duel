import type {
  AppConfig,
  LevelFilter,
  MistakeEntry,
  PosFilter,
  QuestionMode,
  RangeMode,
  VersionInfo,
  VocabEntry,
} from "../types";
import { computeRangeBounds, filterPoolWords } from "../game/questionGen";
import {
  IconAlert,
  IconBell,
  IconBook,
  IconChevronLeft,
  IconChevronRight,
  IconFullscreen,
  IconMusic,
  IconPlay,
  IconPower,
  IconSettings,
  IconVolume,
  IconVolumeOff,
} from "./Icons";

interface HomeViewProps {
  cfg: AppConfig;
  vocab: VocabEntry[];
  mistakes: MistakeEntry[];
  version: VersionInfo | null;
  unreadCount: number;
  pinnedBanner: { id: string; title: string; content: string } | null;
  onUpdateCfg: (patch: Partial<AppConfig>) => void;
  onStart: () => void;
  onOpenMistakes: () => void;
  onOpenVocab: () => void;
  onOpenAnnouncements: () => void;
  onDismissBanner: (id: string) => void;
  onOpenSettings: () => void;
  onToggleFullscreen: () => void;
  onShutdown: () => void;
}

const LEVELS: Array<{ id: LevelFilter; label: string }> = [
  { id: "all", label: "全部" },
  { id: "义务", label: "义务" },
  { id: "高中", label: "高中" },
];

const POS_LIST: Array<{ id: PosFilter; label: string }> = [
  { id: "all", label: "全部" },
  { id: "名词", label: "名词" },
  { id: "动词", label: "动词" },
  { id: "形容词", label: "形容词" },
  { id: "副词", label: "副词" },
  { id: "其他", label: "其他" },
];

const ROUND_SIZES = [10, 15, 20, 30];
const QUESTION_MODES: Array<{ id: QuestionMode; label: string }> = [
  { id: "mixed", label: "混合" },
  { id: "kana2zh", label: "仮名→意味" },
  { id: "zh2kana", label: "意味→仮名" },
];
const TIME_LIMITS = [
  { value: 0, label: "不限时" },
  { value: 10, label: "10 秒" },
  { value: 15, label: "15 秒" },
  { value: 20, label: "20 秒" },
];

export function HomeView({
  cfg,
  vocab,
  mistakes,
  version,
  unreadCount,
  pinnedBanner,
  onUpdateCfg,
  onStart,
  onOpenMistakes,
  onOpenVocab,
  onOpenAnnouncements,
  onDismissBanner,
  onOpenSettings,
  onToggleFullscreen,
  onShutdown,
}: HomeViewProps) {
  const maxId = vocab.reduce((m, w) => (w.disabled ? m : Math.max(m, w.id)), 1);
  const currentPool = filterPoolWords(vocab, mistakes, cfg);
  const takeCount = Math.min(cfg.roundSize, currentPool.length);

  const curStart = Math.max(1, Math.min(maxId, cfg.progressStart));
  const curEnd = Math.min(maxId, curStart + cfg.groupSize - 1);
  const revEnd = Math.max(1, curStart - 1);
  const revStart = Math.max(1, curStart - cfg.groupSize);

  const rangeCards: Array<{ id: RangeMode; title: string; meta: string }> = [
    { id: "current", title: "当前组新词", meta: `序号 ${curStart}–${curEnd}` },
    { id: "review", title: "上一组复习", meta: `序号 ${revStart}–${revEnd}` },
    { id: "learned", title: "已背累计", meta: `序号 1–${revEnd}` },
    { id: "all", title: "全词库抽题", meta: `序号 1–${maxId}` },
    { id: "mistakes", title: "错题专练", meta: `累计 ${mistakes.length} 词` },
    { id: "custom", title: "自定义范围", meta: `${cfg.customFrom}–${cfg.customTo}` },
  ];

  const activeBounds = computeRangeBounds(cfg, maxId);

  const shiftGroup = (dir: -1 | 1) => {
    const next = Math.max(1, Math.min(maxId - cfg.groupSize + 1, curStart + dir * cfg.groupSize));
    onUpdateCfg({ progressStart: next, rangeMode: "current" });
  };

  return (
    <>
      <header className="home-header">
        <div className="brand-mark">
          <div className="hanko brand-seal">語</div>
          <div>
            <h1 className="brand-title">語彙対決 · 日语单词对战</h1>
            <div className="brand-sub">假名听辨抢答 · 双人课堂版 · 离线持久化</div>
          </div>
        </div>

        <div className="flex-row">
          <button
            className={`btn sm ${cfg.bgmEnabled ? "active" : ""}`}
            onClick={() => onUpdateCfg({ bgmEnabled: !cfg.bgmEnabled })}
            title="开关背景音乐"
          >
            <IconMusic size={14} />
            {cfg.bgmEnabled ? "音乐开" : "音乐关"}
          </button>
          <button
            className={`btn sm ${cfg.sfxEnabled ? "active" : ""}`}
            onClick={() => onUpdateCfg({ sfxEnabled: !cfg.sfxEnabled })}
            title="开关音效"
          >
            {cfg.sfxEnabled ? <IconVolume size={14} /> : <IconVolumeOff size={14} />}
            {cfg.sfxEnabled ? "音效开" : "音效关"}
          </button>
          <button className="btn sm" onClick={onOpenMistakes}>
            <IconAlert size={14} />
            错题本 ({mistakes.length})
          </button>
          <button className="btn sm" onClick={onOpenVocab}>
            <IconBook size={14} />
            词库管理
          </button>
          <button className="btn sm" onClick={onOpenAnnouncements}>
            <IconBell size={14} />
            公告
            {unreadCount > 0 && <span className="unread-dot" />}
          </button>
          <button className="btn sm" onClick={onOpenSettings}>
            <IconSettings size={14} />
            设置
          </button>
          <button className="btn sm subtle" onClick={onToggleFullscreen} title="全屏显示">
            <IconFullscreen size={14} />
          </button>
          <button className="btn sm subtle danger" onClick={onShutdown} title="退出程序">
            <IconPower size={14} />
          </button>
        </div>
      </header>

      {pinnedBanner && (
        <div className="ann-banner">
          <span className="chip ochre">公告</span>
          <strong>{pinnedBanner.title}</strong>
          <span className="muted-note" style={{ flex: 1, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
            {pinnedBanner.content}
          </span>
          <button className="btn sm subtle" onClick={onOpenAnnouncements}>
            查看
          </button>
          <button className="btn sm subtle" onClick={() => onDismissBanner(pinnedBanner.id)}>
            忽略
          </button>
        </div>
      )}

      <main className="home-main">
        <section className="setup-sheet">
          <div className="setup-hero">
            <div className="hero-left">
              <div className="hero-kicker">CLASSROOM DUEL · 授業用</div>
              <h2 className="hero-heading">点击即战 · 同题抢答</h2>
            </div>
            <div className="hero-sides">
              <div className="side-pill ai">
                <span>藍方</span>
                <code>A S D F</code>
              </div>
              <span className="hanko ink" style={{ width: 30, height: 30, fontSize: 15 }}>
                対
              </span>
              <div className="side-pill shu">
                <span>紅方</span>
                <code>J K L ;</code>
              </div>
            </div>
          </div>

          <div className="setup-body">
            {/* 学习进度推进 */}
            <div className="setup-section">
              <div className="section-label">学习进度推进</div>
              <div className="progress-strip">
                <button className="btn sm" onClick={() => shiftGroup(-1)} disabled={curStart <= 1}>
                  <IconChevronLeft size={14} />
                  上一组
                </button>
                <span className="progress-range">
                  #{curStart} – #{curEnd}
                </span>
                <button
                  className="btn sm"
                  onClick={() => shiftGroup(1)}
                  disabled={curEnd >= maxId}
                >
                  下一组
                  <IconChevronRight size={14} />
                </button>
                <span className="muted-note" style={{ marginLeft: 6 }}>
                  每组
                </span>
                <select
                  className="field"
                  style={{ padding: "4px 8px" }}
                  value={cfg.groupSize}
                  onChange={(e) => onUpdateCfg({ groupSize: Number(e.target.value) })}
                >
                  {[15, 20, 30, 40, 50].map((n) => (
                    <option key={n} value={n}>
                      {n} 词
                    </option>
                  ))}
                </select>
                {cfg.rangeMode === "custom" && (
                  <div className="flex-row" style={{ marginLeft: "auto" }}>
                    <span className="muted-note">自定义</span>
                    <input
                      className="field"
                      type="number"
                      min={1}
                      max={maxId}
                      style={{ width: 76, padding: "4px 8px" }}
                      value={cfg.customFrom}
                      onChange={(e) => {
                        const v = Math.max(1, Math.min(maxId, Number(e.target.value) || 1));
                        onUpdateCfg({ customFrom: v, customTo: Math.max(v, cfg.customTo) });
                      }}
                    />
                    <span className="muted-note">至</span>
                    <input
                      className="field"
                      type="number"
                      min={1}
                      max={maxId}
                      style={{ width: 76, padding: "4px 8px" }}
                      value={cfg.customTo}
                      onChange={(e) => {
                        const v = Math.max(cfg.customFrom, Math.min(maxId, Number(e.target.value) || cfg.customFrom));
                        onUpdateCfg({ customTo: v });
                      }}
                    />
                  </div>
                )}
              </div>
            </div>

            {/* 考察范围 */}
            <div className="setup-section">
              <div className="section-label">考察范围</div>
              <div className="range-grid">
                {rangeCards.map((c) => (
                  <button
                    key={c.id}
                    className={`range-card ${cfg.rangeMode === c.id ? "active" : ""}`}
                    onClick={() => onUpdateCfg({ rangeMode: c.id })}
                  >
                    <span className="range-card-title">{c.title}</span>
                    <span className="range-card-meta">{c.meta}</span>
                  </button>
                ))}
              </div>
            </div>

            {/* 筛选与节奏 */}
            <div className="options-row">
              <div className="opt-group">
                <div className="section-label">级别筛选</div>
                <div className="seg-group">
                  {LEVELS.map((l) => (
                    <button
                      key={l.id}
                      className={`seg-btn ${cfg.levelFilter === l.id ? "active" : ""}`}
                      onClick={() => onUpdateCfg({ levelFilter: l.id })}
                    >
                      {l.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="opt-group">
                <div className="section-label">题型模式</div>
                <div className="seg-group">
                  {QUESTION_MODES.map((m) => (
                    <button
                      key={m.id}
                      className={`seg-btn ${cfg.questionMode === m.id ? "active" : ""}`}
                      onClick={() => onUpdateCfg({ questionMode: m.id })}
                    >
                      {m.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="opt-group">
                <div className="section-label">每轮题量</div>
                <div className="seg-group">
                  {ROUND_SIZES.map((n) => (
                    <button
                      key={n}
                      className={`seg-btn ${cfg.roundSize === n ? "active" : ""}`}
                      onClick={() => onUpdateCfg({ roundSize: n })}
                    >
                      {n} 题
                    </button>
                  ))}
                </div>
              </div>

              <div className="opt-group" style={{ gridColumn: "span 2" }}>
                <div className="section-label">词性筛选</div>
                <div className="seg-group">
                  {POS_LIST.map((p) => (
                    <button
                      key={p.id}
                      className={`seg-btn ${cfg.posFilter === p.id ? "active" : ""}`}
                      onClick={() => onUpdateCfg({ posFilter: p.id })}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="opt-group">
                <div className="section-label">单题倒计时</div>
                <div className="seg-group">
                  {TIME_LIMITS.map((t) => (
                    <button
                      key={t.value}
                      className={`seg-btn ${cfg.timeLimit === t.value ? "active" : ""}`}
                      onClick={() => onUpdateCfg({ timeLimit: t.value })}
                    >
                      {t.label}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </div>

          <div className="setup-footer">
            <div className="pool-summary">
              <span className="chip ochre">{activeBounds.label}</span>
              <span>
                可用词池 <strong>{currentPool.length}</strong> 词
              </span>
              <span>
                本轮出题 <strong>{takeCount}</strong> 题
              </span>
              {currentPool.length === 0 && (
                <span className="chip shu">当前筛选无可用词，请放宽条件</span>
              )}
            </div>

            <button className="start-btn" onClick={onStart} disabled={currentPool.length === 0}>
              <IconPlay size={18} />
              開始対決
            </button>
          </div>
        </section>
      </main>

      <footer className="home-status-bar">
        <span>
          词库版本：{version?.vocabVersion || "—"}（{version?.wordCount ?? vocab.length} 词） · 程序 v
          {version?.version || "2.0.0"}
        </span>
        <span className="mono-path">数据目录：{version?.dataDir || "data/"}</span>
      </footer>
    </>
  );
}
