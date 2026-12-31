import { useRef, useState } from "react";
import { api } from "../api/client";
import { audioEngine } from "../audio/engine";
import type {
  AppConfig,
  AppUpdateCheckResult,
  BgmTrack,
  ResolvedSourceURLs,
  SfxPack,
  UpdateSource,
  UpdateState,
  VersionInfo,
} from "../types";
import {
  IconClose,
  IconDownload,
  IconMusic,
  IconPlay,
  IconRefresh,
  IconTrash,
  IconUpload,
  IconVolume,
} from "./Icons";

interface SettingsModalProps {
  cfg: AppConfig;
  bgmTracks: BgmTrack[];
  currentBgmName: string;
  sfxPacks: SfxPack[];
  version: VersionInfo | null;
  updateState: UpdateState | null;
  resolvedSources: ResolvedSourceURLs[];
  onUpdateStateChange: (st: UpdateState) => void;
  onUpdateCfg: (patch: Partial<AppConfig>) => void;
  onBgmTracksChange: (tracks: BgmTrack[]) => void;
  onNextBgm: () => void;
  onSfxPacksChange: (packs: SfxPack[]) => void;
  onSnapshotRestored: () => void;
  onToast: (msg: string) => void;
  onClose: () => void;
}

type SettingsTab = "general" | "bgm" | "sfx" | "update";

