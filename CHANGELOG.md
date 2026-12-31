# Changelog

## 2.2.1 (2026-12-31)
- 修复 Windows 更新重启脚本在中文路径下因 `cmd.exe` UTF-8/LF 编码错位导致报错卡住的问题，改为纯 ASCII `apply_update.ps1` + UTF-8 JSON 配置无黑框静默替换（带文件锁重试与错误日志）
- 调整更新检查策略为仓库清单（`manifests/app.json`）唯一权威，仅在清单拉取失败或未配置下载项时回退 Releases API
- 过滤 Gitee Releases API 自动生成的 `/archive/` 源码包，避免误显示为更新包
- 合并 Releases API 具体版本页至同源通用发行页，消除重复外部下载按钮

## 2.2.0 (2026-12-31)
- 默认启用词库静默更新（通过 `configVersion` 迁移，保留用户显式关闭选项）
- 新增独立 `lastAppliedRemoteVocabVersion`，避免老师本地微调词库被相同远端版本覆盖
- 修复启动检查并发改写共享 `httpClient.Timeout` 的竞争问题
- 新增实时更新进度 API 与右上/底部进度提醒胶囊
- 对战中词库更新延迟到回首页自动安全刷新；程序重启更新复用原窗口并轮询 `/api/health` 自动刷新
- 新增 `scripts/release.ps1` 一键打包免 `data/` 的发布 `.zip` 并自动计算 `SHA256`

## 2.1.0 (2026-12-31)
- 修复 UI 字体顺序导致的路径反斜杠显示为 `¥` 问题（UI 中文字体优先、路径等宽字体、日语内容独立日文字体）
- 更新源升级为完整 URL 并默认预填 Gitee / 自建 Gitea / GitHub（兼容旧 `owner/repo` 简写迁移）
- 新增清单 + Releases Latest API 兜底、外链与 `.exe`/`.zip` 直链安全更新（解压跳过 `data/`）
- 每次检查强制防缓存重新拉取远端最新信息，并在出现更新版本时自动作废旧暂存包
- 新增仓库公告、更新日志、强制更新弹窗与词库/程序双通道静默更新（`SHA256` 校验 + 备份）

## 2.0.0 (2026-12-31)
- Go 单文件便携后端 + React/TypeScript/Vite 和纸墨印重构，运行数据全部落盘 `<exeDir>/data/`
- 移除花名册、抽人、姓名输入、排行榜与旧战绩
- 新增错题本、词库异常筛选/增删改/CSV 导入备份回滚、双通道日语朗读与可扩展音效包
