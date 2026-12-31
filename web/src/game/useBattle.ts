import { useCallback, useEffect, useRef, useState } from "react";
import { audioEngine, type SpeakSource } from "../audio/engine";
import type { AppConfig, QuizQuestion, RoundItemResult } from "../types";
import { COMBO_LABELS } from "./questionGen";

export type BattlePhase = "idle" | "playing" | "revealing" | "paused" | "finished";

export interface SideBannerState {
  side: 0 | 1;
  text: string;
}

export interface UltraFxState {
  side: 0 | 1;
  label: string;
  subLabel: string;
}

interface UseBattleOptions {
  cfg: AppConfig | null;
  onMistake: (wordId: number) => void;
}

export function useBattle({ cfg, onMistake }: UseBattleOptions) {
  const [phase, setPhase] = useState<BattlePhase>("idle");
  const [deck, setDeck] = useState<QuizQuestion[]>([]);
  const [index, setIndex] = useState(0);
  const [scores, setScores] = useState<[number, number]>([0, 0]);
  const [streaks, setStreaks] = useState<[number, number]>([0, 0]);
  const [bestStreaks, setBestStreaks] = useState<[number, number]>([0, 0]);
  const [wrongCounts, setWrongCounts] = useState<[number, number]>([0, 0]);
  const [wrongOpts, setWrongOpts] = useState<[number[], number[]]>([[], []]);
  const [cooldowns, setCooldowns] = useState<[boolean, boolean]>([false, false]);
  const [correctReveal, setCorrectReveal] = useState<{ side: 0 | 1 | null; idx: number } | null>(null);
  const [banner, setBanner] = useState<SideBannerState | null>(null);
  const [ultraFx, setUltraFx] = useState<UltraFxState | null>(null);
  const [results, setResults] = useState<RoundItemResult[]>([]);
  const [timeLeft, setTimeLeft] = useState<number>(0);
  const [winFlashSide, setWinFlashSide] = useState<0 | 1 | null>(null);
  const [speakSource, setSpeakSource] = useState<SpeakSource>("");
  const [roundLabel, setRoundLabel] = useState("");

  const phaseRef = useRef<BattlePhase>("idle");
  phaseRef.current = phase;
  const indexRef = useRef<number>(0);
  indexRef.current = index;
  const deckRef = useRef<QuizQuestion[]>([]);
  deckRef.current = deck;
  const pausedFromRef = useRef<"playing" | "revealing">("playing");
  const nextTimerRef = useRef<number | null>(null);
  const cdTimersRef = useRef<[number | null, number | null]>([null, null]);
  const bannerTimerRef = useRef<number | null>(null);
  const mistakeRecordedForQ = useRef<Set<number>>(new Set());

  const currentQuestion = deck[index] || null;

  useEffect(() => {
    audioEngine.setSpeakSourceListener(setSpeakSource);
  }, []);

  const clearTimers = useCallback(() => {
    if (nextTimerRef.current !== null) {
      window.clearTimeout(nextTimerRef.current);
      nextTimerRef.current = null;
    }
    if (bannerTimerRef.current !== null) {
      window.clearTimeout(bannerTimerRef.current);
      bannerTimerRef.current = null;
    }
    for (const s of [0, 1] as const) {
      if (cdTimersRef.current[s] !== null) {
        window.clearTimeout(cdTimersRef.current[s]!);
        cdTimersRef.current[s] = null;
      }
    }
  }, []);

  const finishRound = useCallback(() => {
    clearTimers();
    audioEngine.stopSpeak();
    setUltraFx(null);
    setBanner(null);
    setCooldowns([false, false]);
    setPhase("finished");
    audioEngine.playSfx("finish");
  }, [clearTimers]);

  const speakCurrent = useCallback(
    (q: QuizQuestion | null) => {
      if (!q || !cfg || q.type !== "kana2zh") {
        setSpeakSource("");
        return;
      }
      void audioEngine.speakWord(q.entry.id, q.entry.kana, cfg.ttsRepeat, cfg.ttsRate);
    },
    [cfg],
  );

  const goNext = useCallback(() => {
    clearTimers();
    audioEngine.stopSpeak();
    setUltraFx(null);
    setBanner(null);
    setWrongOpts([[], []]);
    setCooldowns([false, false]);
    setCorrectReveal(null);
    setWinFlashSide(null);

    const next = indexRef.current + 1;
    if (next >= deckRef.current.length) {
      finishRound();
      return;
    }
    indexRef.current = next;
    setIndex(next);
    setPhase("playing");
    setTimeLeft(cfg?.timeLimit || 0);
    speakCurrent(deckRef.current[next]);
  }, [cfg?.timeLimit, clearTimers, finishRound, speakCurrent]);

  const startRound = useCallback(
    (questions: QuizQuestion[], label: string) => {
      clearTimers();
      audioEngine.stopSpeak();
      mistakeRecordedForQ.current.clear();
      deckRef.current = questions;
      indexRef.current = 0;
      setDeck(questions);
      setRoundLabel(label);
      setIndex(0);
      setScores([0, 0]);
      setStreaks([0, 0]);
      setBestStreaks([0, 0]);
      setWrongCounts([0, 0]);
      setWrongOpts([[], []]);
      setCooldowns([false, false]);
      setCorrectReveal(null);
      setBanner(null);
      setUltraFx(null);
      setWinFlashSide(null);
      setResults(
        questions.map((q) => ({
          question: q,
          winner: null,
          wrongSides: [],
          timedOut: false,
          skipped: false,
        })),
      );
      setTimeLeft(cfg?.timeLimit || 0);
      setPhase("playing");
      audioEngine.playSfx("start");
      if (questions[0]) {
        window.setTimeout(() => speakCurrent(questions[0]), 220);
      }
    },
    [cfg?.timeLimit, clearTimers, speakCurrent],
  );

  const backToHome = useCallback(() => {
    clearTimers();
    audioEngine.stopSpeak();
    setUltraFx(null);
    setBanner(null);
    setPhase("idle");
  }, [clearTimers]);

  const togglePause = useCallback(() => {
    if (phase === "playing" || phase === "revealing") {
      pausedFromRef.current = phase;
      clearTimers();
      audioEngine.stopSpeak();
      setPhase("paused");
    } else if (phase === "paused") {
      const target = pausedFromRef.current;
      setPhase(target);
      if (target === "revealing") {
        nextTimerRef.current = window.setTimeout(goNext, 900);
      }
    }
  }, [clearTimers, goNext, phase]);

  const skipQuestion = useCallback(() => {
    if (phase !== "playing" && phase !== "revealing") return;
    setResults((prev) =>
      prev.map((r, i) => (i === index && r.winner === null ? { ...r, skipped: true } : r)),
    );
    goNext();
  }, [goNext, index, phase]);

  const dismissUltraFx = useCallback(() => {
    if (phaseRef.current === "revealing" && ultraFx) {
      setUltraFx(null);
      goNext();
    }
  }, [goNext, ultraFx]);

  const revealTimeout = useCallback(() => {
    if (phaseRef.current !== "playing" || !currentQuestion) return;
    audioEngine.stopSpeak();
    audioEngine.playSfx("wrong");
    setPhase("revealing");
    setCooldowns([false, false]);
    setCorrectReveal({ side: null, idx: currentQuestion.answerIndex });
    setResults((prev) =>
      prev.map((r, i) => (i === index ? { ...r, timedOut: true } : r)),
    );
    if (!mistakeRecordedForQ.current.has(currentQuestion.entry.id)) {
      mistakeRecordedForQ.current.add(currentQuestion.entry.id);
      onMistake(currentQuestion.entry.id);
    }
    nextTimerRef.current = window.setTimeout(goNext, 2200);
  }, [currentQuestion, goNext, index, onMistake]);

  // Countdown tick
  useEffect(() => {
    if (phase !== "playing" || !cfg || cfg.timeLimit <= 0) return;
    if (timeLeft <= 0) {
      revealTimeout();
      return;
    }
    const id = window.setTimeout(() => setTimeLeft((t) => Math.max(0, t - 1)), 1000);
    return () => window.clearTimeout(id);
  }, [cfg, phase, revealTimeout, timeLeft]);

  const submitAnswer = useCallback(
    (side: 0 | 1, optIdx: number) => {
      if (phaseRef.current !== "playing" || !currentQuestion || !cfg) return;
      if (cooldowns[side]) return;
      if (wrongOpts[side].includes(optIdx)) return;

      if (optIdx === currentQuestion.answerIndex) {
        // 答对！立刻锁定进入 revealing 阶段
        clearTimers();
        audioEngine.stopSpeak();
        setPhase("revealing");
        setCooldowns([false, false]);
        setCorrectReveal({ side, idx: optIdx });
        setWinFlashSide(side);

        const nextStreak = streaks[side] + 1;
        setScores((prev) => (side === 0 ? [prev[0] + 1, prev[1]] : [prev[0], prev[1] + 1]));
        setStreaks((prev) => (side === 0 ? [nextStreak, prev[1]] : [prev[0], nextStreak]));
        setBestStreaks((prev) =>
          side === 0
            ? [Math.max(prev[0], nextStreak), prev[1]]
            : [prev[0], Math.max(prev[1], nextStreak)],
        );
        setResults((prev) =>
          prev.map((r, i) => (i === index ? { ...r, winner: side } : r)),
        );

        const kIdx = Math.min(nextStreak, 6) - 1;
        const themeLabels = COMBO_LABELS[cfg.comboTheme] || COMBO_LABELS.wa;
        const label = themeLabels[kIdx];
        audioEngine.playSfx(`combo${kIdx + 1}`);

        if (kIdx >= 5) {
          setUltraFx({
            side,
            label: label.zh,
            subLabel: `${side === 0 ? "藍方" : "紅方"} · ${nextStreak} 連対`,
          });
          nextTimerRef.current = window.setTimeout(goNext, 3400);
        } else {
          setBanner({ side, text: label.zh });
          bannerTimerRef.current = window.setTimeout(() => setBanner(null), 1300);
          nextTimerRef.current = window.setTimeout(goNext, 1650);
        }
        return;
      }

      // 答错！记录错题、清空该方连击、施加 1.1s 冷却锁
      audioEngine.playSfx("wrong");
      setWrongOpts((prev) =>
        side === 0 ? [[...prev[0], optIdx], prev[1]] : [prev[0], [...prev[1], optIdx]],
      );
      setStreaks((prev) => (side === 0 ? [0, prev[1]] : [prev[0], 0]));
      setWrongCounts((prev) => (side === 0 ? [prev[0] + 1, prev[1]] : [prev[0], prev[1] + 1]));
      setResults((prev) =>
        prev.map((r, i) =>
          i === index ? { ...r, wrongSides: [...r.wrongSides, side] } : r,
        ),
      );
      if (!mistakeRecordedForQ.current.has(currentQuestion.entry.id)) {
        mistakeRecordedForQ.current.add(currentQuestion.entry.id);
        onMistake(currentQuestion.entry.id);
      }

      const nextCd: [boolean, boolean] = [
        side === 0 ? true : cooldowns[0],
        side === 1 ? true : cooldowns[1],
      ];
      setCooldowns(nextCd);

      if (nextCd[0] && nextCd[1]) {
        // 双方均处于错答锁定 -> 立刻切到 revealing，彻底消除旧版 900ms 漏点 bug
        clearTimers();
        audioEngine.stopSpeak();
        setPhase("revealing");
        setCooldowns([false, false]);
        setCorrectReveal({ side: null, idx: currentQuestion.answerIndex });
        nextTimerRef.current = window.setTimeout(goNext, 2200);
        return;
      }

      if (cdTimersRef.current[side] !== null) {
        window.clearTimeout(cdTimersRef.current[side]!);
      }
      cdTimersRef.current[side] = window.setTimeout(() => {
        cdTimersRef.current[side] = null;
        if (phaseRef.current === "playing") {
          setCooldowns((prev) => (side === 0 ? [false, prev[1]] : [prev[0], false]));
        }
      }, 1100);
    },
    [cfg, clearTimers, cooldowns, currentQuestion, goNext, index, onMistake, streaks, wrongOpts],
  );

  // Global duel keyboard listener
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))) {
        return;
      }
      if (phase === "playing" || phase === "revealing" || phase === "paused") {
        if (e.code === "Space") {
          e.preventDefault();
          togglePause();
          return;
        }
      }
      if (phase !== "playing") return;
      const k = e.key.toUpperCase();
      const map: Record<string, [0 | 1, number]> = {
        A: [0, 0],
        S: [0, 1],
        D: [0, 2],
        F: [0, 3],
        "1": [0, 0],
        "2": [0, 1],
        "3": [0, 2],
        "4": [0, 3],
        J: [1, 0],
        K: [1, 1],
        L: [1, 2],
        ";": [1, 3],
        "7": [1, 0],
        "8": [1, 1],
        "9": [1, 2],
        "0": [1, 3],
      };
      if (map[k]) {
        e.preventDefault();
        submitAnswer(map[k][0], map[k][1]);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [phase, submitAnswer, togglePause]);

  return {
    phase,
    deck,
    index,
    total: deck.length,
    currentQuestion,
    scores,
    streaks,
    bestStreaks,
    wrongCounts,
    wrongOpts,
    cooldowns,
    correctReveal,
    banner,
    ultraFx,
    results,
    timeLeft,
    winFlashSide,
    speakSource,
    roundLabel,
    startRound,
    submitAnswer,
    togglePause,
    skipQuestion,
    finishRound,
    backToHome,
    dismissUltraFx,
    replayAudio: () => speakCurrent(currentQuestion),
  };
}
