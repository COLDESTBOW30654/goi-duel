import type {
  AppConfig,
  MistakeEntry,
  PosFilter,
  QuestionType,
  QuizQuestion,
  VocabEntry,
} from "../types";

export const COMBO_LABELS = {
  wa: [
    { en: "ICHIGEKI", zh: "一撃" },
    { en: "NIREN", zh: "二連" },
    { en: "SANREN", zh: "三連" },
    { en: "YONREN", zh: "四連" },
    { en: "GOREN", zh: "五連" },
    { en: "SHINIKI", zh: "神域" },
  ],
  hok: [
    { en: "FIRST BLOOD", zh: "首杀" },
    { en: "DOUBLE KILL", zh: "二杀" },
    { en: "TRIPLE KILL", zh: "三杀" },
    { en: "QUADRA KILL", zh: "四杀" },
    { en: "PENTA KILL", zh: "五杀" },
    { en: "LEGENDARY", zh: "超神" },
  ],
} as const;

export const TYPE_LABEL: Record<QuestionType, string> = {
  kana2zh: "仮名 → 意味",
  zh2kana: "意味 → 仮名",
};

function shuffle<T>(arr: T[]): T[] {
  const out = arr.slice();
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

export function normalizeKana(s: string): string {
  return s.replace(/[\s・/／（）()]/g, "").toLowerCase();
}

export function zhMeanings(s: string): Set<string> {
  return new Set(
    s
      .split(/[；;、,/，\s]+/)
      .map((x) => x.trim().toLowerCase())
      .filter(Boolean),
  );
}

function hasMeaningOverlap(a: string, b: string): boolean {
  if (a.trim() === b.trim()) return true;
  const sa = zhMeanings(a);
  const sb = zhMeanings(b);
  for (const token of sa) {
    if (sb.has(token)) return true;
  }
  return false;
}

export function posBucket(pos: string): Exclude<PosFilter, "all"> {
  if (/副词/.test(pos)) return "副词";
  if (/形容/.test(pos)) return "形容词";
  if (/动词/.test(pos)) return "动词";
  if (/名词/.test(pos)) return "名词";
  return "其他";
}

export function matchesPos(pos: string, filter: PosFilter): boolean {
  if (filter === "all") return true;
  if (filter === "动词") return /动词/.test(pos);
  if (filter === "名词") return /名词/.test(pos);
  if (filter === "形容词") return /形容/.test(pos);
  if (filter === "副词") return /副词/.test(pos);
  return posBucket(pos) === "其他";
}

export function computeRangeBounds(
  cfg: AppConfig,
  maxId: number,
): { from: number; to: number; label: string } {
  const cap = Math.max(1, maxId);
  const start = Math.max(1, Math.min(cap, cfg.progressStart));
  const gs = Math.max(5, cfg.groupSize);

  switch (cfg.rangeMode) {
    case "current": {
      const to = Math.min(cap, start + gs - 1);
      return { from: start, to, label: `当前组 ${start}–${to}` };
    }
    case "review": {
      const to = Math.max(1, start - 1);
      const from = Math.max(1, start - gs);
      return { from, to, label: `上一组复习 ${from}–${to}` };
    }
    case "learned": {
      const to = Math.max(1, start - 1);
      return { from: 1, to, label: `已背范围 1–${to}` };
    }
    case "custom": {
      const from = Math.max(1, Math.min(cap, cfg.customFrom));
      const to = Math.max(from, Math.min(cap, cfg.customTo));
      return { from, to, label: `自定义 ${from}–${to}` };
    }
    case "mistakes":
      return { from: 1, to: cap, label: "错题专练" };
    case "all":
    default:
      return { from: 1, to: cap, label: `全表 1–${cap}` };
  }
}

export function filterPoolWords(
  vocab: VocabEntry[],
  mistakes: MistakeEntry[],
  cfg: AppConfig,
  overrideWordIds?: number[],
): VocabEntry[] {
  const enabled = vocab.filter((w) => !w.disabled);
  if (overrideWordIds && overrideWordIds.length > 0) {
    const idSet = new Set(overrideWordIds);
    return enabled.filter((w) => idSet.has(w.id));
  }

  let base: VocabEntry[];
  if (cfg.rangeMode === "mistakes") {
    const mIds = new Set(mistakes.map((m) => m.id));
    base = enabled.filter((w) => mIds.has(w.id));
  } else {
    const maxId = enabled.reduce((m, w) => Math.max(m, w.id), 1);
    const bounds = computeRangeBounds(cfg, maxId);
    base = enabled.filter((w) => w.id >= bounds.from && w.id <= bounds.to);
  }

  return base.filter((w) => {
    if (cfg.levelFilter !== "all" && w.level !== cfg.levelFilter) return false;
    if (!matchesPos(w.pos, cfg.posFilter)) return false;
    return true;
  });
}

function makeBagKey(cfg: AppConfig, pool: VocabEntry[], overrideKey?: string): string {
  if (overrideKey) return overrideKey;
  const maxId = pool.reduce((m, w) => Math.max(m, w.id), 1);
  const minId = pool.reduce((m, w) => Math.min(m, w.id), maxId);
  return `${cfg.rangeMode}|${cfg.progressStart}-${cfg.groupSize}|${cfg.customFrom}-${cfg.customTo}|${cfg.levelFilter}|${cfg.posFilter}|${pool.length}:${minId}-${maxId}`;
}

export function buildQuestion(
  target: VocabEntry,
  type: QuestionType,
  pool: VocabEntry[],
  allEnabled: VocabEntry[],
): QuizQuestion {
  const ansText = type === "kana2zh" ? target.zh : target.kana;
  const targetKana = normalizeKana(target.kana);
  const usedTexts = new Set<string>([ansText]);
  const usedKana = new Set<string>([targetKana]);

  const canUse = (cand: VocabEntry): boolean => {
    if (cand.id === target.id || cand.disabled) return false;
    if (type === "kana2zh") {
      // 假名选义：严格排除同音词及释义重叠词
      if (normalizeKana(cand.kana) === targetKana) return false;
      if (usedTexts.has(cand.zh)) return false;
      if (hasMeaningOverlap(cand.zh, target.zh)) return false;
      return true;
    }
    // 词义选假名：严格排除同义词及同假名
    if (hasMeaningOverlap(cand.zh, target.zh)) return false;
    const ck = normalizeKana(cand.kana);
    if (usedKana.has(ck) || usedTexts.has(cand.kana)) return false;
    return true;
  };

  const opts: string[] = [ansText];
  const tryPull = (candidates: VocabEntry[]) => {
    if (opts.length >= 4) return;
    for (const c of shuffle(candidates)) {
      if (opts.length >= 4) break;
      if (!canUse(c)) continue;
      const text = type === "kana2zh" ? c.zh : c.kana;
      opts.push(text);
      usedTexts.add(text);
      usedKana.add(normalizeKana(c.kana));
    }
  };

  // 优先级：① 当前词池同词性 → ② 当前词池其他词 → ③ 全表同级别同词性 → ④ 全表同词性 → ⑤ 全表兜底
  tryPull(pool.filter((w) => w.pos === target.pos));
  tryPull(pool);
  tryPull(allEnabled.filter((w) => w.level === target.level && w.pos === target.pos));
  tryPull(allEnabled.filter((w) => posBucket(w.pos) === posBucket(target.pos)));
  tryPull(allEnabled);

  const finalOpts = shuffle(opts);
  const answerIndex = finalOpts.indexOf(ansText);

  const prompt = type === "kana2zh" ? target.kana : target.zh;
  const hint =
    type === "kana2zh"
      ? `词性：${target.pos} · 听读音、辨假名，选择中文释义（不显示汉字）`
      : `词性：${target.pos} · 选择对应的日语假名读音（不显示汉字）`;

  return {
    entry: target,
    type,
    typeLabel: TYPE_LABEL[type],
    prompt,
    hint,
    options: finalOpts,
    answerIndex,
    explain: `${target.word} [${target.kana}] · ${target.pos}：${target.zh}（${target.level}）`,
  };
}

/**
 * 使用持久化洗牌袋抽取本轮题目（对任意词池大小均生效）。
 * 返回本轮题目列表及更新后的 shuffleBags 映射。
 */
export function buildRound(
  vocab: VocabEntry[],
  mistakes: MistakeEntry[],
  cfg: AppConfig,
  overrideWordIds?: number[],
): { questions: QuizQuestion[]; nextBags: Record<string, number[]>; poolSize: number } {
  const allEnabled = vocab.filter((w) => !w.disabled);
  const pool = filterPoolWords(vocab, mistakes, cfg, overrideWordIds);
  if (pool.length === 0) {
    return { questions: [], nextBags: cfg.shuffleBags, poolSize: 0 };
  }

  const byId = new Map(pool.map((w) => [w.id, w]));
  const takeCount = Math.min(cfg.roundSize, pool.length);
  const nextBags: Record<string, number[]> = { ...cfg.shuffleBags };

  let picked: VocabEntry[];
  if (overrideWordIds && overrideWordIds.length > 0) {
    picked = shuffle(pool).slice(0, takeCount);
  } else {
    const bagKey = makeBagKey(cfg, pool);
    let bag = (nextBags[bagKey] || []).filter((id) => byId.has(id));
    if (bag.length < takeCount) {
      const existing = new Set(bag);
      const refill = shuffle(pool.map((w) => w.id)).filter((id) => !existing.has(id));
      bag = bag.concat(refill);
    }
    const chosenIds = bag.splice(0, takeCount);
    nextBags[bagKey] = bag;
    picked = shuffle(chosenIds.map((id) => byId.get(id)!).filter(Boolean));
  }

  const types: QuestionType[] =
    cfg.questionMode === "kana2zh"
      ? picked.map(() => "kana2zh")
      : cfg.questionMode === "zh2kana"
        ? picked.map(() => "zh2kana")
        : shuffle(picked.map((_, i) => (i % 2 === 0 ? "kana2zh" : "zh2kana")));

  const questions = picked.map((entry, i) => buildQuestion(entry, types[i], pool, allEnabled));
  return { questions, nextBags, poolSize: pool.length };
}

export function isAnomalyEntry(w: VocabEntry): boolean {
  if (w.disabled) return false;
  if (!w.kana.trim() || !w.zh.trim()) return true;
  if (!/^[ぁ-んァ-ヶー・/、（）() ]+$/.test(w.kana)) return true;
  if (/[0-9A-Za-z]/.test(w.kana)) return true;
  if (/ノ\/|\/ノ|ノン|プノ|ノヽ/.test(w.word)) return true;
  return false;
}
