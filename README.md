# 語彙対決 (`goi-duel`)

面向教室投影与还原卡环境的离线日语单词双人抢答工具。  
采用 **Go 单文件后端 + React / TypeScript / Vite 前端**，日系和纸 × 墨印风格。

## 特性

- **便携持久化**：所有配置、进度指针、洗牌袋、错题本、背景音乐、音效包和词库备份均读写于 `.exe` 同级目录的 `data/` 中，不依赖浏览器存储。
- **双人抢答**：蓝方（`A / S / D / F` 或 `1–4`）vs 红方（`J / K / L / ;` 或 `7–0`），开局即战。
- **词库管理**：
  - 保留 `1–1999` 原始 ID，支持「上一组 / 下一组」推进学习进度；
  - 支持 `义务 / 高中` 级别与词性筛选，以及持久化洗牌袋；
  - 自动排除同音/同义歧义干扰项；
  - 支持在线编辑、异常筛选、CSV/JSON 导入预览、自动备份（`data/backups/`）与一键回滚。
- **双通道日语朗读**：优先播放 `data/audio/words/<id>.mp3`，缺失时回退系统 `ja-JP` 语音。`scripts/gen_tts.py` 支持批量生成离线词音。
- **音频与音效包**：
  - 内置已授权背景音乐 `2_23_AM_2.mp3`；
  - 内置 Web Audio 合成音效包「和风清韵」，支持新建自定义音效包与上传本地音频。
- **多源更新**：默认指向 `COLDESTBOW30654/goi-duel`，支持 Gitee / 自建 Gitea / GitHub / 自定义 URL 切换与自动回退，清单位于 `manifests/`。

## 本地构建

前置环境：Go 1.22+、Node.js 18+、Python 3.10+（可选，用于生成离线词音）。

```powershell
pwsh -ExecutionPolicy Bypass -File scripts\build.ps1
python scripts\gen_tts.py --range 1412-1471
```

## 目录结构

```text
├── manifests/        # 更新清单模板 (app.json / vocab.json)
├── scripts/          # 资源提取、TTS 生成与构建脚本
├── server/           # Go 便携后端（内嵌前端、默认词库与已授权背景音乐）
├── web/              # React 19 + TypeScript + Vite 前端源码
└── dist/             # 本地便携发布包（已 gitignore）
```

## 开源协议

基于 **GNU Affero General Public License v3.0 (AGPL-3.0)** 开源，详见 [LICENSE](LICENSE)。
