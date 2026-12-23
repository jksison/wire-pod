# Memory Verse

Voice feature: say **"memory verse"** and Vector reads a locally stored KJV
(King James Version) Bible verse that has not already been read today —
optionally by category — and can recall the verses it read on a recent date.

Everything is local: no network access is required at selection or playback
time.

## How it works

- **Library** (`verseLibrary.json`): reference + KJV text + tags + stable ID
  per verse. Seeded on first run with 250 starter references across ten
  categories (praise, love, hope, faith, salvation, prayer, peace, courage,
  wisdom, service), **each with its KJV text already filled in**. The KJV is
  public domain; the seed text was fetched verbatim from eBible.org's
  eng-kjv2006 via the Free Use Bible API (bible.helloao.org — see
  `tools/fetch_kjv_text.py` for the reproducible fetch). Verse wording is
  never generated, paraphrased, or substituted; additional or corrected text
  enters the library only through corpus import (below). If a library ever
  ends up without text (e.g. a hand-edited file), asking for a verse gets a
  spoken hint that the text has not been imported yet.
- **History** (`verseHistory.json`): one record per successful reading —
  verse ID plus a snapshot of the reference and text at read time (so recall
  stays accurate even if library entries are edited later), timestamp, and
  local calendar day. Only today plus the previous 59 local days are kept;
  older records are purged automatically on load and after every write. The
  library file is never touched by purging.
- **Selection**: eligible verses (has text, matches the optional category,
  not read today, not reserved) are shuffled and one is picked — no
  "first row" bias. A short-lived **reservation** (2 minutes) prevents two
  near-simultaneous requests from getting the same verse; failed speech
  releases the reservation and records nothing.
- **Speech semantics**: wire-pod's `KGSim` speech path returns an error only
  when the robot connection cannot be established; once dispatched, the
  utterance is *queued* and `KGSim` returns immediately. A verse is recorded
  as read when its speech was successfully **queued** — playback completion
  is not observable from this side (mid-stream `SayText` failures are logged
  by the TTS layer, not here). This matches how reminders and the assistant
  treat speech.

## Voice commands

| Say | What happens |
| --- | --- |
| "Memory verse" | Reads a random verse not read today |
| "Memory verse about hope" | Random verse tagged *hope* not read today |
| "Give me a love memory verse" | Same, category before the noun |
| "What memory verse did you read today?" | Count + references for today |
| "What memory verses did you read yesterday?" | Count + references for yesterday |
| "What memory verses did you read on December 20?" | Most recent Dec 20 (this year if not in the future) |
| "Read the memory verses from yesterday" | Full text of that day's readings, in order |
| "Read them" / "Read the full text" | Follow-up after a recall: full text |

- Categories recognized: praise, love, hope, faith, salvation, prayer,
  peace, courage, wisdom, service (plurals like "prayers" tolerated). An
  unknown category ("about bananas") gets a spoken list of what is supported
  instead of silently ignoring the request.
- Dates without a year resolve to the most recent occurrence that is not in
  the future; if that falls outside the 60-day window, Vector says so.
  Invalid dates ("February 30") and bare years ("December 2025") get helpful
  corrections.
- Every phrase must contain "memory verse"/"memory verses", so the feature
  cannot collide with wire-pod intents, the assistant's "remember that …"
  LLM-facts commands, or reminders. Routing order in `ProcessTextAll`:
  reminders → memory verse → assistant → plugins/custom/builtin.

## KJV corpus import

The seed ships with text for all 250 starter references, so the feature works
out of the box. Import is for **adding** verses or **correcting** existing
ones. **Do not** paste verse wording from another translation — the importer
rejects entries that declare a non-KJV translation, and the feature is KJV-only
by design.

### Format

JSON, either a bare array or an object wrapper:

```json
[
  { "reference": "Psalm 119:114", "text": "Thou art my hiding place and my shield: I hope in thy word." },
  { "reference": "Romans 8:28", "text": "…", "tags": ["hope", "comfort"] }
]
```

or

```json
{ "translation": "KJV", "verses": [ … ] }
```

Fields per entry:

| Field | Required | Notes |
| --- | --- | --- |
| `reference` | yes | e.g. `"Psalm 119:114"`. Book aliases accepted (Psalms, Song of Solomon, I Samuel, …). Validated against the 66-book canon with chapter/verse sanity bounds. |
| `text` | yes | KJV wording. Empty → rejected. |
| `tags` | no | Lowercased, deduped. If omitted, the existing library entry's tags are kept; if there is nothing to keep, the entry is rejected ("empty tags"). |
| `id` | no | Must equal the canonical ID (`book-chapter-verse`, e.g. `psalm-119-114`) or be omitted. Mismatched IDs are rejected so stable IDs stay stable. |
| `translation` | no | If present, must be `KJV`. A non-KJV value at the top level refuses the whole import; per entry it rejects that entry. |

If a corpus file is keyed differently (book/chapter/verse objects), convert
it to this shape first — the import never guesses wording, only structure.

### Importing

The import endpoint lives on the existing config web API (port 8080 in both
Docker and native deployments, behind the same guard as the other `/api/`
endpoints):

```bash
curl -X POST -H "Content-Type: application/json" \
     --data-binary @kjv-verses.json \
     http://localhost:8080/api/import_memory_verses
```

