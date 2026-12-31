# 語彙対決 (`goi-duel`)

面向教室投影与还原卡环境的离线日语单词双人抢答工具。  
采用 **Go 单文件后端 + React / TypeScript / Vite 前端**，日系和纸 × 墨印风格。

## 快速使用（下载即用）

从任一发行页下载 `goi-duel-<版本>-win-x64.zip`，解压到 **不会被还原的分区**（如 `D:` 或 U 盘），双击 `日语单词对战.exe` 或 `打开游戏.bat` 即可启动：

- **Gitee（国内推荐 / 最新发行）**：https://gitee.com/coldestbow30654/goi-duel/releases
- **自建 Gitea**：https://git.blym.top/COLDESTBOW30654/goi-duel/releases
- **GitHub（全量历史归档）**：https://github.com/COLDESTBOW30654/goi-duel/releases

> **无损升级**：发行包不含 `data/` 目录。解压覆盖旧程序目录或使用应用内一键更新，均会保留本地词库修改、学习进度、洗牌袋、错题本、背景音乐与自定义音效包。

## 核心特性

- **便携持久化与防多开**：所有运行数据固定读写于 `<exeDir>/data/`，零 `localStorage` / `IndexedDB` / `Cache API` 依赖；重复双击同一便携包时自动唤起已有窗口，避免多实例抢写数据。
- **双人抢答与课堂效率**：
  - 蓝方（`A / S / D / F` 或 `1–4`）vs 红方（`J / K / L / ;` 或 `7–0`），`Space` 暂停 / 继续，`Esc` 关闭弹窗；
  - 结算页展示含汉字写法复核表、本轮错题专练，并在「当前组新词」模式提供「切到下一组开战」。
- **词库管理**：
  - 保留 `1–1999` 原始 ID，支持进度指针推进与持久化洗牌袋；
  - 支持 `义务 / 高中` 级别与词性筛选，自动排除同音/同义歧义干扰项；
  - 支持增删改、异常筛选、CSV/JSON 导入预览、自动备份（`data/backups/`）与一键回滚。
- **一键数据快照备份与迁移**：可在「设置 → 常规与朗读」导出/恢复 `data/` 快照 `.zip`（默认仅含核心 JSON，可选勾选包含自定义音频与音效包；恢复前自动备份）。
- **双通道日语朗读与音频扩展**：
  - 优先播放 `data/audio/words/<id>.mp3`，缺失时回退系统 `ja-JP` 语音（可通过 `scripts/gen_tts.py` 批量生成离线词音）；
  - 公开仓库仅内置已授权背景音乐 `2_23_AM_2.mp3` 与 Web Audio 合成音效「和风清韵」；支持按需加载 BGM 及在 `data/sfx/<packId>/` 扩展自定义音效包。
- **清单权威更新与公告系统**：
  - 默认源顺序 `Gitee → Gitea → GitHub`，使用完整仓库 URL 并防缓存重查；
  - 公告、更新日志、强制更新（`forceUpdate` / `minVersion`）、直链 `.exe`/`.zip` 下载及 `SHA256` 校验由 `manifests/` 驱动，Releases API 仅在清单失败或无下载项时兜底；
  - 默认启用词库静默更新（保留用户显式关闭选项），对战中更新自动延迟至回首页生效，提供实时更新进度胶囊；
  - Windows 自更新采用 Go 原生 `-apply-update` 模式（零 `powershell.exe` / `cmd.exe` 依赖），嵌入正规 Windows 版本信息与应用图标，自动备份旧 `.exe` 并复用原端口窗口刷新。

## 本地构建与发布

前置环境：Go 1.22+、Node.js 18+、Python 3.10+（可选，用于生成离线词音）。

```powershell
# 构建便携版至 dist/
pwsh -ExecutionPolicy Bypass -File scripts\build.ps1

# 生成离线日语词音（示例：1412-1471 或 --all）
python scripts\gen_tts.py --range 1412-1471

# 打包发布 zip（不含 data/）并同步 manifests/app.json
pwsh -ExecutionPolicy Bypass -File scripts\release.ps1 -Version 2.2.1 -UpdateManifest
```

## 目录结构

```text
├── manifests/          # 更新清单与公告 (app.json / vocab.json / announcements.json)
├── scripts/            # 资源提取、TTS 生成、构建与发布脚本
│   └── launcher/       # 便携包启动器 (打开游戏.bat) 与使用说明
├── server/             # Go 便携后端（内嵌前端、默认词库与已授权背景音乐）
├── web/                # React 19 + TypeScript + Vite 前端源码
├── CHANGELOG.md        # 版本更新日志
└── dist/               # 本地便携发布包与 releases/（已 gitignore）
```

## 开源协议

基于 **GNU Affero General Public License v3.0 (AGPL-3.0)** 开源，详见 [LICENSE](LICENSE)。
