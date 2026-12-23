#!/usr/bin/env python3
"""Generate the Memory Verse seed library (references + tags, no verse text).

Parses the starter reference list verbatim and emits
chipper/pkg/wirepod/memoryverse/seed/verses.seed.json.

Verse TEXT is intentionally left empty at generation time: run
 tools/fetch_kjv_text.py afterwards to fill in the King James Version text
(public domain) from the Free Use Bible API. No wording is generated,
paraphrased, or guessed by either script.
"""
import json
import re
import sys
from pathlib import Path

# --- starter list, copied verbatim from the feature request -------------
SECTIONS = """
praise:
Genesis 1:1; Exodus 15:2, 34:6; Deuteronomy 6:4; 1 Chronicles 16:34, 29:11; Nehemiah 9:6; Job 42:2; Psalm 8:1, 19:1, 29:2, 34:1, 46:10, 95:3, 100:5, 103:1, 111:10, 115:1, 118:24, 136:1, 145:3; Isaiah 6:3, 40:28; Revelation 4:11, 5:12.

love:
Deuteronomy 7:9; Psalm 36:7, 63:3, 86:15, 103:8, 136:26; Proverbs 10:12; Song of Songs 8:7; Isaiah 54:10; Jeremiah 31:3; Lamentations 3:22; Matthew 22:37, 22:39; John 3:16, 13:34, 15:12; Romans 5:8, 8:39, 12:10; 1 Corinthians 13:4, 13:13; Galatians 5:22; Ephesians 3:19; 1 John 4:8, 4:19.

hope:
Psalm 27:14, 31:24, 33:18, 42:11, 62:5, 71:5, 119:114, 130:5, 147:11; Proverbs 23:18; Isaiah 40:31; Jeremiah 17:7, 29:11; Lamentations 3:25; Micah 7:7; Romans 5:5, 8:24, 12:12, 15:4, 15:13; 2 Corinthians 4:16; Colossians 1:27; 1 Thessalonians 5:8; Hebrews 6:19; 1 Peter 1:3.

faith:
Genesis 15:6; Psalm 9:10, 20:7, 28:7, 37:5, 56:3, 91:2, 112:7, 118:8; Proverbs 3:5, 3:6; Isaiah 26:4, 43:2; Habakkuk 2:4; Matthew 17:20; Mark 9:23, 11:24; Luke 1:37; John 14:1; Romans 1:17, 10:17; 2 Corinthians 5:7; Ephesians 2:8; Hebrews 11:1, 11:6.

salvation:
Isaiah 53:5; Matthew 1:21, 11:28; Mark 10:45; Luke 19:10; John 1:12, 1:14, 3:17, 10:10, 10:11, 11:25, 14:6; Acts 4:12, 16:31; Romans 3:23, 6:23, 10:9; 2 Corinthians 5:17, 5:21; Galatians 2:20; Ephesians 1:7, 2:9; Philippians 2:10; 1 Timothy 2:5; 1 John 5:11.

prayer:
2 Chronicles 7:14; Psalm 5:3, 18:6, 34:17, 50:15, 55:17, 66:19, 116:1, 145:18; Proverbs 15:29; Jeremiah 33:3; Matthew 6:6, 6:9, 7:7, 18:20, 21:22; Mark 11:25; Luke 11:9; John 14:13, 15:7; Romans 8:26; Philippians 4:6; Colossians 4:2; 1 Thessalonians 5:17; 1 John 5:14.

peace:
Numbers 6:24, 6:26; Psalm 4:8, 23:1, 23:4, 29:11, 34:14, 55:22, 85:8, 119:165; Proverbs 12:20; Isaiah 9:6, 26:3, 41:10, 54:13; Matthew 5:9, 6:34; John 14:27, 16:33; Romans 5:1, 12:18, 15:33; Philippians 4:7; Colossians 3:15; 2 Thessalonians 3:16.

courage:
Exodus 14:14; Deuteronomy 31:6, 31:8; Joshua 1:9; 1 Samuel 17:47; 2 Samuel 22:33; Psalm 18:2, 18:32, 27:1, 31:3, 46:1, 73:26, 121:2, 138:3; Isaiah 12:2, 40:29, 41:13, 43:1; Nahum 1:7; 1 Corinthians 16:13; 2 Corinthians 12:9; Ephesians 6:10; Philippians 4:13; 2 Timothy 1:7; 1 Peter 5:7.

wisdom:
Deuteronomy 6:5; Joshua 1:8; Psalm 1:2, 19:14, 37:4, 119:9, 119:11, 119:105; Proverbs 1:7, 3:7, 4:23, 9:10, 16:3, 16:9, 18:10, 22:6; Ecclesiastes 12:13; Micah 6:8; Matthew 6:33, 7:12; John 14:15; Romans 12:2; James 1:5, 1:22, 4:7.

service:
Psalm 96:3; Isaiah 6:8; Matthew 5:14, 5:16, 25:40, 28:19; Mark 12:31; Luke 6:31; John 13:35, 15:5; Acts 1:8; Romans 12:1, 12:11, 12:21; 1 Corinthians 10:31, 15:58; 2 Corinthians 9:7; Galatians 5:13, 6:9; Ephesians 2:10, 4:32; Colossians 3:17, 3:23; 1 Peter 3:15; 1 John 3:18.
"""

