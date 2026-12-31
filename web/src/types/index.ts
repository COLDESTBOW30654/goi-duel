export type RangeMode = "current" | "review" | "learned" | "all" | "mistakes" | "custom";
export type LevelFilter = "all" | "义务" | "高中";
export type PosFilter = "all" | "名词" | "动词" | "形容词" | "副词" | "其他";
export type QuestionMode = "mixed" | "kana2zh" | "zh2kana";
export type QuestionType = "kana2zh" | "zh2kana";
export type ComboTheme = "wa" | "hok";
export type UpdateSource = "gitee" | "github" | "gitea" | "custom";

export interface AppConfig {
  configVersion: number;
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
  giteaBaseUrl: string;
  giteaRepo: string;
  giteaBranch: string;
  githubRepo: string;
  githubBranch: string;
  customAppManifestUrl: string;
  customVocabManifestUrl: string;
  customAnnouncementsUrl: string;
  customChangelogUrl: string;
  updateFallback: boolean;
  useReleasesApiFallback: boolean;
  autoCheckUpdates: boolean;
  silentVocabUpdate: boolean;
  silentAppUpdate: boolean;
  readAnnouncementIds: string[];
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

export interface ChangelogEntry {
  version: string;
  date: string;
  items: string[];
}

export interface DownloadOption {
  label: string;
  source: string;
  kind: "exe" | "zip" | "page";
  url: string;
  sha256?: string;
}

export interface AnnouncementItem {
  id: string;
  title: string;
  level: "info" | "important" | "urgent";
  pinned: boolean;
  date: string;
  content: string;
  linkUrl?: string;
  linkText?: string;
}

export interface ResolvedSourceURLs {
  source: string;
  repoUrl: string;
  branch: string;
  appManifest: string;
  vocabManifest: string;
  announcements: string;
  changelog: string;
  releasesApi: string;
  releasesPageUrl: string;
}

export interface AppUpdateCheckResult {
  configured: boolean;
  ok: boolean;
  source?: string;
  manifestUrl?: string;
  currentVersion: string;
  latestVersion?: string;
  minVersion?: string;
  hasUpdate: boolean;
  forceUpdate: boolean;
  isForced: boolean;
  silentUpdate: boolean;
  releaseDate?: string;
  notes?: string;
  changelog?: ChangelogEntry[];
  downloadUrl?: string;
  sha256?: string;
  downloads?: DownloadOption[];
  superseded?: boolean;
  checkedAt?: string;
  message?: string;
  error?: string;
}

export interface UpdateProgress {
  active: boolean;
  stage: "idle" | "checking" | "vocab_updating" | "downloading" | "extracting" | "ready" | "restarting" | "done" | "error";
  message: string;
  targetVersion?: string;
  receivedBytes?: number;
  totalBytes?: number;
  percent?: number;
  updatedAt?: string;
}

export interface UpdateState {
  lastCheckedAt: string;
  lastAppliedRemoteVocabVersion?: string;
  lastAppCheck?: AppUpdateCheckResult;
  forcedVersion?: string;
  minVersion?: string;
  forcedNotes?: string;
  forcedUrl?: string;
  forcedSha256?: string;
  stagedVersion?: string;
  stagedPath?: string;
  stagedSha256?: string;
  stagedKind?: string;
  stagedAt?: string;
  announcements?: AnnouncementItem[];
  annUpdatedAt?: string;
  changelog?: ChangelogEntry[];
}

export interface SnapshotImportResult {
  restoredFiles: number;
  restoredAudio: boolean;
  safetyBackup?: string;
  manifestCreated?: string;
}

export interface BootstrapUpdatesResponse {
  skipped: boolean;
  appCheck?: AppUpdateCheckResult;
  state: UpdateState;
  sources: ResolvedSourceURLs[];
  vocabUpdated?: boolean;
  vocabVersion?: string;
  vocabError?: string;
  applyError?: string;
  words?: VocabEntry[];
  meta?: VocabMeta;
  annRefreshed?: boolean;
  announcements?: AnnouncementItem[];
  annUpdatedAt?: string;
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
