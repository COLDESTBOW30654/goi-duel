# Project Rules — 語彙対決 (`goi-duel`)

## 1. Environment & Persistence
- Target PCs may restore/wipe `C:` on reboot; only the running partition (`D:` / USB drive) persists.
- Zero dependency on browser `localStorage`, `IndexedDB`, `Cache API`, `%APPDATA%`, or pre-installed runtimes / Windows `ja-JP` TTS voice packs.
- Store all mutable data, configs, progress, shuffle bags, mistakes, backups, custom audio, and update state under `<exeDir>/data/`.
- Source code (`server/`, `web/`, `scripts/`) stays separated from the portable build (`dist/`). Always clean `web/dist/` and `server/embedded/web/` before rebuilding so stale bundles do not bloat the `.exe`.

## 2. Product Scope
- Do **not** re-introduce removed features: student roster, random picker (`抽人`), pre-match name selection, leaderboard (`排行榜`), or per-student match history. Clicking start goes directly into Blue vs Red duel.
- Do **not** re-introduce the removed `miniworld` placeholder SFX pack.

## 3. UI, Typography & Interaction
- Visual style: light, high-contrast Japanese washi paper & sumi-ink classroom aesthetic (`#F6F1E7`, `#FCF9F2`, `#1C1F24`, Indigo `#1D4E7A`, Vermilion `#C23B32`, Bamboo `#266A4A`). Avoid dark-navy/gold glowing gradients, glassmorphism blur, emoji clutter, and emoji celebration graphics.
- Typography:
  - UI `--font-sans` must list **Chinese fonts before Japanese fonts** so ASCII `\` is never rendered as `¥`.
  - Use `--font-jp` specifically for Japanese prompts, kana, kanji, and quiz options.
  - Use `--font-mono` for disk paths and URLs.
- Button hit-boxes must remain **stationary on `:active`** (no `transform: translate(...)` on `:active`).
- Use project-namespaced overlay class names (e.g. `.goi-dialog-scrim`), never generic `.modal-backdrop`.
- Keep UI labels, comments, and docs concise and factual—do **not** put prompt instructions, meta explanations, or unnecessary tips into visible text or code comments.

## 4. Vocabulary & Quiz Integrity
- Preserve `1–1999` ID stability; mark duplicates `disabled: true` instead of deleting IDs.
- Never corrupt valid katakana words (e.g. `#1446 ノート`, `#1596 ピアノ`) during OCR cleanup.
- Question generation must exclude same-kana homophones in `kana2zh` and overlapping meanings in `zh2kana`.
- Persist shuffle bags in `data/config.json` across any pool size and advance study ranges via the progress pointer.

## 5. Audio & Licensing
- Repository license is **GNU AGPL-3.0** (`LICENSE`).
- Keep third-party copyrighted/unlicensed audio and legacy files strictly inside gitignored `private_assets/` and `legacy/`. Never commit them or `dist/` binaries to Git.
- Authorized audio (e.g. `server/embedded/audio/bgm/2_23_AM_2.mp3`) may be embedded.
- Keep `wa_synth` as the always-available clean fallback; auto-default to `hok` when `data/sfx/hok/` exists locally and always fall back from `embed.FS` to `data/sfx/<packId>/` when serving SFX files.
- Use dual-channel Japanese pronunciation (`data/audio/words/<id>.mp3` first, system `ja-JP` TTS fallback).

## 6. Repositories, Releases & Updates
- Use **full repository URLs** (while accepting legacy `owner/repo` shorthand via migration):
  - Gitee (default primary for manifests & latest release): `https://gitee.com/coldestbow30654/goi-duel`
  - Self-hosted Gitea: `https://git.blym.top/COLDESTBOW30654/goi-duel`
  - GitHub (full release history archive): `https://github.com/COLDESTBOW30654/goi-duel`
- Fallback order: `Gitee → Gitea → GitHub`.
- **Manifest-authoritative updates**: Drive announcements, changelog, `forceUpdate` / `minVersion`, vocab updates, silent updates, `downloads[]`, and `SHA256` from `manifests/` directly. Only fall back to Releases Latest API when `manifests/app.json` fails across all mirrors or defines no download links (anonymous `api.github.com` is rate-limited at `403`).
- When Releases API fallback runs: skip `/archive/` source code archives (e.g. Gitee returns `vX.Y.Z.zip` in `assets[]`) and upgrade generic `/releases` page links in place to `/releases/tag/<ver>` instead of duplicating buttons per source.
- Always re-fetch remote version/manifest info on every check (with cache-busting & `Cache-Control: no-cache`)—even if a newer version was already detected or staged earlier—and supersede stale staged updates when an even newer version appears.
- **Release packaging checklist**:
  1. Run `pwsh -ExecutionPolicy Bypass -File scripts\release.ps1 -Version <x.y.z> -UpdateManifest` (add `-IncludeGithubDirect` only if uploading the asset to GitHub Releases too) to build `dist/releases/goi-duel-<x.y.z>-win-x64.zip` (strictly excluding `data/` and `private_assets/`) and sync `sha256` + `downloads[]` into `manifests/app.json`.
  2. Never re-zip manually after computing `SHA256`. Never commit `dist/`, `dist/releases/`, or binaries to Git.
  3. Commit updated `manifests/`, `CHANGELOG.md`, and code; push `main` and formal tag `v<x.y.z>` (not draft/prerelease).
  4. Upload the exact `goi-duel-<x.y.z>-win-x64.zip` asset to Gitee/Gitea (and optionally GitHub) formal Release `v<x.y.z>`.
  5. Confirm mirror sync and verify `HEAD` returns `200` on every direct URL listed in `manifests/app.json`.
- **Safe self-update replacement**:
  - Never overwrite user `<exeDir>/data/` when extracting `.zip` release updates.
  - Require valid `SHA256` verification (per-mirror or shared) before staging/applying any update, and always create a backup before overwriting vocab or executables.
  - On Windows, perform executable replacement via native Go `-apply-update <update/apply_update.json>` executed by `update/staged.exe` (zero `powershell.exe` / `cmd.exe` / `.bat` runtime dependency), using Win32 `WaitForSingleObject`, file-lock retries, backup, and `update/apply_error.log`; clean up leftover `staged.exe` / `apply_update.json` / `extra_*` on next startup.
  - Keep standard Go symbols (do **not** pass `-s -w`) and embed Windows PE VersionInfo, manifest, and icon via `server/winres/` (`go-winres`) to reduce Windows Defender ML false positives.
  - Startup update/announcement checks must run asynchronously with short timeouts so offline classrooms are never blocked.

## 7. Verification
- After changes, run `go vet ./...`, `go test ./...`, `npx tsc --noEmit`, `vite build`, and verify via `scripts/build.ps1`.
- Never claim UI changes work without inspecting rendered output when browser tools are available.
