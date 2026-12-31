import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "./api/client";
import { audioEngine } from "./audio/engine";
import { ArenaView } from "./components/ArenaView";
import { HomeView } from "./components/HomeView";
import { InkCelebration } from "./components/InkCelebration";
import { MistakeModal } from "./components/MistakeModal";
import { ResultModal } from "./components/ResultModal";
import { SettingsModal } from "./components/SettingsModal";
import { VocabModal } from "./components/VocabModal";
import { buildRound, computeRangeBounds } from "./game/questionGen";
import { useBattle } from "./game/useBattle";
import type {
  AppConfig,
  BgmTrack,
  MistakeEntry,
  SfxPack,
  VersionInfo,
  VocabEntry,
  VocabMeta,
} from "./types";

export function App() {
  const [cfg, setCfg] = useState<AppConfig | null>(null);
  const [vocab, setVocab] = useState<VocabEntry[]>([]);
  const [vocabMeta, setVocabMeta] = useState<VocabMeta | null>(null);
  const [mistakes, setMistakes] = useState<MistakeEntry[]>([]);
  const [bgmTracks, setBgmTracks] = useState<BgmTrack[]>([]);
  const [sfxPacks, setSfxPacks] = useState<SfxPack[]>([]);
  const [version, setVersion] = useState<VersionInfo | null>(null);
  const [loadErr, setLoadErr] = useState("");

  const [showMistakes, setShowMistakes] = useState(false);
  const [showVocab, setShowVocab] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [toast, setToast] = useState("");
  const toastTimerRef = useRef<number | null>(null);
  const saveTimerRef = useRef<number | null>(null);
  const [currentBgmName, setCurrentBgmName] = useState("");

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    if (toastTimerRef.current !== null) window.clearTimeout(toastTimerRef.current);
    toastTimerRef.current = window.setTimeout(() => setToast(""), 2400);
  }, []);

  // Load initial state from backend
  useEffect(() => {
    Promise.all([
      api.getConfig(),
      api.getVocab(),
      api.getMistakes(),
      api.listBgm(),
      api.listSfxPacks(),
      api.getVersion(),
    ])
      .then(([c, v, m, bgm, sfx, ver]) => {
        setCfg(c);
        setVocab(v.words);
        setVocabMeta(v.meta);
        setMistakes(m);
        setBgmTracks(bgm);
        setSfxPacks(sfx);
        setVersion(ver);
        audioEngine.setBgmTracks(bgm, c.bgmEnabled);
        setCurrentBgmName(bgm[0]?.name || "");
      })
      .catch((e) => {
        setLoadErr(e instanceof Error ? e.message : "无法连接到本地服务");
      });
  }, []);

  // Sync audio engine when settings change
  useEffect(() => {
    if (!cfg) return;
    audioEngine.syncBgmSettings(cfg.bgmEnabled, cfg.bgmVolume, cfg.bgmDucking);
    const pack = sfxPacks.find((p) => p.id === cfg.activeSfxPack) || sfxPacks[0] || null;
    audioEngine.syncSfxSettings(cfg.sfxEnabled, cfg.sfxVolume, pack);
  }, [cfg, sfxPacks]);

  // Close open modals with Escape
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (showMistakes) setShowMistakes(false);
      else if (showVocab) setShowVocab(false);
      else if (showSettings) setShowSettings(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [showMistakes, showVocab, showSettings]);

  // Unlock BGM on first gesture
  useEffect(() => {
    const unlock = () => {
      if (cfg?.bgmEnabled) audioEngine.unlockBgm();
    };
    window.addEventListener("pointerdown", unlock, { passive: true });
    window.addEventListener("keydown", unlock, { passive: true });
    return () => {
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
    };
  }, [cfg?.bgmEnabled]);

  const persistCfg = useCallback(
    (next: AppConfig, immediate = false) => {
      setCfg(next);
      if (saveTimerRef.current !== null) window.clearTimeout(saveTimerRef.current);
      const flush = () => {
        api.saveConfig(next).catch((e) => {
          showToast(e instanceof Error ? e.message : "配置保存失败");
        });
      };
      if (immediate) flush();
      else saveTimerRef.current = window.setTimeout(flush, 180);
    },
    [showToast],
  );

  const updateCfg = useCallback(
    (patch: Partial<AppConfig>) => {
      if (!cfg) return;
      persistCfg({ ...cfg, ...patch });
    },
    [cfg, persistCfg],
  );

  const handleRecordMistake = useCallback((wordId: number) => {
    api
      .recordMistake(wordId)
      .then(setMistakes)
      .catch(() => {});
  }, []);

  const battle = useBattle({ cfg, onMistake: handleRecordMistake });

  const startBattle = useCallback(
    (overrideWordIds?: number[], labelOverride?: string) => {
      if (!cfg) return;
      const built = buildRound(vocab, mistakes, cfg, overrideWordIds);
      if (!built.questions.length) {
        showToast("当前范围下没有可用单词");
        return;
      }
      const nextCfg: AppConfig = { ...cfg, shuffleBags: built.nextBags };
      persistCfg(nextCfg, true);
      const maxId = vocab.reduce((m, w) => (w.disabled ? m : Math.max(m, w.id)), 1);
      const label = labelOverride || computeRangeBounds(cfg, maxId).label;
      setShowMistakes(false);
      setShowVocab(false);
      setShowSettings(false);
      battle.startRound(built.questions, label);
    },
    [battle, cfg, mistakes, persistCfg, showToast, vocab],
  );

  const toggleFullscreen = () => {
    if (!document.fullscreenElement) {
      document.documentElement.requestFullscreen?.().catch(() => {});
    } else {
      document.exitFullscreen?.().catch(() => {});
    }
  };

  const handleShutdown = async () => {
    if (!window.confirm("确定退出日语单词对战程序吗？所有数据已自动保存至 data/ 目录。")) return;
    try {
      await api.shutdown();
      showToast("程序正在关闭，可直接关闭此窗口");
      window.setTimeout(() => window.close(), 300);
    } catch {
      window.close();
    }
  };

  const handleVocabChanged = (words: VocabEntry[], meta: VocabMeta) => {
    setVocab(words);
    setVocabMeta(meta);
    setVersion((v) =>
      v ? { ...v, vocabVersion: meta.vocabVersion, wordCount: meta.wordCount } : v,
    );
  };

  if (loadErr) {
    return (
      <div className="loading-screen">
        <div className="hanko" style={{ width: 54, height: 54, fontSize: 28 }}>
          誤
        </div>
        <div>无法连接本地服务：{loadErr}</div>
        <div className="muted-note">请通过「日语单词对战.exe」或「打开游戏.bat」启动</div>
      </div>
    );
  }

  if (!cfg) {
    return (
      <div className="loading-screen">
        <div className="hanko" style={{ width: 54, height: 54, fontSize: 28 }}>
          語
        </div>
        <div>読込中…</div>
      </div>
    );
  }

  return (
    <div className="app-shell">
      {battle.phase === "idle" ? (
        <HomeView
          cfg={cfg}
          vocab={vocab}
          mistakes={mistakes}
          version={version ? { ...version, vocabVersion: vocabMeta?.vocabVersion || version.vocabVersion } : null}
          onUpdateCfg={updateCfg}
          onStart={() => startBattle()}
          onOpenMistakes={() => setShowMistakes(true)}
          onOpenVocab={() => setShowVocab(true)}
          onOpenSettings={() => setShowSettings(true)}
          onToggleFullscreen={toggleFullscreen}
          onShutdown={handleShutdown}
        />
      ) : (
        <ArenaView
          cfg={cfg}
          phase={battle.phase}
          index={battle.index}
          total={battle.total}
          question={battle.currentQuestion}
          scores={battle.scores}
          streaks={battle.streaks}
          wrongOpts={battle.wrongOpts}
          cooldowns={battle.cooldowns}
          correctReveal={battle.correctReveal}
          banner={battle.banner}
          timeLeft={battle.timeLeft}
          winFlashSide={battle.winFlashSide}
          speakSource={battle.speakSource}
          roundLabel={battle.roundLabel}
          onAnswer={battle.submitAnswer}
          onReplay={battle.replayAudio}
          onTogglePause={battle.togglePause}
          onSkip={battle.skipQuestion}
          onFinishEarly={battle.finishRound}
          onBackHome={battle.backToHome}
          onToggleBgm={() => updateCfg({ bgmEnabled: !cfg.bgmEnabled })}
          onToggleSfx={() => updateCfg({ sfxEnabled: !cfg.sfxEnabled })}
          onToggleFullscreen={toggleFullscreen}
        />
      )}

      {battle.ultraFx && (
        <InkCelebration fx={battle.ultraFx} onDismiss={battle.dismissUltraFx} />
      )}

      {battle.phase === "finished" && (
        <ResultModal
          scores={battle.scores}
          bestStreaks={battle.bestStreaks}
          wrongCounts={battle.wrongCounts}
          results={battle.results}
          roundLabel={battle.roundLabel}
          onAgain={() => startBattle()}
          onPracticeMistakes={(ids) => startBattle(ids, `本轮错题专练 (${ids.length} 词)`)}
          onBackHome={battle.backToHome}
        />
      )}

      {showMistakes && (
        <MistakeModal
          mistakes={mistakes}
          vocab={vocab}
          onClose={() => setShowMistakes(false)}
          onDelete={(id) =>
            api.deleteMistake(id).then(setMistakes).catch(() => showToast("移除失败"))
          }
          onClearAll={() =>
            api.clearMistakes().then(setMistakes).catch(() => showToast("清空失败"))
          }
          onPracticeAll={() => {
            const ids = mistakes.map((m) => m.id);
            startBattle(ids, `错题本专练 (${ids.length} 词)`);
          }}
        />
      )}

      {showVocab && (
        <VocabModal
          vocab={vocab}
          meta={vocabMeta}
          onVocabChanged={handleVocabChanged}
          onToast={showToast}
          onClose={() => setShowVocab(false)}
        />
      )}

      {showSettings && (
        <SettingsModal
          cfg={cfg}
          bgmTracks={bgmTracks}
          currentBgmName={currentBgmName || audioEngine.getCurrentBgmTrack()?.name || ""}
          sfxPacks={sfxPacks}
          version={version}
          onUpdateCfg={updateCfg}
          onBgmTracksChange={(tracks) => {
            setBgmTracks(tracks);
            audioEngine.setBgmTracks(tracks, cfg.bgmEnabled);
            setCurrentBgmName(audioEngine.getCurrentBgmTrack()?.name || "");
          }}
          onNextBgm={() => {
            const t = audioEngine.nextBgm();
            if (t) {
              setCurrentBgmName(t.name);
              showToast(`已切换：${t.name}`);
            }
          }}
          onSfxPacksChange={(packs) => {
            audioEngine.clearSfxCache();
            setSfxPacks(packs);
          }}
          onToast={showToast}
          onClose={() => setShowSettings(false)}
        />
      )}

      {toast && <div className="toast-bar">{toast}</div>}
    </div>
  );
}
