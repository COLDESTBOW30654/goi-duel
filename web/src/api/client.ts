import type {
  AnnouncementItem,
  AppConfig,
  AppUpdateCheckResult,
  BackupInfo,
  BgmTrack,
  BootstrapUpdatesResponse,
  ChangelogEntry,
  ImportPreview,
  MistakeEntry,
  ResolvedSourceURLs,
  SfxPack,
  SnapshotImportResult,
  UpdateProgress,
  UpdateState,
  VersionInfo,
  VocabEntry,
  VocabMeta,
  VocabUpdateCheckResult,
} from "../types";

async function reqJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg = (data as { error?: string }).error || `请求失败 (${res.status})`;
    throw new Error(msg);
  }
  return data as T;
}

export const api = {
  getHealth: () =>
    reqJSON<{ ok: boolean; appVersion: string; vocabVersion: string; dataDir: string }>(
      "/api/health",
    ),
  getVersion: () => reqJSON<VersionInfo>("/api/version"),
  getUpdateProgress: () => reqJSON<UpdateProgress>("/api/updates/progress"),
  shutdown: () => reqJSON<{ ok: boolean }>("/api/shutdown", { method: "POST" }),

  getConfig: () => reqJSON<AppConfig>("/api/config"),
  saveConfig: (cfg: AppConfig) =>
    reqJSON<AppConfig>("/api/config", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(cfg),
    }),

  getVocab: () => reqJSON<{ words: VocabEntry[]; meta: VocabMeta }>("/api/vocab"),
  saveVocab: (words: VocabEntry[], version = "", source = "manual") =>
    reqJSON<{ words: VocabEntry[]; meta: VocabMeta }>("/api/vocab", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ words, version, source }),
    }),
  resetVocab: () => reqJSON<{ words: VocabEntry[]; meta: VocabMeta }>("/api/vocab/reset", { method: "POST" }),

  previewVocabImport: (file: File) => {
    const fd = new FormData();
    fd.append("file", file);
    return reqJSON<ImportPreview>("/api/vocab/import/preview", { method: "POST", body: fd });
  },
  applyVocabImport: (file: File, mode: "merge" | "replace") => {
    const fd = new FormData();
    fd.append("file", file);
    fd.append("mode", mode);
    return reqJSON<{ preview: ImportPreview; meta: VocabMeta; words: VocabEntry[] }>(
      "/api/vocab/import/apply",
      { method: "POST", body: fd },
    );
  },
  listBackups: () => reqJSON<BackupInfo[]>("/api/vocab/backups"),
  restoreBackup: (name: string) =>
    reqJSON<{ words: VocabEntry[]; meta: VocabMeta }>(
      `/api/vocab/backups/${encodeURIComponent(name)}/restore`,
      { method: "POST" },
    ),

  getUpdateStatus: () =>
    reqJSON<{
      currentVersion: string;
      state: UpdateState;
      sources: ResolvedSourceURLs[];
      applyError?: string;
    }>("/api/updates/status"),
  dismissApplyError: () =>
    reqJSON<{ ok: boolean }>("/api/updates/apply-error/dismiss", { method: "POST" }),
  exportSnapshotUrl: (includeAudio: boolean) =>
    `/api/snapshot/export?includeAudio=${includeAudio ? "1" : "0"}`,
  importSnapshot: (file: File) => {
    const fd = new FormData();
    fd.append("file", file);
    return reqJSON<SnapshotImportResult>("/api/snapshot/import", {
      method: "POST",
      body: fd,
    });
  },
  bootstrapUpdates: () =>
    reqJSON<BootstrapUpdatesResponse>("/api/updates/bootstrap", { method: "POST" }),
  checkAppUpdate: () =>
    reqJSON<{ result: AppUpdateCheckResult; state: UpdateState }>("/api/update/check", {
      method: "POST",
    }),
  stageAppUpdate: (preferredUrl = "") =>
    reqJSON<{ ok: boolean; message?: string; result: AppUpdateCheckResult; state: UpdateState }>(
      "/api/update/stage",
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ preferredUrl }),
      },
    ),
  applyAppUpdate: () => reqJSON<{ ok: boolean }>("/api/update/apply", { method: "POST" }),
  getAnnouncements: () =>
    reqJSON<{ items: AnnouncementItem[]; updatedAt: string }>("/api/announcements"),
  refreshAnnouncements: () =>
    reqJSON<{ ok: boolean; source?: string; error?: string; items: AnnouncementItem[]; updatedAt: string }>(
      "/api/announcements/refresh",
      { method: "POST" },
    ),
  markAnnouncementsRead: (ids: string[]) =>
    reqJSON<AppConfig>("/api/announcements/read", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ids }),
    }),
  getChangelog: () =>
    reqJSON<{ ok: boolean; source?: string; error?: string; entries: ChangelogEntry[] }>(
      "/api/changelog",
    ),
  checkVocabUpdate: () => reqJSON<VocabUpdateCheckResult>("/api/vocab/update/check", { method: "POST" }),
  applyVocabUpdate: (mode: "merge" | "replace") =>
    reqJSON<{ ok: boolean; source: string; preview: ImportPreview; meta: VocabMeta; words: VocabEntry[] }>(
      "/api/vocab/update/apply",
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ mode }),
      },
    ),

  getMistakes: () => reqJSON<MistakeEntry[]>("/api/mistakes"),
  recordMistake: (id: number) =>
    reqJSON<MistakeEntry[]>("/api/mistakes/record", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id }),
    }),
  deleteMistake: (id: number) =>
    reqJSON<MistakeEntry[]>(`/api/mistakes/${id}`, { method: "DELETE" }),
  clearMistakes: () => reqJSON<MistakeEntry[]>("/api/mistakes", { method: "DELETE" }),

  listBgm: () => reqJSON<BgmTrack[]>("/api/audio/bgm"),
  uploadBgm: (files: FileList | File[]) => {
    const fd = new FormData();
    Array.from(files).forEach((f) => fd.append("files", f));
    return reqJSON<{ added: BgmTrack[]; tracks: BgmTrack[] }>("/api/audio/bgm", {
      method: "POST",
      body: fd,
    });
  },
  deleteBgm: (name: string) =>
    reqJSON<BgmTrack[]>(`/api/audio/bgm/${encodeURIComponent(name)}`, { method: "DELETE" }),

  listSfxPacks: () => reqJSON<SfxPack[]>("/api/sfx/packs"),
  createSfxPack: (id: string, name: string, description: string) =>
    reqJSON<{ pack: SfxPack; packs: SfxPack[] }>("/api/sfx/packs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id, name, description }),
    }),
  deleteSfxPack: (packId: string) =>
    reqJSON<SfxPack[]>(`/api/sfx/packs/${encodeURIComponent(packId)}`, { method: "DELETE" }),
  uploadSfxSlot: (packId: string, slot: string, file: File) => {
    const fd = new FormData();
    fd.append("file", file);
    return reqJSON<SfxPack[]>(
      `/api/sfx/packs/${encodeURIComponent(packId)}/slot/${encodeURIComponent(slot)}`,
      { method: "POST", body: fd },
    );
  },
  deleteSfxSlot: (packId: string, slot: string) =>
    reqJSON<SfxPack[]>(
      `/api/sfx/packs/${encodeURIComponent(packId)}/slot/${encodeURIComponent(slot)}`,
      { method: "DELETE" },
    ),
};