export function SettingsModal({
  cfg,
  bgmTracks,
  currentBgmName,
  sfxPacks,
  version,
  updateState,
  resolvedSources,
  onUpdateStateChange,
  onUpdateCfg,
  onBgmTracksChange,
  onNextBgm,
  onSfxPacksChange,
  onSnapshotRestored,
  onToast,
  onClose,
}: SettingsModalProps) {
  const [tab, setTab] = useState<SettingsTab>("general");
  const [newPackId, setNewPackId] = useState("");
  const [newPackName, setNewPackName] = useState("");
  const [includeAudioSnapshot, setIncludeAudioSnapshot] = useState(false);
  const [appUpdateRes, setAppUpdateRes] = useState<AppUpdateCheckResult | null>(
    updateState?.lastAppCheck || null,
  );
  const [busy, setBusy] = useState(false);

  const bgmFileRef = useRef<HTMLInputElement | null>(null);
  const snapshotFileRef = useRef<HTMLInputElement | null>(null);
  const activePack = sfxPacks.find((p) => p.id === cfg.activeSfxPack) || sfxPacks[0];

  const handleImportSnapshot = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) return;
    if (!window.confirm(`确定从「${file.name}」恢复数据吗？恢复前会自动备份当前核心数据。`)) {
      if (snapshotFileRef.current) snapshotFileRef.current.value = "";
      return;
    }
    setBusy(true);
    try {
      const res = await api.importSnapshot(file);
      onSnapshotRestored();
      const backupNote = res.safetyBackup ? `（已自动备份 ${res.safetyBackup}）` : "";
      onToast(`已恢复 ${res.restoredFiles} 个文件${backupNote}`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "快照恢复失败");
    } finally {
      if (snapshotFileRef.current) snapshotFileRef.current.value = "";
      setBusy(false);
    }
  };

  const handleUploadBgm = async (files: FileList | null) => {
    if (!files || !files.length) return;
    setBusy(true);
    try {
      const res = await api.uploadBgm(files);
      onBgmTracksChange(res.tracks);
      onToast(`已添加 ${res.added.length} 首背景音乐（已保存到 data/audio/bgm/）`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "上传背景音乐失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteBgm = async (t: BgmTrack) => {
    if (!window.confirm(`确定删除自选音乐「${t.name}」吗？`)) return;
    try {
      const list = await api.deleteBgm(t.id);
      onBgmTracksChange(list);
      onToast("已移除背景音乐");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "删除失败");
    }
  };

  const handleCreatePack = async () => {
    if (!newPackId.trim() || !newPackName.trim()) {
      onToast("请填写英文 ID（如 mypack）和显示名称");
      return;
    }
    try {
      const res = await api.createSfxPack(newPackId.trim(), newPackName.trim(), "自定义扩展音效包");
      onSfxPacksChange(res.packs);
      onUpdateCfg({ activeSfxPack: res.pack.id });
      setNewPackId("");
      setNewPackName("");
      onToast(`已创建音效包「${res.pack.name}」`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "创建失败");
    }
  };

  const handleUploadSlot = async (packId: string, slot: string, file: File | undefined) => {
    if (!file) return;
    setBusy(true);
    try {
      const packs = await api.uploadSfxSlot(packId, slot, file);
      onSfxPacksChange(packs);
      onToast(`已保存槽位 ${slot} 音效到 data/sfx/${packId}/`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "上传失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteSlot = async (packId: string, slot: string) => {
    try {
      const packs = await api.deleteSfxSlot(packId, slot);
      onSfxPacksChange(packs);
      onToast("已清除自定义槽位，恢复默认合成音");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "清除失败");
    }
  };

  const handleDeletePack = async (pack: SfxPack) => {
    if (!window.confirm(`确定删除音效包「${pack.name}」吗？`)) return;
    try {
      const packs = await api.deleteSfxPack(pack.id);
      onSfxPacksChange(packs);
      if (cfg.activeSfxPack === pack.id) {
        onUpdateCfg({ activeSfxPack: "wa_synth" });
      }
      onToast("已删除音效包");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "删除失败");
    }
  };

  const handleCheckAppUpdate = async () => {
    setBusy(true);
    try {
      const resp = await api.checkAppUpdate();
      setAppUpdateRes(resp.result);
      onUpdateStateChange(resp.state);
      if (!resp.result.configured) onToast(resp.result.message || "未配置更新源");
      else if (!resp.result.ok) onToast(resp.result.error || "检查失败");
      else if (resp.result.superseded) onToast(`发现更新版本 v${resp.result.latestVersion}，已清除旧暂存`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "检查失败");
    } finally {
      setBusy(false);
    }
  };

  const handleStageUpdate = async (preferredUrl = "") => {
    setBusy(true);
    try {
      const resp = await api.stageAppUpdate(preferredUrl);
      setAppUpdateRes(resp.result);
      onUpdateStateChange(resp.state);
      if (resp.state.stagedVersion) {
        onToast(`v${resp.state.stagedVersion} 已校验暂存，点击重启完成更新`);
      } else if (resp.message) {
        onToast(resp.message);
      }
    } catch (e) {
      onToast(e instanceof Error ? e.message : "下载暂存失败");
    } finally {
      setBusy(false);
    }
  };

  const handleApplyUpdate = async () => {
    if (!window.confirm(`确定重启并应用 v${updateState?.stagedVersion} 更新吗？（旧版将备份到 data/backups/）`)) return;
    setBusy(true);
    try {
      await api.applyAppUpdate();
      onToast("正在重启应用更新…");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "重启更新失败");
      setBusy(false);
    }
  };

  return (
    <div className="goi-dialog-scrim" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal-panel wide">
        <div className="modal-head">
          <h2 className="modal-title">
            <span className="hanko ink" style={{ width: 32, height: 32, fontSize: 16 }}>
              設
            </span>
            设置与音效扩展
          </h2>
          <button className="btn sm subtle" onClick={onClose}>
            <IconClose size={16} />
          </button>
        </div>

        <div className="modal-body">
          <div className="tabs">
            <button className={`tab-btn ${tab === "general" ? "active" : ""}`} onClick={() => setTab("general")}>
              常规与朗读
            </button>
            <button className={`tab-btn ${tab === "bgm" ? "active" : ""}`} onClick={() => setTab("bgm")}>
              背景音乐
            </button>
            <button className={`tab-btn ${tab === "sfx" ? "active" : ""}`} onClick={() => setTab("sfx")}>
              音效包
            </button>
            <button className={`tab-btn ${tab === "update" ? "active" : ""}`} onClick={() => setTab("update")}>
              更新源（Gitee / Gitea / GitHub）
            </button>
          </div>

          {tab === "general" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
              <div className="flex-row">
                <strong style={{ width: 130 }}>答后显示解析：</strong>
                <button
                  className={`seg-btn ${cfg.showExp ? "active" : ""}`}
                  onClick={() => onUpdateCfg({ showExp: true })}
                >
                  显示（含汉字）
                </button>
                <button
                  className={`seg-btn ${!cfg.showExp ? "active" : ""}`}
                  onClick={() => onUpdateCfg({ showExp: false })}
                >
                  隐藏
                </button>
              </div>

              <div className="flex-row">
                <strong style={{ width: 130 }}>连击印章文案：</strong>
                <button
                  className={`seg-btn ${cfg.comboTheme === "wa" ? "active" : ""}`}
                  onClick={() => onUpdateCfg({ comboTheme: "wa" })}
                >
                  和风（一撃 → 神域）
                </button>
                <button
                  className={`seg-btn ${cfg.comboTheme === "hok" ? "active" : ""}`}
                  onClick={() => onUpdateCfg({ comboTheme: "hok" })}
                >
                  王者风（首杀 → 超神）
                </button>
              </div>

              <div className="flex-row">
                <strong style={{ width: 130 }}>音效总音量：</strong>
                <input
                  type="range"
                  min={0}
                  max={100}
                  value={Math.round(cfg.sfxVolume * 100)}
                  style={{ flex: 1, maxWidth: 320, accentColor: "var(--ink)" }}
                  onChange={(e) => onUpdateCfg({ sfxVolume: Number(e.target.value) / 100 })}
                />
                <span className="chip">{Math.round(cfg.sfxVolume * 100)}%</span>
              </div>

              <hr style={{ border: "none", borderTop: "1px solid var(--rule)", width: "100%" }} />

              <div className="flex-row">
                <strong style={{ width: 130 }}>朗读连读次数：</strong>
                {[1, 2, 3].map((n) => (
                  <button
                    key={n}
                    className={`seg-btn ${cfg.ttsRepeat === n ? "active" : ""}`}
                    onClick={() => onUpdateCfg({ ttsRepeat: n })}
                  >
                    {n} 遍
                  </button>
                ))}
              </div>

              <div className="flex-row">
                <strong style={{ width: 130 }}>日语朗读语速：</strong>
                {[
                  [0.7, "较慢 0.7×"],
                  [0.85, "适中 0.85×"],
                  [1.0, "正常 1.0×"],
                ].map(([v, label]) => (
                  <button
                    key={v}
                    className={`seg-btn ${Math.abs(cfg.ttsRate - Number(v)) < 0.02 ? "active" : ""}`}
                    onClick={() => onUpdateCfg({ ttsRate: Number(v) })}
                  >
                    {label}
                  </button>
                ))}
                <button
                  className="btn sm"
                  onClick={() => void audioEngine.speakWord(1443, "のせる", 1, cfg.ttsRate)}
                >
                  <IconVolume size={14} />
                  试听「のせる」
                </button>
              </div>

              <p className="muted-note" style={{ margin: 0 }}>
                双通道朗读：优先播放 <code>data/audio/words/&lt;id&gt;.mp3</code>（已预生成 1412–1471 共 60 词）；
                未生成文件自动回退系统 <code>ja-JP</code> 语音包。如需扩展全表 1999 词离线语音，在源码目录运行：
                <br />
                <code>python scripts/gen_tts.py --all</code>
              </p>

              <div
                style={{
                  border: "1.5px solid var(--ink)",
                  borderRadius: 4,
                  padding: "12px 14px",
                  background: "var(--washi)",
                  display: "flex",
                  flexDirection: "column",
                  gap: 10,
                  marginTop: 6,
                }}
              >
                <div className="section-label">数据快照备份与迁移</div>
                <div className="flex-row" style={{ flexWrap: "wrap", gap: 10 }}>
                  <label className="flex-row muted-note" style={{ cursor: "pointer" }}>
                    <input
                      type="checkbox"
                      checked={includeAudioSnapshot}
                      onChange={(e) => setIncludeAudioSnapshot(e.target.checked)}
                    />
                    同时包含自定义音频与音效包
                  </label>
                  <div className="spacer" />
                  <a
                    className="btn sm"
                    href={api.exportSnapshotUrl(includeAudioSnapshot)}
                    download
                    style={{ textDecoration: "none" }}
                  >
                    <IconDownload size={14} />
                    导出快照
                  </a>
                  <input
                    ref={snapshotFileRef}
                    type="file"
                    accept=".zip,application/zip"
                    style={{ display: "none" }}
                    onChange={(e) => void handleImportSnapshot(e.target.files)}
                  />
                  <button
                    className="btn sm primary"
                    disabled={busy}
                    onClick={() => snapshotFileRef.current?.click()}
                  >
                    <IconUpload size={14} />
                    从快照恢复
                  </button>
                </div>
                <div className="muted-note" style={{ fontSize: 12 }}>
                  默认仅打包配置、词库、错题本与更新状态；恢复前自动备份至 <code>data/backups/</code>。
                </div>
              </div>
            </div>
          )}

          {tab === "bgm" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
              <div className="flex-row">
                <strong>当前播放：</strong>
                <span className="chip ochre">{currentBgmName || "—"}</span>
                <div className="spacer" />
                <button className="btn sm" onClick={onNextBgm}>
                  <IconMusic size={14} />
                  切换下一首
                </button>
                <input
                  ref={bgmFileRef}
                  type="file"
                  multiple
                  accept="audio/*,.mp3,.m4a,.wav,.ogg,.flac"
                  style={{ display: "none" }}
                  onChange={(e) => handleUploadBgm(e.target.files)}
                />
                <button className="btn sm primary" onClick={() => bgmFileRef.current?.click()} disabled={busy}>
                  <IconUpload size={14} />
                  导入本地音乐
                </button>
              </div>

              <div className="flex-row">
                <strong style={{ width: 130 }}>背景音乐音量：</strong>
                <input
                  type="range"
                  min={0}
                  max={100}
                  value={Math.round(cfg.bgmVolume * 100)}
                  style={{ flex: 1, maxWidth: 320, accentColor: "var(--ink)" }}
                  onChange={(e) => onUpdateCfg({ bgmVolume: Number(e.target.value) / 100 })}
                />
                <span className="chip">{Math.round(cfg.bgmVolume * 100)}%</span>
                <label className="flex-row muted-note" style={{ marginLeft: 12, cursor: "pointer" }}>
                  <input
                    type="checkbox"
                    checked={cfg.bgmDucking}
                    onChange={(e) => onUpdateCfg({ bgmDucking: e.target.checked })}
                  />
                  朗读时自动压低背景音乐
                </label>
              </div>

              <div style={{ border: "1.5px solid var(--ink)", borderRadius: 4, overflow: "hidden" }}>
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>曲目</th>
                      <th>来源</th>
                      <th>大小</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {bgmTracks.length === 0 && (
                      <tr>
                        <td colSpan={4} className="muted-note" style={{ textAlign: "center", padding: "18px 0" }}>
                          暂无背景音乐
                        </td>
                      </tr>
                    )}
                    {bgmTracks.map((t) => (
                      <tr key={t.id}>
                        <td style={{ fontWeight: 700 }}>{t.name}</td>
                        <td>
                          <span className={`chip ${t.builtin ? "" : "take"}`}>
                            {t.builtin ? "内置" : "自选（data/audio/bgm）"}
                          </span>
                        </td>
                        <td className="muted-note">{t.size ? `${(t.size / 1024 / 1024).toFixed(2)} MB` : "—"}</td>
                        <td>
                          {!t.builtin && (
                            <button className="btn sm danger" onClick={() => handleDeleteBgm(t)}>
                              <IconTrash size={14} />
                              删除
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {tab === "sfx" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
              <div className="flex-row">
                <strong>当前启用音效包：</strong>
                {sfxPacks.map((p) => (
                  <button
                    key={p.id}
                    className={`seg-btn ${cfg.activeSfxPack === p.id ? "active" : ""}`}
                    onClick={() => onUpdateCfg({ activeSfxPack: p.id })}
                  >
                    {p.name}
                  </button>
                ))}
              </div>

              {activePack && (
                <div style={{ border: "1.5px solid var(--ink)", borderRadius: 4, padding: 12, background: "var(--washi)" }}>
                  <div className="flex-row" style={{ marginBottom: 8 }}>
                    <strong>{activePack.name}</strong>
                    <span className="muted-note">{activePack.description}</span>
                    <div className="spacer" />
                    {activePack.deletable && (
                      <button className="btn sm danger" onClick={() => handleDeletePack(activePack)}>
                        <IconTrash size={14} />
                        删除此音效包
                      </button>
                    )}
                  </div>

                  <div style={{ display: "grid", gridTemplateColumns: "repeat(2, minmax(0, 1fr))", gap: 6 }}>
                    {activePack.slots.map((s) => (
                      <div
                        key={s.slot}
                        style={{
                          display: "flex",
                          alignItems: "center",
                          gap: 8,
                          padding: "5px 10px",
                          background: "var(--paper)",
                          border: "1px solid var(--rule-strong)",
                          borderRadius: 4,
                        }}
                      >
                        <div style={{ flex: 1, minWidth: 0 }}>
                          <div style={{ fontSize: 12, fontWeight: 800 }}>{s.label}</div>
                          <div className="muted-note" style={{ fontSize: 11 }}>
                            {s.fileName ? `已绑定：${s.fileName}` : "默认：和风清韵合成音"}
                          </div>
                        </div>
                        <button
                          className="btn sm subtle"
                          onClick={() => audioEngine.playSfx(s.slot, activePack)}
                          title="试听"
                        >
                          <IconPlay size={12} />
                        </button>
                        {activePack.editable && (
                          <>
                            <label className="btn sm" style={{ cursor: "pointer" }}>
                              <IconUpload size={12} />
                              上传
                              <input
                                type="file"
                                accept="audio/*,.mp3,.m4a,.wav,.ogg,.flac"
                                style={{ display: "none" }}
                                onChange={(e) => {
                                  handleUploadSlot(activePack.id, s.slot, e.target.files?.[0]);
                                  e.target.value = "";
                                }}
                              />
                            </label>
                            {s.fileName && (
                              <button
                                className="btn sm danger"
                                onClick={() => handleDeleteSlot(activePack.id, s.slot)}
                                title="恢复默认"
                              >
                                <IconTrash size={12} />
                              </button>
                            )}
                          </>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              <div className="flex-row" style={{ paddingTop: 6 }}>
                <strong style={{ fontSize: 12 }}>新建扩展音效包：</strong>
                <input
                  className="field"
                  style={{ width: 140 }}
                  placeholder="英文ID (如 custom1)"
                  value={newPackId}
                  onChange={(e) => setNewPackId(e.target.value)}
                />
                <input
                  className="field"
                  style={{ width: 180 }}
                  placeholder="显示名称"
                  value={newPackName}
                  onChange={(e) => setNewPackName(e.target.value)}
                />
                <button className="btn sm primary" onClick={handleCreatePack}>
                  + 创建
                </button>
              </div>
            </div>
          )}

          {tab === "update" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
              <div className="flex-row">
                <span className="chip mono-path">程序 v{version?.version || "2.1.0"}</span>
                <span className="chip ochre mono-path">词库 {version?.vocabVersion || "—"}</span>
                <span className="chip mono-path">构建 {version?.buildTime || "dev"}</span>
                {updateState?.lastCheckedAt && (
                  <span className="muted-note">上次检查：{updateState.lastCheckedAt}</span>
                )}
              </div>

              {updateState?.stagedVersion && (
                <div
                  className="flex-row"
                  style={{
                    padding: "8px 12px",
                    border: "1.5px solid var(--take)",
                    borderRadius: 4,
                    background: "var(--take-tint)",
                  }}
                >
                  <strong style={{ color: "var(--take)", fontSize: 13 }}>
                    已就绪待更新：v{updateState.stagedVersion}（{updateState.stagedKind?.toUpperCase()}）
                  </strong>
                  <div className="spacer" />
                  <button className="btn sm primary" onClick={handleApplyUpdate} disabled={busy}>
                    立即重启应用更新
                  </button>
                </div>
              )}

              <div className="flex-row">
                <strong style={{ width: 96 }}>主更新源：</strong>
                {(
                  [
                    ["gitee", "Gitee（默认）"],
                    ["gitea", "自建 Gitea"],
                    ["github", "GitHub"],
                    ["custom", "自定义 URL"],
                  ] as Array<[UpdateSource, string]>
                ).map(([src, label]) => (
                  <button
                    key={src}
                    className={`seg-btn ${cfg.updateSource === src ? "active" : ""}`}
                    onClick={() => onUpdateCfg({ updateSource: src })}
                  >
                    {label}
                  </button>
                ))}
              </div>

              <div style={{ display: "grid", gridTemplateColumns: "110px 1fr 90px", gap: 8, alignItems: "center" }}>
                <span className="muted-note" style={{ fontWeight: 700 }}>Gitee（最新）</span>
                <input
                  className="field mono-path"
                  placeholder="https://gitee.com/coldestbow30654/goi-duel"
                  value={cfg.giteeRepo}
                  onChange={(e) => onUpdateCfg({ giteeRepo: e.target.value })}
                />
                <input
                  className="field mono-path"
                  placeholder="分支"
                  value={cfg.giteeBranch}
                  onChange={(e) => onUpdateCfg({ giteeBranch: e.target.value })}
                />

                <span className="muted-note" style={{ fontWeight: 700 }}>自建 Gitea</span>
                <input
                  className="field mono-path"
                  placeholder="https://git.blym.top/COLDESTBOW30654/goi-duel"
                  value={cfg.giteaRepo}
                  onChange={(e) => onUpdateCfg({ giteaRepo: e.target.value })}
                />
                <input
                  className="field mono-path"
                  placeholder="分支"
                  value={cfg.giteaBranch}
                  onChange={(e) => onUpdateCfg({ giteaBranch: e.target.value })}
                />

                <span className="muted-note" style={{ fontWeight: 700 }}>GitHub（全量）</span>
                <input
                  className="field mono-path"
                  placeholder="https://github.com/COLDESTBOW30654/goi-duel"
                  value={cfg.githubRepo}
                  onChange={(e) => onUpdateCfg({ githubRepo: e.target.value })}
                />
                <input
                  className="field mono-path"
                  placeholder="分支"
                  value={cfg.githubBranch}
                  onChange={(e) => onUpdateCfg({ githubBranch: e.target.value })}
                />
              </div>

              {cfg.updateSource === "custom" && (
                <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                  <input
                    className="field mono-path"
                    placeholder="自定义 app.json 完整 URL"
                    value={cfg.customAppManifestUrl}
                    onChange={(e) => onUpdateCfg({ customAppManifestUrl: e.target.value })}
                  />
                  <input
                    className="field mono-path"
                    placeholder="自定义 vocab.json 完整 URL"
                    value={cfg.customVocabManifestUrl}
                    onChange={(e) => onUpdateCfg({ customVocabManifestUrl: e.target.value })}
                  />
                  <input
                    className="field mono-path"
                    placeholder="自定义 announcements.json 完整 URL"
                    value={cfg.customAnnouncementsUrl}
                    onChange={(e) => onUpdateCfg({ customAnnouncementsUrl: e.target.value })}
                  />
                  <input
                    className="field mono-path"
                    placeholder="自定义 CHANGELOG.md 完整 URL"
                    value={cfg.customChangelogUrl}
                    onChange={(e) => onUpdateCfg({ customChangelogUrl: e.target.value })}
                  />
                </div>
              )}

              <div className="flex-row" style={{ gap: 14 }}>
                <label className="flex-row muted-note" style={{ cursor: "pointer", gap: 5 }}>
                  <input
                    type="checkbox"
                    checked={cfg.autoCheckUpdates}
                    onChange={(e) => onUpdateCfg({ autoCheckUpdates: e.target.checked })}
                  />
                  启动后台检查更新与公告
                </label>
                <label className="flex-row muted-note" style={{ cursor: "pointer", gap: 5 }}>
                  <input
                    type="checkbox"
                    checked={cfg.updateFallback}
                    onChange={(e) => onUpdateCfg({ updateFallback: e.target.checked })}
                  />
                  Gitee → Gitea → GitHub 回退
                </label>
                <label className="flex-row muted-note" style={{ cursor: "pointer", gap: 5 }}>
                  <input
                    type="checkbox"
                    checked={cfg.useReleasesApiFallback}
                    onChange={(e) => onUpdateCfg({ useReleasesApiFallback: e.target.checked })}
                  />
                  Releases API 兜底
                </label>
                <label className="flex-row muted-note" style={{ cursor: "pointer", gap: 5 }}>
                  <input
                    type="checkbox"
                    checked={cfg.silentVocabUpdate}
                    onChange={(e) => onUpdateCfg({ silentVocabUpdate: e.target.checked })}
                  />
                  词库静默更新
                </label>
                <label className="flex-row muted-note" style={{ cursor: "pointer", gap: 5 }}>
                  <input
                    type="checkbox"
                    checked={cfg.silentAppUpdate}
                    onChange={(e) => onUpdateCfg({ silentAppUpdate: e.target.checked })}
                  />
                  程序静默暂存
                </label>
                <div className="spacer" />
                <button className="btn sm primary" onClick={handleCheckAppUpdate} disabled={busy}>
                  <IconRefresh size={14} />
                  检查更新
                </button>
              </div>

              {appUpdateRes && (
                <div style={{ padding: 12, background: "var(--washi)", border: "1.5px solid var(--ink)", borderRadius: 4 }}>
                  {!appUpdateRes.configured && <div className="muted-note">{appUpdateRes.message}</div>}
                  {appUpdateRes.configured && !appUpdateRes.ok && (
                    <div style={{ color: "var(--shu)", fontSize: 13 }}>
                      {appUpdateRes.error}
                      {updateState?.lastCheckedAt && (
                        <div className="muted-note" style={{ marginTop: 4 }}>
                          当前离线，已保留本地缓存（上次检查：{updateState.lastCheckedAt}）
                        </div>
                      )}
                    </div>
                  )}
                  {appUpdateRes.configured && appUpdateRes.ok && (
                    <div style={{ fontSize: 13, display: "flex", flexDirection: "column", gap: 8 }}>
                      <div className="flex-row">
                        <span className="chip ai">源：{appUpdateRes.source}</span>
                        {appUpdateRes.isForced && <span className="chip shu">强制更新</span>}
                        {appUpdateRes.superseded && <span className="chip ochre">已清除旧暂存</span>}
                        <strong>
                          {appUpdateRes.hasUpdate
                            ? `发现新版本 v${appUpdateRes.latestVersion}`
                            : `当前已是最新版（v${appUpdateRes.currentVersion}）`}
                        </strong>
                      </div>
                      {appUpdateRes.notes && <div className="muted-note">{appUpdateRes.notes}</div>}
                      {appUpdateRes.hasUpdate && appUpdateRes.changelog && appUpdateRes.changelog.length > 0 && (
                        <ul style={{ margin: 0, paddingLeft: 18, fontSize: 12, lineHeight: 1.6 }}>
                          {appUpdateRes.changelog[0].items.slice(0, 5).map((it, idx) => (
                            <li key={idx}>{it}</li>
                          ))}
                        </ul>
                      )}
                      {appUpdateRes.hasUpdate && appUpdateRes.downloads && appUpdateRes.downloads.length > 0 && (
                        <div className="flex-row">
                          {appUpdateRes.downloads.map((d) =>
                            d.kind === "exe" || d.kind === "zip" ? (
                              <button
                                key={d.url}
                                className="btn sm primary"
                                disabled={busy || !d.sha256}
                                onClick={() => handleStageUpdate(d.url)}
                                title={d.sha256 ? `SHA256: ${d.sha256}` : "缺少 SHA256"}
                              >
                                <IconDownload size={13} />
                                {d.label}
                              </button>
                            ) : (
                              <a
                                key={d.url}
                                href={d.url}
                                target="_blank"
                                rel="noreferrer"
                                className="btn sm"
                                style={{ textDecoration: "none" }}
                              >
                                {d.label}
                              </a>
                            ),
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              )}

              {resolvedSources.length > 0 && (
                <div style={{ border: "1px solid var(--rule-strong)", borderRadius: 4, padding: "8px 10px", background: "var(--paper)" }}>
                  <div className="muted-note" style={{ fontWeight: 700, marginBottom: 4 }}>已解析清单地址：</div>
                  {resolvedSources.map((s) => (
                    <div key={s.source} className="mono-path muted-note" style={{ fontSize: 11 }}>
                      [{s.source}] {s.appManifest}
                    </div>
                  ))}
                </div>
              )}

              <div className="muted-note mono-path" style={{ margin: 0 }}>
                {version?.dataDir || "data/"}
              </div>
            </div>
          )}
        </div>

        <div className="modal-foot">
          <button className="btn primary" onClick={onClose}>
            完成
          </button>
        </div>
      </div>
    </div>
  );
}
