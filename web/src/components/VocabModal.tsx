import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "../api/client";
import { isAnomalyEntry } from "../game/questionGen";
import type {
  BackupInfo,
  ImportPreview,
  VocabEntry,
  VocabMeta,
  VocabUpdateCheckResult,
} from "../types";
import { IconClose, IconDownload, IconRefresh, IconUpload } from "./Icons";

interface VocabModalProps {
  vocab: VocabEntry[];
  meta: VocabMeta | null;
  onVocabChanged: (words: VocabEntry[], meta: VocabMeta) => void;
  onToast: (msg: string) => void;
  onClose: () => void;
}

type VocabTab = "browse" | "import" | "backups";
type FilterKind = "all" | "anomaly" | "disabled" | "annotated";

const EMPTY_ENTRY: VocabEntry = {
  id: 0,
  word: "",
  kana: "",
  pos: "名词",
  zh: "",
  level: "义务",
  disabled: false,
  note: "",
};

export function VocabModal({ vocab, meta, onVocabChanged, onToast, onClose }: VocabModalProps) {
  const [tab, setTab] = useState<VocabTab>("browse");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<FilterKind>("all");
  const [page, setPage] = useState(0);
  const [editing, setEditing] = useState<VocabEntry | null>(null);
  const [isNew, setIsNew] = useState(false);

  // Import & remote update
  const [importFile, setImportFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [importMode, setImportMode] = useState<"merge" | "replace">("merge");
  const [remoteResult, setRemoteResult] = useState<VocabUpdateCheckResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [backups, setBackups] = useState<BackupInfo[]>([]);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const pageSize = 50;

  useEffect(() => {
    if (tab === "backups") {
      api.listBackups().then(setBackups).catch(() => setBackups([]));
    }
  }, [tab]);

  const counts = useMemo(
    () => ({
      anomaly: vocab.filter(isAnomalyEntry).length,
      disabled: vocab.filter((w) => w.disabled).length,
      annotated: vocab.filter((w) => !!w.note).length,
    }),
    [vocab],
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return vocab.filter((w) => {
      if (filter === "anomaly" && !isAnomalyEntry(w)) return false;
      if (filter === "disabled" && !w.disabled) return false;
      if (filter === "annotated" && !w.note) return false;
      if (!q) return true;
      return (
        String(w.id).includes(q) ||
        w.word.toLowerCase().includes(q) ||
        w.kana.toLowerCase().includes(q) ||
        w.zh.toLowerCase().includes(q) ||
        w.pos.toLowerCase().includes(q)
      );
    });
  }, [filter, query, vocab]);

  const pageCount = Math.max(1, Math.ceil(filtered.length / pageSize));
  const curPage = Math.min(page, pageCount - 1);
  const pageItems = filtered.slice(curPage * pageSize, (curPage + 1) * pageSize);

  const saveEdit = async () => {
    if (!editing) return;
    if (!editing.kana.trim() || !editing.zh.trim()) {
      onToast("假名与中文释义不能为空");
      return;
    }
    setBusy(true);
    try {
      const clean: VocabEntry = {
        ...editing,
        word: editing.word.trim() || editing.kana.trim(),
        kana: editing.kana.trim(),
        pos: editing.pos.trim() || "名词",
        zh: editing.zh.trim(),
      };
      const next = isNew
        ? [...vocab, clean]
        : vocab.map((w) => (w.id === clean.id ? clean : w));
      const res = await api.saveVocab(next, "", "manual");
      onVocabChanged(res.words, res.meta);
      setEditing(null);
      onToast(isNew ? `已新增词条 #${clean.id}` : `已更新词条 #${clean.id}`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "保存失败");
    } finally {
      setBusy(false);
    }
  };

  const toggleDisabled = async (entry: VocabEntry) => {
    setBusy(true);
    try {
      const next = vocab.map((w) =>
        w.id === entry.id ? { ...w, disabled: !w.disabled } : w,
      );
      const res = await api.saveVocab(next, "", "manual");
      onVocabChanged(res.words, res.meta);
      onToast(entry.disabled ? `已启用 #${entry.id}` : `已停用 #${entry.id}`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "操作失败");
    } finally {
      setBusy(false);
    }
  };

  const exportCsv = (templateOnly = false) => {
    const esc = (v: string | number | boolean) => `"${String(v).replace(/"/g, '""')}"`;
    const rows = templateOnly
      ? [[1, "挨拶", "あいさつ", "名词/サ变动词", "问候；寒暄", "义务", "false", "示例"]]
      : vocab.map((w) => [w.id, w.word, w.kana, w.pos, w.zh, w.level, w.disabled, w.note]);
    const csv = [
      ["id", "word", "kana", "pos", "zh", "level", "disabled", "note"].map(esc).join(","),
      ...rows.map((r) => r.map(esc).join(",")),
    ].join("\r\n");
    const blob = new Blob(["\ufeff" + csv], { type: "text/csv;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = templateOnly ? "词库导入模板.csv" : "日语单词词库导出.csv";
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(a.href), 2000);
  };

  const handleFilePick = async (file: File | undefined) => {
    if (!file) return;
    setImportFile(file);
    setBusy(true);
    try {
      const prev = await api.previewVocabImport(file);
      setPreview(prev);
    } catch (e) {
      setPreview(null);
      onToast(e instanceof Error ? e.message : "文件解析失败");
    } finally {
      setBusy(false);
    }
  };

  const applyLocalImport = async () => {
    if (!importFile) return;
    setBusy(true);
    try {
      const res = await api.applyVocabImport(importFile, importMode);
      onVocabChanged(res.words, res.meta);
      setImportFile(null);
      setPreview(null);
      onToast(`词库已更新：新增 ${res.preview.added} / 修改 ${res.preview.modified}`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "导入失败");
    } finally {
      setBusy(false);
    }
  };

  const checkRemote = async () => {
    setBusy(true);
    try {
      const res = await api.checkVocabUpdate();
      setRemoteResult(res);
      if (!res.configured) onToast(res.message || "未配置更新源");
      else if (res.ok === false) onToast(res.error || "检查失败");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "检查远端词库失败");
    } finally {
      setBusy(false);
    }
  };

  const applyRemote = async () => {
    setBusy(true);
    try {
      const res = await api.applyVocabUpdate(importMode);
      onVocabChanged(res.words, res.meta);
      setRemoteResult(null);
      onToast(`已从 ${res.source} 同步最新词库（${res.meta.vocabVersion}）`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : "同步失败");
    } finally {
      setBusy(false);
    }
  };

  const handleRestore = async (name: string) => {
    if (!window.confirm(`确定回滚到备份 ${name} 吗？（当前词库会先自动备份）`)) return;
    setBusy(true);
    try {
      const res = await api.restoreBackup(name);
      onVocabChanged(res.words, res.meta);
      setBackups(await api.listBackups());
      onToast("已回滚到指定历史版本");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "回滚失败");
    } finally {
      setBusy(false);
    }
  };

  const handleResetDefault = async () => {
    if (!window.confirm("确定恢复内置默认校订词库吗？（当前词库会先自动备份到 data/backups/）")) return;
    setBusy(true);
    try {
      const res = await api.resetVocab();
      onVocabChanged(res.words, res.meta);
      onToast("已恢复内置默认词库");
    } catch (e) {
      onToast(e instanceof Error ? e.message : "重置失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="goi-dialog-scrim" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal-panel wide">
        <div className="modal-head">
          <h2 className="modal-title">
            <span className="hanko ai" style={{ width: 32, height: 32, fontSize: 16 }}>
              辞
            </span>
            词库管理
            <span className="chip ochre">{meta?.vocabVersion || "builtin"}</span>
            <span className="chip">{vocab.length} 词</span>
          </h2>
          <button className="btn sm subtle" onClick={onClose}>
            <IconClose size={16} />
          </button>
        </div>

        <div className="modal-body">
          <div className="tabs">
            <button className={`tab-btn ${tab === "browse" ? "active" : ""}`} onClick={() => setTab("browse")}>
              浏览与校订
            </button>
            <button className={`tab-btn ${tab === "import" ? "active" : ""}`} onClick={() => setTab("import")}>
              离线导入 / 在线拉取更新
            </button>
            <button className={`tab-btn ${tab === "backups" ? "active" : ""}`} onClick={() => setTab("backups")}>
              历史备份与回滚
            </button>
          </div>

          {tab === "browse" && (
            <>
              <div className="flex-row" style={{ marginBottom: 10 }}>
                <input
                  className="field"
                  style={{ width: 220 }}
                  placeholder="搜索序号 / 汉字 / 假名 / 释义"
                  value={query}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setPage(0);
                  }}
                />
                {(
                  [
                    ["all", `全部 (${vocab.length})`],
                    ["anomaly", `异常待校订 (${counts.anomaly})`],
                    ["annotated", `已校订 (${counts.annotated})`],
                    ["disabled", `已停用 (${counts.disabled})`],
                  ] as const
                ).map(([k, label]) => (
                  <button
                    key={k}
                    className={`seg-btn ${filter === k ? "active" : ""}`}
                    onClick={() => {
                      setFilter(k);
                      setPage(0);
                    }}
                  >
                    {label}
                  </button>
                ))}
                <div className="spacer" />
                <button
                  className="btn sm primary"
                  onClick={() => {
                    const maxId = vocab.reduce((m, w) => Math.max(m, w.id), 0);
                    setEditing({ ...EMPTY_ENTRY, id: maxId + 1 });
                    setIsNew(true);
                  }}
                >
                  + 新增词条
                </button>
                <button className="btn sm" onClick={() => exportCsv(false)}>
                  <IconDownload size={14} />
                  导出
                </button>
              </div>

              {editing && (
                <div
                  style={{
                    border: "1.5px solid var(--ink)",
                    background: "var(--washi)",
                    borderRadius: 4,
                    padding: 12,
                    marginBottom: 12,
                  }}
                >
                  <div className="flex-row" style={{ marginBottom: 8 }}>
                    <strong>{isNew ? "新增词条" : `编辑词条 #${editing.id}`}</strong>
                    <div className="spacer" />
                    <button className="btn sm subtle" onClick={() => setEditing(null)}>
                      取消
                    </button>
                    <button className="btn sm primary" onClick={saveEdit} disabled={busy}>
                      保存
                    </button>
                  </div>
                  <div style={{ display: "grid", gridTemplateColumns: "repeat(6, minmax(0, 1fr))", gap: 8 }}>
                    <input
                      className="field"
                      type="number"
                      placeholder="ID"
                      disabled={!isNew}
                      value={editing.id}
                      onChange={(e) => setEditing({ ...editing, id: Number(e.target.value) || 0 })}
                    />
                    <input
                      className="field"
                      placeholder="汉字 / 写法"
                      value={editing.word}
                      onChange={(e) => setEditing({ ...editing, word: e.target.value })}
                    />
                    <input
                      className="field"
                      placeholder="假名"
                      value={editing.kana}
                      onChange={(e) => setEditing({ ...editing, kana: e.target.value })}
                    />
                    <input
                      className="field"
                      placeholder="词性"
                      value={editing.pos}
                      onChange={(e) => setEditing({ ...editing, pos: e.target.value })}
                    />
                    <input
                      className="field"
                      placeholder="中文释义"
                      value={editing.zh}
                      onChange={(e) => setEditing({ ...editing, zh: e.target.value })}
                    />
                    <select
                      className="field"
                      value={editing.level}
                      onChange={(e) => setEditing({ ...editing, level: e.target.value })}
                    >
                      <option value="义务">义务</option>
                      <option value="高中">高中</option>
                    </select>
                  </div>
                  <input
                    className="field"
                    style={{ width: "100%", marginTop: 8 }}
                    placeholder="备注 / 校订说明（可选）"
                    value={editing.note}
                    onChange={(e) => setEditing({ ...editing, note: e.target.value })}
                  />
                </div>
              )}

              <div style={{ maxHeight: "48vh", overflowY: "auto", border: "1.5px solid var(--ink)", borderRadius: 4 }}>
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>#</th>
                      <th>汉字 / 写法</th>
                      <th>假名</th>
                      <th>词性</th>
                      <th>释义</th>
                      <th>级别</th>
                      <th>备注</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {pageItems.map((w) => (
                      <tr key={w.id} className={w.disabled ? "is-disabled" : ""}>
                        <td style={{ fontVariantNumeric: "tabular-nums" }}>#{w.id}</td>
                        <td className="jp-text" style={{ fontWeight: 700 }}>{w.word}</td>
                        <td className="jp-text">{w.kana}</td>
                        <td>{w.pos}</td>
                        <td>{w.zh}</td>
                        <td>
                          <span className="chip">{w.level}</span>
                        </td>
                        <td className="muted-note" style={{ maxWidth: 180 }}>
                          {w.note || (isAnomalyEntry(w) ? "⚠ 疑似异常" : "")}
                        </td>
                        <td style={{ whiteSpace: "nowrap" }}>
                          <button
                            className="btn sm subtle"
                            onClick={() => {
                              setEditing({ ...w });
                              setIsNew(false);
                            }}
                          >
                            编辑
                          </button>{" "}
                          <button className="btn sm subtle" onClick={() => toggleDisabled(w)}>
                            {w.disabled ? "启用" : "停用"}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              <div className="flex-row" style={{ marginTop: 10 }}>
                <span className="muted-note">
                  共筛选 {filtered.length} 条 · 第 {curPage + 1} / {pageCount} 页
                </span>
                <div className="spacer" />
                <button className="btn sm" disabled={curPage <= 0} onClick={() => setPage(curPage - 1)}>
                  上一页
                </button>
                <button
                  className="btn sm"
                  disabled={curPage >= pageCount - 1}
                  onClick={() => setPage(curPage + 1)}
                >
                  下一页
                </button>
              </div>
            </>
          )}

          {tab === "import" && (
            <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
              <div style={{ border: "1.5px solid var(--ink)", borderRadius: 4, padding: 14, background: "var(--washi)" }}>
                <div className="flex-row" style={{ marginBottom: 8 }}>
                  <strong>方式一：离线导入 CSV / JSON 更新包</strong>
                  <div className="spacer" />
                  <button className="btn sm subtle" onClick={() => exportCsv(true)}>
                    <IconDownload size={14} />
                    下载 CSV 模板
                  </button>
                </div>
                <p className="muted-note" style={{ margin: "0 0 10px" }}>
                  导入前会先预览变更 diff，写入前自动备份当前词库至 data/backups/。
                </p>
                <div className="flex-row">
                  <input
                    ref={fileInputRef}
                    type="file"
                    accept=".csv,.json"
                    style={{ display: "none" }}
                    onChange={(e) => handleFilePick(e.target.files?.[0])}
                  />
                  <button className="btn sm" onClick={() => fileInputRef.current?.click()} disabled={busy}>
                    <IconUpload size={14} />
                    选择 CSV / JSON 文件
                  </button>
                  <select
                    className="field"
                    value={importMode}
                    onChange={(e) => setImportMode(e.target.value as "merge" | "replace")}
                  >
                    <option value="merge">增量合并（按 ID 更新/新增，保留其余）</option>
                    <option value="replace">全量替换（先自动备份旧版）</option>
                  </select>
                  {preview && (
                    <button className="btn sm primary" onClick={applyLocalImport} disabled={busy}>
                      确认写入更新
                    </button>
                  )}
                </div>

                {preview && (
                  <div style={{ marginTop: 12, padding: 10, background: "var(--paper)", border: "1px solid var(--rule-strong)", borderRadius: 4 }}>
                    <div className="flex-row" style={{ marginBottom: 6 }}>
                      <span className="chip take">新增 {preview.added}</span>
                      <span className="chip ochre">修改 {preview.modified}</span>
                      <span className="chip">未变 {preview.unchanged}</span>
                      {preview.invalid > 0 && <span className="chip shu">异常跳过 {preview.invalid}</span>}
                    </div>
                    {preview.samples.length > 0 && (
                      <div className="muted-note" style={{ maxHeight: 160, overflowY: "auto" }}>
                        {preview.samples.slice(0, 15).map((s) => (
                          <div key={`${s.kind}-${s.id}`}>
                            [{s.kind === "add" ? "新增" : "修改"}] #{s.id} {s.after.word} [{s.after.kana}] — {s.after.zh}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>

              <div style={{ border: "1.5px solid var(--ink)", borderRadius: 4, padding: 14, background: "var(--washi)" }}>
                <div className="flex-row" style={{ marginBottom: 8 }}>
                  <strong>方式二：从 Gitee / Gitea / GitHub 在线拉取最新词库</strong>
                  <div className="spacer" />
                  <button className="btn sm" onClick={checkRemote} disabled={busy}>
                    <IconRefresh size={14} />
                    检查远端词库
                  </button>
                </div>
                <p className="muted-note" style={{ margin: 0 }}>
                  更新源仓库可在「设置 → 更新源」中配置，默认以 Gitee 优先，失败可自动回退 Gitea / GitHub。
                </p>

                {remoteResult && (
                  <div style={{ marginTop: 10, padding: 10, background: "var(--paper)", border: "1px solid var(--rule-strong)", borderRadius: 4 }}>
                    {!remoteResult.configured && <div className="muted-note">{remoteResult.message}</div>}
                    {remoteResult.configured && remoteResult.ok === false && (
                      <div style={{ color: "var(--shu)", fontSize: 13 }}>{remoteResult.error}</div>
                    )}
                    {remoteResult.configured && remoteResult.ok && (
                      <>
                        <div className="flex-row" style={{ marginBottom: 6 }}>
                          <span className="chip ai">源：{remoteResult.source}</span>
                          <span className="chip">当前：{remoteResult.currentVersion}</span>
                          <span className="chip ochre">远端：{remoteResult.latestVersion}</span>
                          {remoteResult.preview && (
                            <>
                              <span className="chip take">+{remoteResult.preview.added}</span>
                              <span className="chip ochre">~{remoteResult.preview.modified}</span>
                            </>
                          )}
                        </div>
                        {remoteResult.notes && <div className="muted-note">{remoteResult.notes}</div>}
                        <div className="flex-row" style={{ marginTop: 8 }}>
                          <button className="btn sm primary" onClick={applyRemote} disabled={busy}>
                            拉取并{importMode === "merge" ? "增量合并" : "全量替换"}
                          </button>
                        </div>
                      </>
                    )}
                  </div>
                )}
              </div>
            </div>
          )}

          {tab === "backups" && (
            <div>
              <div className="flex-row" style={{ marginBottom: 10 }}>
                <span className="muted-note">
                  每次修改、导入、在线更新或恢复默认都会自动生成快照（最多保留最近 10 份）
                </span>
                <div className="spacer" />
                <button className="btn sm danger" onClick={handleResetDefault} disabled={busy}>
                  恢复内置默认词库
                </button>
              </div>
              {backups.length === 0 ? (
                <div style={{ padding: "36px 0", textAlign: "center" }} className="muted-note">
                  暂无历史备份（修改或导入词库后会自动生成）。
                </div>
              ) : (
                <div style={{ border: "1.5px solid var(--ink)", borderRadius: 4, overflow: "hidden" }}>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>备份文件</th>
                        <th>时间</th>
                        <th>词条数</th>
                        <th>大小</th>
                        <th>操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      {backups.map((b) => (
                        <tr key={b.name}>
                          <td>{b.name}</td>
                          <td className="muted-note">{b.createdAt}</td>
                          <td>{b.wordCount}</td>
                          <td className="muted-note">{Math.round(b.size / 1024)} KB</td>
                          <td>
                            <button className="btn sm" onClick={() => handleRestore(b.name)} disabled={busy}>
                              回滚到此版本
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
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
