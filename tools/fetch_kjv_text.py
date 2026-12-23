#!/usr/bin/env python3
"""
Fill the Memory Verse starter seed with King James Version (KJV) text.

The KJV is public domain, so the text ships in this repository. Verse data
comes from the Free Use Bible API (bible.helloao.org), translation id
"eng_kjv" (eBible.org eng-kjv2006): static JSON on a public CDN, no key and
no rate limits. See https://bible.helloao.org/docs/guide/getting-started/
and the agent-facing index at https://bible.helloao.org/llms.txt.

The script never invents wording: it fetches exactly the chapters the seeded
references need, pulls each verse's plain text out of the chapter JSON, and
writes it into the seed entry for that reference. Fetched chapters are cached
under the system temp directory so reruns are offline.

Usage (from the repository root):

    python tools/fetch_kjv_text.py [--seed PATH] [--translation eng_kjv]
"""

import argparse
import json
import os
import re
import sys
import tempfile
import time
import urllib.request

API_BASE = "https://bible.helloao.org/api"
CACHE_DIR = os.path.join(tempfile.gettempdir(), "wire-pod-kjv-cache")
USER_AGENT = "wire-pod-memory-verse-seed-builder/1.0"

# Seed book name -> API book name, for the few references whose names differ.
NAME_ALIASES = {
    "psalm": "Psalms",
    "song of songs": "Song of Solomon",
}


def fetch_json(url: str, retries: int = 3):
    last_err = None
    for attempt in range(retries):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
            with urllib.request.urlopen(req, timeout=30) as resp:
                return json.loads(resp.read().decode("utf-8"))
        except Exception as err:  # noqa: BLE001 - retry any transient failure
            last_err = err
            time.sleep(1.5 * (attempt + 1))
    raise SystemExit(f"failed to fetch {url}: {last_err}")


def load_books(translation: str) -> dict:
    """Map normalized book name -> USFM id, using the API's own book list."""
    os.makedirs(CACHE_DIR, exist_ok=True)
    cache = os.path.join(CACHE_DIR, f"{translation}-books.json")
    if os.path.exists(cache):
        with open(cache, encoding="utf-8") as fh:
            data = json.load(fh)
    else:
        data = fetch_json(f"{API_BASE}/{translation}/books.json")
        with open(cache, "w", encoding="utf-8") as fh:
            json.dump(data, fh)

    books = data if isinstance(data, list) else data.get("books", [])
    by_name = {}
    for book in books:
        by_name[re.sub(r"\s+", " ", book["name"].strip().lower())] = book["id"]
    return by_name


def chapter_verses(translation: str, book_id: str, chapter: int) -> dict:
    """Return {verse_number: text} for one cached chapter fetch."""
    os.makedirs(CACHE_DIR, exist_ok=True)
    cache = os.path.join(CACHE_DIR, f"{translation}-{book_id}-{chapter}.json")
    if os.path.exists(cache):
        with open(cache, encoding="utf-8") as fh:
            data = json.load(fh)
    else:
        data = fetch_json(f"{API_BASE}/{translation}/{book_id}/{chapter}.simple.json")
        with open(cache, "w", encoding="utf-8") as fh:
            json.dump(data, fh)
        time.sleep(0.05)  # be polite to the CDN even though it is unlimited

    content = (data.get("chapter") or {}).get("content") or []
    verses = {}
    for entry in content:
        if isinstance(entry, dict) and entry.get("type") == "verse":
            # Drop editorial paragraph markers (¶) from the KJV source text.
            text = re.sub(r"\s+", " ", entry.get("text", "").replace("¶", " ")).strip()
            if text:
                verses[int(entry["number"])] = text
    return verses


def main() -> int:
    repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--seed",
        default=os.path.join(
            repo_root, "chipper", "pkg", "wirepod", "memoryverse", "seed", "verses.seed.json"
        ),
    )
    parser.add_argument("--translation", default="eng_kjv")
    args = parser.parse_args()

    with open(args.seed, encoding="utf-8") as fh:
        verses = json.load(fh)

    ref_re = re.compile(r"^([1-3]?\s?[A-Za-z ]+?)\s+(\d+):(\d+)$")
    books_by_name = load_books(args.translation)

    chapter_cache = {}
    missing_book_names = set()
    filled = 0
    for entry in verses:
        match = ref_re.match(entry["reference"])
        if not match:
            raise SystemExit(f"unparseable reference: {entry['reference']!r}")
        book_name, chapter, verse = match.group(1).strip(), int(match.group(2)), int(match.group(3))

        lookup = re.sub(r"\s+", " ", book_name.lower())
        api_name = NAME_ALIASES.get(lookup, book_name)
        book_id = books_by_name.get(re.sub(r"\s+", " ", api_name.lower()))
        if book_id is None:
            missing_book_names.add(book_name)
            continue

        key = (book_id, chapter)
        if key not in chapter_cache:
            chapter_cache[key] = chapter_verses(args.translation, book_id, chapter)
        text = chapter_cache[key].get(verse, "")
        if not text:
            raise SystemExit(
                f"API returned no text for {entry['reference']} "
                f"({book_id} {chapter}:{verse})"
            )
        entry["text"] = text
        filled += 1

    if missing_book_names:
        raise SystemExit(f"unmatched book names: {sorted(missing_book_names)}")
    if filled != len(verses):
        raise SystemExit(f"filled {filled} of {len(verses)} verses - refusing to write")

    with open(args.seed, "w", encoding="utf-8") as fh:
        json.dump(verses, fh, ensure_ascii=False, indent=1)
        fh.write("\n")

    print(f"filled {filled}/{len(verses)} verses from {args.translation} "
          f"across {len(chapter_cache)} unique chapters")
    samples = {"Psalm 119:114", "John 3:16", "Philippians 4:13"}
    for entry in verses:
        if entry["reference"] in samples:
            print(f"  {entry['reference']}: {entry['text']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())