The response is a JSON summary:

```json
{ "imported": 12, "updated": 238, "rejected": 3,
  "rejections": [ { "index": 7, "reference": "John 3:16", "reason": "missing verse text" } ] }
```

- **Imported** — new verses added to the library.
- **Updated** — existing library entries (the 250 seeded references match by
  canonical ID, so `Psalms …`/`Psalm …` spellings all resolve) whose text was
  replaced; tags are unioned, never dropped. Re-importing the same file is
  idempotent.
- **Rejected** — missing text, invalid reference, mismatched/explicit-bad ID,
  duplicate reference within the batch, empty tags, non-KJV translation.
  Each rejection carries an index and reason; nothing is applied silently.

The same summary is written to the server log (`MemoryVerse: import
finished — N imported, N updated, N rejected`). There is no CLI binary for
import: wire-pod has no standalone tool binary pattern, and the HTTP
endpoint works in every deployment shape (Docker, native, Android packaged
builds) without a Go toolchain at runtime.

## Configuration

| Setting | Where | Default |
| --- | --- | --- |
| Library path | `vars.VerseLibraryPath` → `chipper/verseLibrary.json`; env `VERSE_LIBRARY_PATH` | `./verseLibrary.json` (user config dir when packaged) |
| History path | `vars.VerseHistoryPath` → `chipper/verseHistory.json`; env `VERSE_HISTORY_PATH` | `./verseHistory.json` |
| Timezone | `apiConfig.json` → `memory_verse.timezone`; env `VERSE_TIMEZONE` (env wins) | `America/Toronto` |

The timezone drives "today"/"yesterday", spoken dates, and the 60-day
retention window. An invalid value is logged and falls back to the default.
Example `apiConfig.json` fragment:

```json
{ "memory_verse": { "timezone": "America/Toronto" } }
```

Note this is independent of the container's `TZ` (which drives alarms and OS
clock); set both if they should agree.

## Backup considerations

Both JSON files are small, human-readable, and safe to back up / restore
while wire-pod is stopped:

- Docker: they live in the `wire-pod-data` volume
  (`/data/chipper/verseLibrary.json`, `/data/chipper/verseHistory.json`) —
  `docker/entrypoint.sh` symlinks them there so they survive rebuilds.
  Back up with `docker run --rm -v wire-pod_wire-pod-data:/data -v "$PWD":/backup alpine tar cz /backup/verses.tgz -C /data chipper`.
- Native/packaged: copy the two files from the chipper working directory (or
  the user config dir for packaged builds).

History is disposable by design (it only affects recall); the library is the
precious file — back it up after any corpus import or manual edit.

## Adding verses or tags

- **Add a verse**: import a one-entry JSON file with a reference *not* in the
  library and at least one tag. It gets a canonical ID automatically.
- **Add a tag to an existing verse**: edit `verseLibrary.json` directly (add
  the tag to that entry's `tags`) while wire-pod is stopped, or re-import the
  verse with `tags` set (tags are unioned on update).
- **Change categories**: tags are free-form; the ten seeded primaries are
  what the voice parser recognizes. Adding a new *spoken* category requires a
  code change (`supportedTags` in `chipper/pkg/wirepod/memoryverse/intents.go`),
  by design — unknown words get a helpful "I don't know that category" reply
  rather than silent mismatches.
- **Regenerate the starter seed**: `python3 tools/gen_verse_seed.py` rewrites
  `chipper/pkg/wirepod/memoryverse/seed/verses.seed.json` (250 references,
  conservative secondary tags, empty text), then run
  `python3 tools/fetch_kjv_text.py` to fill in the KJV text from
  bible.helloao.org (chapters are cached under the system temp directory, so
  reruns are offline). The embedded seed only applies when the library file
  is missing/empty; it never overwrites an existing library.

## Tests

```bash
# from the repo root (or inside the builder image):
go test ./pkg/wirepod/memoryverse/          # feature suite
go test -race ./pkg/wirepod/memoryverse/    # concurrency-sensitive
```

Covered: plain/categorized requests, no same-day repeats, category
exhaustion, concurrent requests (32 goroutines, distinct reservations),
failed speech releasing reservations and recording nothing, reservation
expiry, timezone boundaries (Toronto vs UTC day keys), date parsing
(today/yesterday/month-day/yearless resolution/invalid/outside-retention),
recall order, 60-day retention purging without touching the library, import
validation and summaries, and end-to-end `HandleText` flows including the
"read them" follow-up and non-hijacking of other commands.

## Known limitations

- "Read" means *speech queued*, not playback confirmed (see above).
- Reservation/selection locking is an in-process mutex — correct for
  wire-pod's single-process design, not for multiple concurrent servers on
  one file.
- The "read them" follow-up lives in memory only; after a restart, ask for
  the date explicitly ("read the memory verses from yesterday").
- Spoken day numbers must be digits (optionally ordinals: "20th"); word
  numbers ("the twentieth of December") are not parsed.
- Recall lists up to 8 references, then "and N more" — full text is always
  available via the follow-up or the read-aloud form.
- A user-defined custom intent whose utterances contain "memory verse" will
  be shadowed by this feature (it routes before custom intents).