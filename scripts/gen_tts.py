#!/usr/bin/env python3
"""Batch-generate Japanese pronunciation MP3s into dist/data/audio/words/<id>.mp3.

Supports two free, no-API-key engines:
  - edge: Microsoft Edge neural TTS (edge-tts, ja-JP-NanamiNeural / ja-JP-KeitaNeural)
  - gtts: Google Translate public TTS endpoint (tl=ja) as automatic fallback
  - auto (default): probes edge-tts first; if blocked (e.g. 403), switches to gtts.

Examples:
  python scripts/gen_tts.py --range 1412-1471
  python scripts/gen_tts.py --all
  python scripts/gen_tts.py --engine gtts --range 1412-1471
"""

from __future__ import annotations

import argparse
import asyncio
import json
import sys
import urllib.parse
import urllib.request
from pathlib import Path

try:
    import edge_tts
except ImportError:
    edge_tts = None

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_VOCAB = ROOT / "server" / "embedded" / "vocab.json"
OVERRIDE_VOCAB = ROOT / "dist" / "data" / "vocab.json"
DEFAULT_OUT = ROOT / "dist" / "data" / "audio" / "words"


def parse_range(expr: str) -> tuple[int, int]:
    parts = expr.split("-", 1)
    if len(parts) != 2:
        raise argparse.ArgumentTypeError("Range must look like 1412-1471")
    a, b = int(parts[0]), int(parts[1])
    if a > b:
        a, b = b, a
    return a, b


def fetch_gtts_bytes(kana: str) -> bytes:
    url = (
        "https://translate.google.com/translate_tts?ie=UTF-8&tl=ja&client=tw-ob&q="
        + urllib.parse.quote(kana)
    )
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
    with urllib.request.urlopen(req, timeout=12) as resp:
        data = resp.read()
        if resp.status != 200 or len(data) < 400:
            raise RuntimeError(f"HTTP {resp.status}, len={len(data)}")
        return data


async def probe_edge(voice: str, rate: str) -> bool:
    if edge_tts is None:
        return False
    try:
        comm = edge_tts.Communicate(text="あ", voice=voice, rate=rate)
        got = False
        async for chunk in comm.stream():
            if chunk.get("type") == "audio" and chunk.get("data"):
                got = True
                break
        return got
    except Exception:  # noqa: BLE001
        return False


async def synth_one(
    sem: asyncio.Semaphore,
    engine: str,
    entry: dict,
    out_dir: Path,
    voice: str,
    rate: str,
    overwrite: bool,
) -> tuple[int, str]:
    wid = int(entry["id"])
    kana = str(entry.get("kana", "")).strip()
    out_file = out_dir / f"{wid}.mp3"

    if not kana:
        return wid, "skip-empty"
    if out_file.exists() and out_file.stat().st_size > 400 and not overwrite:
        return wid, "skip-exists"

    async with sem:
        last_err: Exception | None = None
        for attempt in range(3):
            try:
                tmp_file = out_dir / f"{wid}.mp3.tmp"
                if engine == "edge":
                    if edge_tts is None:
                        raise RuntimeError("edge-tts is not installed")
                    comm = edge_tts.Communicate(text=kana, voice=voice, rate=rate)
                    await comm.save(str(tmp_file))
                else:
                    data = await asyncio.to_thread(fetch_gtts_bytes, kana)
                    tmp_file.write_bytes(data)

                if not tmp_file.exists() or tmp_file.stat().st_size < 400:
                    raise RuntimeError("Generated audio file is unexpectedly small")
                tmp_file.replace(out_file)
                return wid, "ok"
            except Exception as exc:  # noqa: BLE001
                last_err = exc
                await asyncio.sleep(0.5 * (attempt + 1))
        return wid, f"error: {last_err}"


async def run(args: argparse.Namespace) -> int:
    vocab_path = (
        Path(args.vocab)
        if args.vocab
        else (OVERRIDE_VOCAB if OVERRIDE_VOCAB.exists() else DEFAULT_VOCAB)
    )
    if not vocab_path.exists():
        print(f"ERROR: Vocab file not found: {vocab_path}", file=sys.stderr)
        return 1

    vocab = json.loads(vocab_path.read_text(encoding="utf-8"))
    if args.all:
        targets = [e for e in vocab if not e.get("disabled")]
    else:
        lo, hi = parse_range(args.range)
        targets = [e for e in vocab if lo <= int(e["id"]) <= hi and not e.get("disabled")]

    engine = args.engine
    if engine == "auto":
        print("Probing edge-tts...")
        if await probe_edge(args.voice, args.rate):
            engine = "edge"
            print("Using engine: edge-tts")
        else:
            engine = "gtts"
            print("edge-tts unavailable (likely 403/token mismatch); falling back to gtts (tl=ja)")

    out_dir = Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)
    print(f"Generating {len(targets)} word MP3s -> {out_dir} (engine={engine})")

    sem = asyncio.Semaphore(max(1, args.concurrency))
    results = await asyncio.gather(
        *(synth_one(sem, engine, e, out_dir, args.voice, args.rate, args.overwrite) for e in targets)
    )

    ok = sum(1 for _, st in results if st == "ok")
    skipped = sum(1 for _, st in results if st.startswith("skip"))
    errors = [(wid, st) for wid, st in results if st.startswith("error")]
    print(f"Done: {ok} generated, {skipped} skipped, {len(errors)} failed")
    for wid, st in errors[:10]:
        print(f"  FAILED #{wid}: {st}", file=sys.stderr)
    return 0 if not errors else 2


def main() -> None:
    p = argparse.ArgumentParser(description="Generate offline Japanese word audio MP3s.")
    p.add_argument("--engine", choices=["auto", "edge", "gtts"], default="auto", help="TTS engine")
    p.add_argument("--range", default="1412-1471", help="Inclusive ID range, e.g. 1412-1471")
    p.add_argument("--all", action="store_true", help="Generate audio for all enabled words")
    p.add_argument("--voice", default="ja-JP-NanamiNeural", help="edge-tts Japanese voice")
    p.add_argument("--rate", default="-10%", help="edge-tts speech rate offset, e.g. -10%%")
    p.add_argument("--concurrency", type=int, default=4, help="Max concurrent requests")
    p.add_argument("--vocab", default="", help="Optional custom vocab JSON path")
    p.add_argument("--out", default=str(DEFAULT_OUT), help="Output directory for <id>.mp3 files")
    p.add_argument("--overwrite", action="store_true", help="Regenerate existing MP3 files")
    args = p.parse_args()
    raise SystemExit(asyncio.run(run(args)))


if __name__ == "__main__":
    main()
