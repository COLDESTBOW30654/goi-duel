# Changelog

## 2.2.4 (2026-12-31)
- 自更新替换为 Go 原生 `-apply-update` 模式（使用 Win32 `WaitForSingleObject` 等待旧进程退出、备份、带锁重试覆盖与重启），彻底移除 `powershell.exe` / `cmd.exe` 运行时依赖，同时显著降低杀软启发式误报并支持无 PowerShell 系统
- 构建去除 `-s -w` 符号剥离，并通过 `go-winres` 嵌入正规 Windows PE VersionInfo（产品名、版本号、AGPL-3.0 版权说明）、DPI 感知清单与朱印「語」应用图标

## 2.2.3 (2026-12-31)
- 修复 Windows 更新脚本启动标志冲突（移除 `DETACHED_PROCESS`，仅保留 `CREATE_NO_WINDOW`），解决 `powershell.exe` 静默退出导致重启更新失败的问题
- 简化启动器 `打开游戏.bat` 为纯 ASCII `for %%F` 通配符写法（零 PowerShell 依赖）
- 补齐 `GitHub 直链更新 (ZIP)` 至 `manifests/app.json`（三端直链齐备）

## 2.2.2 (2026-12-31)
- 启动器 `打开游戏.bat` 重写为纯 ASCII CRLF（隐藏 `powershell.exe` 启动），消除 `cmd.exe` 中文路径/LF 编码隐患
- 运行时透传 `update/apply_error.log`，支持在更新胶囊查看并一键关闭清除
- 新增单实例健康探测：重复双击同一便携包自动唤起已有窗口，避免多开抢写 `data/`
- 背景音乐改为按需加载，消除关闭音乐启动时的 `net::ERR_ABORTED`
- 启动检查统一传递 `4s` per-request 超时，在线环境下静默词库更新失败透传提醒
- 结算页新增「下一组开战」快捷按钮（仅在「当前组新词」模式且仍有后续词组时显示）
- 设置页「常规与朗读」新增一键导出/恢复 `data/` 快照 `.zip`（默认轻量不含音频，可选勾选包含自定义音频与音效包，恢复前自动备份并校验防 Zip Slip）
- 同步更新 `README.md` 与 `使用说明.txt`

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
