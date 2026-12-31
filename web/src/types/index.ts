export type RangeMode = "current" | "review" | "learned" | "all" | "mistakes" | "custom";
export type LevelFilter = "all" | "义务" | "高中";
export type PosFilter = "all" | "名词" | "动词" | "形容词" | "副词" | "其他";
export type QuestionMode = "mixed" | "kana2zh" | "zh2kana";
export type QuestionType = "kana2zh" | "zh2kana";
export type ComboTheme = "wa" | "hok";
export type UpdateSource = "gitee" | "github" | "gitea" | "custom";

export interface AppConfig {
  rangeMode: RangeMode;
  progressStart: number;
  groupSize: number;
  customFrom: number;
  customTo: number;
  levelFilter: LevelFilter;
  posFilter: PosFilter;
  roundSize: number;
  questionMode: QuestionMode;
  timeLimit: number;
  showExp: boolean;
  comboTheme: ComboTheme;
  activeSfxPack: string;
  sfxVolume: number;
  sfxEnabled: boolean;
  bgmVolume: number;
  bgmEnabled: boolean;
  bgmDucking: boolean;
  ttsRepeat: number;
  ttsRate: number;
  shuffleBags: Record<string, number[]>;
  updateSource: UpdateSource;
  giteeRepo: string;
  giteeBranch: string;
  githubRepo: string;
  githubBranch: string;
  giteaBaseUrl: string;
  giteaRepo: string;
  giteaBranch: string;
  customAppManifestUrl: string;
  customVocabManifestUrl: string;
  updateFallback: boolean;
  autoCheckUpdates: boolean;
}

export interface VocabEntry {
  id: number;
  word: string;
  kana: string;
  pos: string;
  zh: string;
  level: string;
  disabled: boolean;
  note: string;
}

export interface VocabMeta {
  vocabVersion: string;
  updatedAt: string;
  source: string;
  wordCount: number;
}

export interface BackupInfo {
  name: string;
  createdAt: string;
  size: number;
  wordCount: number;
}

export interface DiffSample {
  id: number;
  kind: "add" | "modify";
  before?: VocabEntry;
  after: VocabEntry;
}

export interface ImportPreview {
  totalIncoming: number;
  added: number;
  modified: number;
  unchanged: number;
  invalid: number;
  invalidErrors: string[];
  samples: DiffSample[];
}

export interface MistakeEntry {
  id: number;
  count: number;
  lastWrongAt: string;
}

export interface BgmTrack {
  id: string;
  name: string;
  url: string;
  builtin: boolean;
  size: number;
}

export interface SfxSlotInfo {
  slot: string;
  label: string;
  fileName?: string;
  url?: string;
  builtin: boolean;
}

export interface SfxPack {
  id: string;
  name: string;
  description: string;
  kind: "builtin_audio" | "builtin_synth" | "custom";
  editable: boolean;
  deletable: boolean;
  slots: SfxSlotInfo[];
}

export interface VersionInfo {
  version: string;
  buildTime: string;
  vocabVersion: string;
  vocabUpdated: string;
  vocabSource: string;
  wordCount: number;
  dataDir: string;
}

export interface AppUpdateCheckResult {
  configured: boolean;
  ok?: boolean;
  source?: string;
  manifestUrl?: string;
  currentVersion: string;
  latestVersion?: string;
  hasUpdate?: boolean;
  releaseDate?: string;
  notes?: string;
  downloadUrl?: string;
  sha256?: string;
  message?: string;
  error?: string;
}

export interface VocabUpdateCheckResult {
  configured: boolean;
  ok?: boolean;
  source?: string;
  currentVersion: string;
  latestVersion?: string;
  hasUpdate?: boolean;
  updatedAt?: string;
  notes?: string;
  wordCount?: number;
  preview?: ImportPreview;
  message?: string;
  error?: string;
}

export interface QuizQuestion {
  entry: VocabEntry;
  type: QuestionType;
  typeLabel: string;
  prompt: string;
  hint: string;
  options: string[];
  answerIndex: number;
  explain: string;
}

export interface RoundItemResult {
  question: QuizQuestion;
  winner: 0 | 1 | null;
  wrongSides: number[];
  timedOut: boolean;
  skipped: boolean;
}
