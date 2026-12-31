# 語彙対決 (`goi-duel`)

面向教室投影与 **C 盘重启还原卡** 环境的离线日语单词双人抢答工具。  
采用 **Go 单文件便携后端 + React / TypeScript / Vite 前端**，日系和纸 × 墨印视觉风格。

## 特性亮点

- **C 盘还原免疫**：零浏览器 `localStorage` / `IndexedDB` 依赖；所有配置、进度指针、洗牌袋、错题本、自选音乐、音效包和词库备份全部读写于 `.exe` 同级目录的 `data/` 中（放在 D 盘或 U 盘重启不丢）。
- **开局即战**：蓝方（`A / S / D / F` 或 `1–4`）vs 红方（`J / K / L / ;` 或 `7–0`）同题抢答，无花名册/抽人/排行干扰。
- **日系和纸 × 墨印设计**：浅色高对比课堂投影配色，硬边墨印阴影、朱印连击印章与 Canvas 水墨全屏庆功动效。
- **词库逻辑可靠**：
  - 保留 `1–1999` 原始 ID 连续稳定，支持一键「上一组 / 下一组」推进学习进度；
  - 支持叠加 `义务 / 高中` 级别与词性筛选，以及任意词池大小的**持久化洗牌袋**；
  - **防歧义干扰项排雷**：假名选义排除同音词，词义选假名排除同义词；
  - 词库管理支持异常筛选、在线编辑、CSV/JSON 离线导入预览（增量合并 / 全量替换）、自动快照备份（`data/backups/`）与一键回滚。
- **双通道日语朗读**：优先播放 `data/audio/words/<id>.mp3`，缺失时自动回退系统 `ja-JP` 语音。提供 `scripts/gen_tts.py`（支持免费开源 `edge-tts` 与 `gtts` 自动回退）。
- **无版权负担的默认音效 + 可扩展音效包**：
  - 仓库默认仅包含纯 Web Audio 实时合成的 **「和风清韵」** 音效包，零第三方版权音频；
  - 预留 **「迷你世界风（自定义槽位）」** 与新建音效包功能，后续可将自备/已授权的音频文件直接上传至 `data/sfx/<packId>/` 或 `data/audio/bgm/`。
- **多源更新接口**：默认预填 `COLDESTBOW30654/goi-duel`，支持在 **Gitee（默认主源）/ 自建 Gitea / GitHub / 自定义 URL** 间切换与自动回退，清单模板位于 `manifests/`。

## 版权音频隔离说明

本开源仓库**不包含**任何第三方游戏原声或受版权保护的背景音乐。  
本地开发时，你可以将自备或已获授权的音频文件放到被 `.gitignore` 忽略的 `private_assets/` 目录（或在应用「设置」界面直接上传到 `dist/data/`）：

```text
private_assets/
└── audio/
    ├── bgm/      # 自选/已授权背景音乐 (.mp3 / .m4a / .wav / .ogg / .flac)
    └── sfx/
        └── hok/  # 可选音效槽位 (combo1..combo6.m4a/mp3)
```

`scripts/build.ps1` 会自动检测该目录并在本地打包时复制到 `dist/data/`；干净克隆仓库也可直接正常编译运行（默认使用「和风清韵」合成音效）。

## 本地开发与构建

前置环境：Go 1.22+、Node.js 18+、Python 3.10+（仅生成离线词音时需要）。

```powershell
# 一键构建便携包到 dist/
pwsh -ExecutionPolicy Bypass -File scripts\build.ps1

# 生成默认 1412–1471 共 60 词离线发音 MP3（或 --all 生成全部）
python scripts\gen_tts.py --range 1412-1471
```

## 目录结构

```text
├── manifests/        # GitHub / Gitee / Gitea 更新清单模板 (app.json / vocab.json)
├── scripts/          # 资源提取、TTS 批量生成、一键构建与启动脚本
├── server/           # Go 便携后端（含 embed.FS 前端与默认校订词库）
├── web/              # React 19 + TypeScript + Vite 前端源码
├── dist/             # 构建产出（拷贝到 D 盘 / U 盘即可运行，已 gitignore）
└── private_assets/   # 本地私有/版权音频与旧备份（已 gitignore）
```

## 开源协议

本项目基于 **GNU Affero General Public License v3.0 (AGPL-3.0)** 开源，详见 [LICENSE](LICENSE)。
