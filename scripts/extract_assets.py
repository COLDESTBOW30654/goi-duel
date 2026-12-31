#!/usr/bin/env python3
"""Extract vocabulary bank and embedded audio assets from legacy single-file HTML.

Applies exact, verified OCR fixes without touching valid katakana words such as
#1446 ノート and #1596 ピアノ. Marks exact duplicate rows disabled=True while
keeping IDs 1..1999 stable.
"""

from __future__ import annotations

import base64
import hashlib
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LEGACY_HTML = ROOT / "private_assets" / "legacy" / "日语单词背诵对战.html"
OUT_VOCAB = ROOT / "server" / "embedded" / "vocab.json"
OUT_BGM = ROOT / "private_assets" / "audio" / "bgm"
OUT_HOK_SFX = ROOT / "private_assets" / "audio" / "sfx" / "hok"

# Exact verified OCR fixes: id -> partial field updates
OCR_FIXES: dict[int, dict[str, object]] = {
    8: {"word": "会う・遭う", "note": "OCR校订：ノ→・"},
    38: {"word": "暖かい・温かい", "note": "OCR校订：かいノ明かい→暖かい・温かい"},
    174: {"kana": "うたがう", "note": "OCR校订：うたが3う→うたがう"},
    342: {"word": "書く・描く", "note": "OCR校订：書くプノ描く→書く・描く"},
    368: {"word": "固い・硬い", "note": "OCR校订：固いノ/硬い→固い・硬い"},
    415: {"word": "代わる・替わる", "note": "OCR校订：わるノノ替わる→代わる・替わる"},
    682: {"word": "混む・込む", "note": "OCR校订：昆むノ/込む→混む・込む"},
    719: {"kana": "さいふ", "note": "OCR校订：さいゞふ、→さいふ"},
    789: {"kana": "したがう", "note": "OCR校订：したが3う→したがう"},
    928: {"kana": "じょうず", "pos": "名词/な形容词", "note": "OCR校订：じょう3→じょうず"},
    1032: {"kana": "せんしゅう", "pos": "名词", "note": "OCR校订：せんしゅ3う/动词→せんしゅう/名词"},
    1062: {"word": "そば・蕎麦", "note": "整理写法（合并 #1063）"},
    1063: {"disabled": True, "note": "重复条目：与 #1062 重复"},
    1068: {"word": "そろう", "kana": "そろう", "note": "OCR校订：そろ3う→そろう"},
    1176: {"word": "地方", "kana": "ちほう", "note": "OCR校订：地カ/ちはう2→地方/ちほう"},
    1316: {"word": "飛ぶ・跳ぶ", "note": "OCR校订：飛ぶノン跳ぶ→飛ぶ・跳ぶ"},
    1326: {"word": "取る・撮る", "note": "OCR校订：取るノ撮る→取る・撮る"},
    1350: {"word": "中・仲", "note": "OCR校订：中ノ促→中・仲"},
    1358: {"word": "泣く・鳴く", "note": "OCR校订：立くプノ/鳴く→泣く・鳴く"},
    1384: {"zh": "响；鸣叫", "note": "OCR校订：原释义误抄自 #1383 なる"},
    1472: {"kana": "はこぶ", "note": "OCR校订：はこざぶ→はこぶ"},
    1474: {"word": "橋", "note": "OCR校订：栓→橋"},
    1510: {"word": "早い・速い", "note": "OCR校订：早い/ノ速い→早い・速い"},
    1529: {"word": "バス", "kana": "バス", "note": "OCR校订：ノヽズ/ノバズ→バス"},
    1608: {"kana": "ふくむ", "note": "OCR校订：ふくおむ→ふくむ"},
    1677: {"word": "外・他", "note": "OCR校订：外ノ他→外・他"},
    1688: {"kana": "ほどう", "note": "OCR校订：ほど3う→ほどう"},
    1712: {"word": "孫", "kana": "まご", "note": "OCR校订：必/EE→孫/まご"},
    1851: {"disabled": True, "note": "重复条目：与 #1850 重复"},
    1883: {"word": "有料", "kana": "ゆうりょう", "pos": "名词", "note": "OCR校订：有笠/ゆのリリ2よょう/动词→有料/ゆうりょう/名词"},
    1958: {"word": "零", "note": "OCR校订：究→零"},
}

SFX_KEY_TO_SLOT = {
    "firstblood": "combo1",
    "onekill": "combo2",
    "twokill": "combo3",
    "threekill": "combo4",
    "fourkill": "combo5",
    "fivekill": "combo6",
}