# Conservative secondary tags, only where the overlap is textually obvious
# (e.g. 1 Cor 13:13 names faith, hope and love; Psalm 136's refrain is
# "for his love endureth forever"). Everything else keeps its primary tag.
SECONDARY = {
    ("john", 3, 16): ["salvation"],
    ("romans", 5, 8): ["salvation"],
    ("romans", 5, 5): ["love"],
    ("1 corinthians", 13, 13): ["faith", "hope"],
    ("hebrews", 11, 1): ["hope"],
    ("lamentations", 3, 22): ["faith"],
    ("psalm", 136, 1): ["love"],
    ("psalm", 136, 26): ["love"],
}

REF_RE = re.compile(r"^\s*([1-3]?\s*[A-Za-z]+(?:\s+of\s+[A-Za-z]+)*)\s+(\d+):(\d+)\s*$")


def slugify(book: str) -> str:
    s = book.lower().strip()
    s = re.sub(r"[^a-z0-9 ]", "", s)
    return re.sub(r"\s+", "-", s)


def parse():
    verses = []
    seen = {}
    current_tag = None
    current_book = None
    section_counts = {}
    for raw in SECTIONS.splitlines():
        line = raw.strip()
        if not line:
            continue
        if line.endswith(":") and " " not in line:
            current_tag = line[:-1]
            section_counts[current_tag] = 0
            continue
        assert current_tag, f"reference before any section heading: {line}"
        for group in line.split(";"):
            # a group is "Book C:V" possibly followed by ", C:V" continuations
            parts = [p.strip().rstrip(".") for p in group.split(",")]
            parts = [p for p in parts if p]
            if not parts:
                continue
            m = REF_RE.match(parts[0])
            assert m, f"cannot parse reference: {parts[0]!r}"
            book, ch, v = m.group(1), int(m.group(2)), int(m.group(3))
            current_book = book
            refs = [(book, ch, v)]
            for p in parts[1:]:
                m2 = re.match(r"^(\d+):(\d+)$", p)
                assert m2, f"cannot parse continuation: {p!r}"
                refs.append((current_book, int(m2.group(1)), int(m2.group(2))))
            for book, ch, v in refs:
                book_norm = re.sub(r"\s+", " ", book).strip()
                vid = f"{slugify(book_norm)}-{ch}-{v}"
                assert vid not in seen, f"duplicate reference: {book_norm} {ch}:{v}"
                tags = [current_tag] + SECONDARY.get((slugify(book_norm), ch, v), [])
                seen[vid] = True
                verses.append({
                    "id": vid,
                    "reference": f"{book_norm} {ch}:{v}",
                    "text": "",  # filled by tools/fetch_kjv_text.py (KJV); never guessed
                    "tags": tags,
                })
                section_counts[current_tag] += 1
    return verses, section_counts


def main():
    verses, counts = parse()
    total = len(verses)
    print("per-section counts:", json.dumps(counts))
    print("total references:", total)
    if total != 250:
        print(f"WARNING: expected 250 references, parsed {total}", file=sys.stderr)
    ids = [v["id"] for v in verses]
    assert len(set(ids)) == len(ids), "duplicate ids"
    assert all(v["tags"] for v in verses), "empty tags"
    assert all(v["text"] == "" for v in verses), "text must be empty at generation; run tools/fetch_kjv_text.py next"
    out = Path(__file__).resolve().parent.parent / "chipper" / "pkg" / "wirepod" / "memoryverse" / "seed" / "verses.seed.json"
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(verses, indent=1) + "\n", encoding="utf-8")
    print("wrote", out)
    print("next: python tools/fetch_kjv_text.py  (fills KJV text from bible.helloao.org)")


if __name__ == "__main__":
    main()