import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api } from "./api/client";
import { audioEngine } from "./audio/engine";
import { AnnouncementModal } from "./components/AnnouncementModal";
import { ArenaView } from "./components/ArenaView";
import { ForceUpdateModal } from "./components/ForceUpdateModal";
import { HomeView } from "./components/HomeView";
import { InkCelebration } from "./components/InkCelebration";
import { MistakeModal } from "./components/MistakeModal";
import { ResultModal } from "./components/ResultModal";
import { SettingsModal } from "./components/SettingsModal";
import { UpdateNoticeBar } from "./components/UpdateNoticeBar";
import { VocabModal } from "./components/VocabModal";
import { buildRound, computeRangeBounds } from "./game/questionGen";
import { useBattle } from "./game/useBattle";
import type {
  AnnouncementItem,
  AppConfig,
  AppUpdateCheckResult,
  BgmTrack,
  ChangelogEntry,
  MistakeEntry,
  ResolvedSourceURLs,
  SfxPack,
  UpdateProgress,
  UpdateState,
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

  const [updateState, setUpdateState] = useState<UpdateState | null>(null);
  const [applyError, setApplyError] = useState("");
  const [resolvedSources, setResolvedSources] = useState<ResolvedSourceURLs[]>([]);
  const [announcements, setAnnouncements] = useState<AnnouncementItem[]>([]);
  const [annUpdatedAt, setAnnUpdatedAt] = useState("");
  const [changelog, setChangelog] = useState<ChangelogEntry[]>([]);
  const [forceBusy, setForceBusy] = useState(false);
  const [updateProgress, setUpdateProgress] = useState<UpdateProgress | null>(null);
  const [restarting, setRestarting] = useState(false);
  const [pendingVocabVer, setPendingVocabVer] = useState<string | null>(null);
  const pendingVocabRef = useRef<{ words: VocabEntry[]; meta: VocabMeta } | null>(null);
  const progressPollRef = useRef<number | null>(null);
  const battlePhaseRef = useRef<string>("idle");

  const [showMistakes, setShowMistakes] = useState(false);
  const [showVocab, setShowVocab] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [showAnnouncements, setShowAnnouncements] = useState(false);
  const [toast, setToast] = useState("");
  const toastTimerRef = useRef<number | null>(null);
  const saveTimerRef = useRef<number | null>(null);
  const bootStartedRef = useRef(false);
  const [currentBgmName, setCurrentBgmName] = useState("");

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    if (toastTimerRef.current !== null) window.clearTimeout(toastTimerRef.current);
    toastTimerRef.current = window.setTimeout(() => setToast(""), 2600);
  }, []);

  const reloadAllState = useCallback(() => {
    return Promise.all([
      api.getConfig(),
      api.getVocab(),
      api.getMistakes(),
      api.listBgm(),
      api.listSfxPacks(),
      api.getVersion(),
      api.getUpdateStatus(),
    ]).then(([c, v, m, bgm, sfx, ver, uStat]) => {
      setCfg(c);
      setVocab(v.words);
      setVocabMeta(v.meta);
      setMistakes(m);
      setBgmTracks(bgm);
      setSfxPacks(sfx);
      setVersion(ver);
      setUpdateState(uStat.state);
      setApplyError(uStat.applyError || "");
      setResolvedSources(uStat.sources || []);
      setAnnouncements(uStat.state.announcements || []);
      setAnnUpdatedAt(uStat.state.annUpdatedAt || "");
      setChangelog(uStat.state.changelog || []);
      audioEngine.clearSfxCache();
      audioEngine.setBgmTracks(bgm, c.bgmEnabled);
      setCurrentBgmName(bgm[0]?.name || "");
    });
  }, []);

  // Load initial state from backend
  useEffect(() => {
    reloadAllState().catch((e) => {
      setLoadErr(e instanceof Error ? e.message : "无法连接到本地服务");
    });
  }, [reloadAllState]);

  const startProgressPolling = useCallback(() => {
    if (progressPollRef.current !== null) return;
    progressPollRef.current = window.setInterval(() => {
      api
        .getUpdateProgress()
        .then((p) => {
          setUpdateProgress(p);
          if (!p.active && p.stage !== "restarting") {
            if (progressPollRef.current !== null) {
              window.clearInterval(progressPollRef.current);
              progressPollRef.current = null;
            }
          }
        })
        .catch(() => {});
    }, 350);
  }, []);

  const stopProgressPolling = useCallback(() => {
    if (progressPollRef.current !== null) {
      window.clearInterval(progressPollRef.current);
      progressPollRef.current = null;
    }
  }, []);

  useEffect(() => () => stopProgressPolling(), [stopProgressPolling]);

  const waitForRestartAndReload = useCallback(() => {
    setRestarting(true);
    let attempts = 0;
    const prevVer = version?.version || "";
    const timer = window.setInterval(() => {
      attempts++;
      if (attempts > 55) {
        window.clearInterval(timer);
        setRestarting(false);
        showToast("重启等待超时，请手动重新打开应用");
        return;
      }
      api
        .getHealth()
        .then((h) => {
          if (h.ok && (attempts >= 2 || h.appVersion !== prevVer)) {
            window.clearInterval(timer);
            window.location.reload();
          }
        })
        .catch(() => {
          // Server is restarting; keep polling.
        });
    }, 700);
  }, [showToast, version?.version]);

  // Async background update & announcement check (never blocks home render)
  useEffect(() => {
    if (!cfg || bootStartedRef.current) return;
    bootStartedRef.current = true;
    if (!cfg.autoCheckUpdates) return;

    startProgressPolling();
    api
      .bootstrapUpdates()
      .then((res) => {
        stopProgressPolling();
        setUpdateProgress(null);
        setUpdateState(res.state);
        if (typeof res.applyError === "string") setApplyError(res.applyError);
        if (res.sources) setResolvedSources(res.sources);
        if (res.announcements) setAnnouncements(res.announcements);
        else if (res.state.announcements) setAnnouncements(res.state.announcements);
        if (res.annUpdatedAt) setAnnUpdatedAt(res.annUpdatedAt);
        if (res.state.changelog) setChangelog(res.state.changelog);

        if (res.vocabUpdated && res.words && res.meta) {
          if (battlePhaseRef.current === "idle") {
            setVocab(res.words);
            setVocabMeta(res.meta);
            setVersion((v) =>
              v ? { ...v, vocabVersion: res.meta!.vocabVersion, wordCount: res.meta!.wordCount } : v,
            );
            showToast(`词库已静默更新至 ${res.vocabVersion} 并自动刷新`);
          } else {
            pendingVocabRef.current = { words: res.words, meta: res.meta };
            setPendingVocabVer(res.meta.vocabVersion);
          }
        } else if (res.vocabError && res.appCheck?.ok) {
          setUpdateProgress({ active: false, stage: "error", message: res.vocabError });
          showToast(res.vocabError);
        } else if (res.appCheck?.superseded) {
          showToast(`发现更新版本 v${res.appCheck.latestVersion}，已清除旧暂存`);
        } else if (res.state.stagedVersion && !res.appCheck?.isForced) {
          showToast(`新版本 v${res.state.stagedVersion} 已暂存，可随时重启更新`);
        }

        const list = res.announcements || res.state.announcements || [];
        const readSet = new Set(cfg.readAnnouncementIds || []);
        const hasUrgentUnread = list.some(
          (a) => !readSet.has(a.id) && (a.level === "urgent" || a.level === "important"),
        );
        if (hasUrgentUnread) {
          setShowAnnouncements(true);
        }
      })
      .catch(() => {
        stopProgressPolling();
        setUpdateProgress(null);
      });
  }, [cfg, showToast, startProgressPolling, stopProgressPolling]);

  // Sync audio engine when settings change
  useEffect(() => {
    if (!cfg) return;
    audioEngine.syncBgmSettings(cfg.bgmEnabled, cfg.bgmVolume, cfg.bgmDucking);
    const pack = sfxPacks.find((p) => p.id === cfg.activeSfxPack) || sfxPacks[0] || null;
    audioEngine.syncSfxSettings(cfg.sfxEnabled, cfg.sfxVolume, pack);
  }, [cfg, sfxPacks]);

  const isForcedUpdate = !!updateState?.forcedVersion || !!updateState?.lastAppCheck?.isForced;

  // Close open modals with Escape (never closes forced update modal)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (showMistakes) setShowMistakes(false);
      else if (showVocab) setShowVocab(false);
      else if (showSettings) setShowSettings(false);
      else if (showAnnouncements) setShowAnnouncements(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [showAnnouncements, showMistakes, showSettings, showVocab]);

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
        api
          .saveConfig(next)
          .then((saved) => {
            setCfg(saved);
            api
              .getUpdateStatus()
              .then((st) => setResolvedSources(st.sources || []))
              .catch(() => {});
          })
          .catch((e) => {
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
  battlePhaseRef.current = battle.phase;

  // Apply deferred vocab update safely as soon as user returns to home.
  useEffect(() => {
    if (battle.phase === "idle" && pendingVocabRef.current) {
      const pending = pendingVocabRef.current;
      pendingVocabRef.current = null;
      setPendingVocabVer(null);
      setVocab(pending.words);
      setVocabMeta(pending.meta);
      setVersion((v) =>
        v ? { ...v, vocabVersion: pending.meta.vocabVersion, wordCount: pending.meta.wordCount } : v,
      );
      showToast(`已自动刷新最新词库（${pending.meta.vocabVersion}）`);
    }
  }, [battle.phase, showToast]);

  const startBattle = useCallback(
    (overrideWordIds?: number[], labelOverride?: string, cfgOverride?: AppConfig) => {
      const activeCfg = cfgOverride || cfg;
      if (!activeCfg) return;
      const built = buildRound(vocab, mistakes, activeCfg, overrideWordIds);
      if (!built.questions.length) {
        showToast("当前范围下没有可用单词");
        return;
      }
      const nextCfg: AppConfig = { ...activeCfg, shuffleBags: built.nextBags };
      persistCfg(nextCfg, true);
      const maxId = vocab.reduce((m, w) => (w.disabled ? m : Math.max(m, w.id)), 1);
      const label = labelOverride || computeRangeBounds(activeCfg, maxId).label;
      setShowMistakes(false);
      setShowVocab(false);
      setShowSettings(false);
      setShowAnnouncements(false);
      battle.startRound(built.questions, label);
    },
    [battle, cfg, mistakes, persistCfg, showToast, vocab],
  );

  const maxVocabId = useMemo(
    () => vocab.reduce((m, w) => (w.disabled ? m : Math.max(m, w.id)), 1),
    [vocab],
  );
  const canNextGroup =
    cfg?.rangeMode === "current" && cfg.progressStart + cfg.groupSize <= maxVocabId;
  const nextGroupStart = cfg ? cfg.progressStart + cfg.groupSize : 1;
  const nextGroupEnd = cfg ? Math.min(maxVocabId, nextGroupStart + cfg.groupSize - 1) : 1;
  const nextGroupLabel = canNextGroup ? `${nextGroupStart}–${nextGroupEnd}` : "";
  const handleNextGroupStart = useCallback(() => {
    if (!cfg || !canNextGroup) return;
    const nextCfg: AppConfig = { ...cfg, progressStart: nextGroupStart, rangeMode: "current" };
    startBattle(undefined, undefined, nextCfg);
  }, [canNextGroup, cfg, nextGroupStart, startBattle]);

  const handleDismissApplyError = useCallback(() => {
    api
      .dismissApplyError()
      .then(() => setApplyError(""))
      .catch(() => showToast("清除错误日志失败"));
  }, [showToast]);

  const toggleFullscreen = () => {
    if (!document.fullscreenElement) {
      document.documentElement.requestFullscreen?.().catch(() => {});
    } else {
      document.exitFullscreen?.().catch(() => {});
    }
  };

  const handleShutdown = async () => {
    if (!window.confirm("确定退出日语单词对战程序吗？")) return;
    try {
      await api.shutdown();
      showToast("程序正在关闭");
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

  const handleRefreshAnnouncements = async () => {
    try {
      const [annRes, clRes] = await Promise.all([api.refreshAnnouncements(), api.getChangelog()]);
      setAnnouncements(annRes.items || []);
      setAnnUpdatedAt(annRes.updatedAt || "");
      if (clRes.entries) setChangelog(clRes.entries);
      if (!annRes.ok) showToast(annRes.error || "公告拉取失败");
      else showToast(`已刷新公告（${annRes.source}）`);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "刷新失败");
    }
  };

  const handleMarkAnnouncementsRead = async (ids: string[]) => {
    try {
      const saved = await api.markAnnouncementsRead(ids);
      setCfg(saved);
    } catch {
      showToast("保存已读状态失败");
    }
  };

  const handleForceRecheck = async () => {
    setForceBusy(true);
    try {
      const resp = await api.checkAppUpdate();
      setUpdateState(resp.state);
      if (!resp.result.ok) showToast(resp.result.error || "检查失败");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "检查失败");
    } finally {
      setForceBusy(false);
    }
  };

  const handleForceStage = async (preferredUrl = "") => {
    setForceBusy(true);
    startProgressPolling();
    try {
      const resp = await api.stageAppUpdate(preferredUrl);
      setUpdateState(resp.state);
      if (resp.state.stagedVersion) showToast(`v${resp.state.stagedVersion} 已校验暂存`);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "下载失败");
    } finally {
      stopProgressPolling();
      setUpdateProgress(null);
      setForceBusy(false);
    }
  };

  const handleForceApply = async () => {
    setForceBusy(true);
    try {
      await api.applyAppUpdate();
      waitForRestartAndReload();
    } catch (e) {
      showToast(e instanceof Error ? e.message : "重启更新失败");
      setForceBusy(false);
    }
  };

  const readSet = useMemo(() => new Set(cfg?.readAnnouncementIds || []), [cfg?.readAnnouncementIds]);
  const unreadCount = useMemo(
    () => announcements.filter((a) => !readSet.has(a.id)).length,
    [announcements, readSet],
  );
  const pinnedBanner = useMemo(() => {
    const item = announcements.find((a) => !readSet.has(a.id) && a.pinned && a.level === "info");
    return item ? { id: item.id, title: item.title, content: item.content } : null;
  }, [announcements, readSet]);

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
          version={
            version
              ? { ...version, vocabVersion: vocabMeta?.vocabVersion || version.vocabVersion }
              : null
          }
          unreadCount={unreadCount}
          pinnedBanner={pinnedBanner}
          onUpdateCfg={updateCfg}
          onStart={() => startBattle()}
          onOpenMistakes={() => setShowMistakes(true)}
          onOpenVocab={() => setShowVocab(true)}
          onOpenAnnouncements={() => setShowAnnouncements(true)}
          onDismissBanner={(id) => void handleMarkAnnouncementsRead([id])}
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
          canNextGroup={canNextGroup}
          nextGroupLabel={nextGroupLabel}
          onNextGroup={handleNextGroupStart}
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

      {showAnnouncements && (
        <AnnouncementModal
          announcements={announcements}
          annUpdatedAt={annUpdatedAt}
          readIds={cfg.readAnnouncementIds || []}
          changelog={changelog}
          onRefresh={() => void handleRefreshAnnouncements()}
          onMarkRead={(ids) => void handleMarkAnnouncementsRead(ids)}
          onClose={() => setShowAnnouncements(false)}
        />
      )}

      {showSettings && (
        <SettingsModal
          cfg={cfg}
          bgmTracks={bgmTracks}
          currentBgmName={currentBgmName || audioEngine.getCurrentBgmTrack()?.name || ""}
          sfxPacks={sfxPacks}
          version={version}
          updateState={updateState}
          resolvedSources={resolvedSources}
          onUpdateStateChange={setUpdateState}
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
          onSnapshotRestored={() => {
            void reloadAllState();
          }}
          onToast={showToast}
          onClose={() => setShowSettings(false)}
        />
      )}

      {isForcedUpdate && updateState && (
        <ForceUpdateModal
          currentVersion={version?.version || "2.2.2"}
          state={updateState}
          result={(updateState.lastAppCheck as AppUpdateCheckResult) || null}
          busy={forceBusy}
          onRecheck={() => void handleForceRecheck()}
          onStage={(url) => void handleForceStage(url)}
          onApply={() => void handleForceApply()}
          onShutdown={() => void handleShutdown()}
        />
      )}

      <UpdateNoticeBar
        progress={updateProgress}
        pendingVocabVersion={pendingVocabVer}
        stagedVersion={updateState?.stagedVersion || null}
        applyError={applyError}
        restarting={restarting}
        onRefreshVocabNow={() => battle.backToHome()}
        onApplyRestart={() => void handleForceApply()}
        onDismissApplyError={handleDismissApplyError}
        onDismiss={() => setUpdateProgress(null)}
      />

      {toast && <div className="toast-bar">{toast}</div>}
    </div>
  );
}