def decode_data_uri(uri: str) -> tuple[str, bytes]:
    m = re.match(r"^data:audio/([a-zA-Z0-9+.-]+);base64,(.+)$", uri)
    if not m:
        raise ValueError(f"Invalid audio data URI prefix: {uri[:60]}")
    mime_sub, b64 = m.group(1).lower(), m.group(2)
    ext = {"mp4": ".m4a", "x-m4a": ".m4a", "mpeg": ".mp3", "mp3": ".mp3", "wav": ".wav", "ogg": ".ogg"}.get(
        mime_sub, f".{mime_sub}"
    )
    return ext, base64.b64decode(b64)


def main() -> None:
    if not LEGACY_HTML.exists():
        print(f"ERROR: Missing legacy HTML: {LEGACY_HTML}", file=sys.stderr)
        sys.exit(1)

    html = LEGACY_HTML.read_text(encoding="utf-8")

    # 1. Extract WORDS
    wm = re.search(r"^const WORDS = (\[.*\]);\s*$", html, flags=re.MULTILINE)
    if not wm:
        raise RuntimeError("Could not locate const WORDS in legacy HTML")
    raw_words = json.loads(wm.group(1))
    if len(raw_words) != 1999:
        raise RuntimeError(f"Expected 1999 words, got {len(raw_words)}")

    vocab: list[dict[str, object]] = []
    for row in raw_words:
        wid, word, kana, pos, zh, level = row
        entry: dict[str, object] = {
            "id": int(wid),
            "word": str(word).strip(),
            "kana": str(kana).strip(),
            "pos": str(pos).strip(),
            "zh": str(zh).strip(),
            "level": str(level).strip(),
            "disabled": False,
            "note": "",
        }
        if entry["id"] in OCR_FIXES:
            entry.update(OCR_FIXES[entry["id"]])
        vocab.append(entry)

    # Sanity checks
    ids = [int(e["id"]) for e in vocab]
    assert ids == list(range(1, 2000)), "IDs must be contiguous 1..1999"
    assert next(e for e in vocab if e["id"] == 1446)["word"] == "ノート", "#1446 ノート must stay intact"
    assert next(e for e in vocab if e["id"] == 1596)["word"] == "ピアノ", "#1596 ピアノ must stay intact"

    bad_kana = [
        e for e in vocab
        if not re.match(r"^[ぁ-んァ-ヶー・/、（）() ]+$", str(e["kana"]))
    ]
    if bad_kana:
        print(f"WARNING: Remaining unexpected kana entries: {len(bad_kana)}")
        for e in bad_kana:
            print(f"  #{e['id']} {e['word']} [{e['kana']}]")

    OUT_VOCAB.parent.mkdir(parents=True, exist_ok=True)
    vocab_bytes = (json.dumps(vocab, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
    OUT_VOCAB.write_bytes(vocab_bytes)
    vocab_sha = hashlib.sha256(vocab_bytes).hexdigest()
    fixed_count = sum(1 for e in vocab if e["note"])
    disabled_count = sum(1 for e in vocab if e["disabled"])
    print(f"Wrote {OUT_VOCAB.relative_to(ROOT)} ({len(vocab)} entries, {fixed_count} annotated, {disabled_count} disabled, sha256={vocab_sha[:16]}...)")

    # 2. Extract BGM tracks
    OUT_BGM.mkdir(parents=True, exist_ok=True)
    for var_name, out_stem in [("BGM2_SRC", "bgm_gurenge"), ("BGM_SRC", "bgm_classic")]:
        bm = re.search(rf'^const {var_name} = "(data:audio/[^"]+)";\s*$', html, flags=re.MULTILINE)
        if not bm:
            raise RuntimeError(f"Could not locate {var_name}")
        ext, data = decode_data_uri(bm.group(1))
        out_path = OUT_BGM / f"{out_stem}{ext}"
        out_path.write_bytes(data)
        print(f"Wrote {out_path.relative_to(ROOT)} ({len(data):,} bytes)")

    # 3. Extract built-in Honor of Kings SFX
    OUT_HOK_SFX.mkdir(parents=True, exist_ok=True)
    for legacy_key, slot in SFX_KEY_TO_SLOT.items():
        sm = re.search(rf'^\s*{legacy_key}:"(data:audio/[^"]+)",?\s*$', html, flags=re.MULTILINE)
        if not sm:
            raise RuntimeError(f"Could not locate SFX key {legacy_key}")
        ext, data = decode_data_uri(sm.group(1))
        out_path = OUT_HOK_SFX / f"{slot}{ext}"
        out_path.write_bytes(data)
        print(f"Wrote {out_path.relative_to(ROOT)} ({len(data):,} bytes)")

    print("SHA256_VOCAB=" + vocab_sha)


if __name__ == "__main__":
    main()
