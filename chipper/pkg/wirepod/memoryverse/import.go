package memoryverse

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// KJV corpus import.
//
// The translation is the King James Version (public domain). The seeded
// starter library ships with KJV text for its references, fetched from
// eBible.org's eng-kjv2006 via the Free Use Bible API (bible.helloao.org;
// see tools/fetch_kjv_text.py). Verse text is never generated, paraphrased,
// or substituted; additional or corrected wording may only come from a
// corpus file the operator supplies. Import accepts JSON in either shape:
//
//	[ {"reference": "Psalm 119:114", "text": "...", "tags": ["hope"]}, ... ]
//
// or
//
//	{ "translation": "KJV", "verses": [ ... ] }
//
// Per-entry rules (rejections are reported, never silent):
//   - missing/empty text            -> rejected ("missing verse text")
//   - unknown book, bad chapter or
//     verse range                   -> rejected ("invalid reference ...")
//   - explicit id that does not
//     equal the canonical id of the
//     reference                     -> rejected (keeps IDs stable)
//   - same reference twice in one
//     batch                         -> rejected ("duplicate ...")
//   - no tags resolvable            -> rejected ("empty tags ...")
//     (entry tags, else the existing library entry's tags)
//   - translation declared and it
//     is not KJV                    -> rejected / whole import refused
//
// An entry whose ID (canonical for its reference) matches an existing
// library verse UPDATES it (text replaced, tags unioned), which makes
// re-imports idempotent.

const translationRequired = "KJV"

type ImportEntry struct {
	ID          string   `json:"id"`
	Reference   string   `json:"reference"`
	Text        string   `json:"text"`
	Tags        []string `json:"tags"`
	Translation string   `json:"translation"`
}

type ImportRejection struct {
	Index     int    `json:"index"`
	Reference string `json:"reference,omitempty"`
	ID        string `json:"id,omitempty"`
	Reason    string `json:"reason"`
}

type ImportSummary struct {
	Imported   int               `json:"imported"`
	Updated    int               `json:"updated"`
	Rejected   int               `json:"rejected"`
	Rejections []ImportRejection `json:"rejections"`
}

type importFile struct {
	Translation string        `json:"translation"`
	Verses      []ImportEntry `json:"verses"`
}

// ImportJSON validates and applies a KJV corpus payload. The returned
// error is reserved for payloads that cannot be processed at all (not JSON,
// wrong shape, or a non-KJV translation declared at the top level);
// per-entry problems are collected in the summary instead.
func ImportJSON(raw []byte) (ImportSummary, error) {
	var summary ImportSummary
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return summary, fmt.Errorf("empty import payload")
	}

	var entries []ImportEntry
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return summary, fmt.Errorf("payload is not a JSON array of verses: %w", err)
		}
	} else {
		var f importFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return summary, fmt.Errorf("payload is not a JSON object with a \"verses\" array: %w", err)
		}
		if t := strings.TrimSpace(f.Translation); t != "" && !strings.EqualFold(t, translationRequired) {
			return summary, fmt.Errorf("only %s text is accepted; import declares %q", translationRequired, t)
		}
		entries = f.Verses
	}
	if len(entries) == 0 {
		return summary, fmt.Errorf("no verses in import payload")
	}

	mu.Lock()
	defer mu.Unlock()
	loadLibraryLocked()

	byID := map[string]int{}
	for i, v := range library {
		byID[strings.ToLower(v.ID)] = i
	}

	batchRefs := map[string]bool{}

	for i, e := range entries {
		reject := func(reason string) {
			summary.Rejected++
			summary.Rejections = append(summary.Rejections, ImportRejection{
				Index: i, Reference: strings.TrimSpace(e.Reference), ID: strings.TrimSpace(e.ID), Reason: reason,
			})
		}

		if t := strings.TrimSpace(e.Translation); t != "" && !strings.EqualFold(t, translationRequired) {
			reject(fmt.Sprintf("translation is %q; only %s text is accepted", t, translationRequired))
			continue
		}
		text := strings.TrimSpace(e.Text)
		if text == "" {
			reject("missing verse text")
			continue
		}
		ref, err := ParseRef(e.Reference)
		if err != nil {
			reject(err.Error())
			continue
		}

		// Stable IDs: an explicit id must equal the canonical id of the
		// reference, so a verse can never be stored under another verse's id.
		id := ref.ID()
		if explicit := strings.ToLower(strings.TrimSpace(e.ID)); explicit != "" {
			if !validIDFormat(explicit) {
				reject(fmt.Sprintf("invalid id %q (use letters, numbers, and dashes)", e.ID))
				continue
			}
			if explicit != id {
				reject(fmt.Sprintf("id %q does not match reference %s (canonical id %q)", explicit, ref.String(), id))
				continue
			}
		}
		if batchRefs[id] {
			reject("duplicate reference " + ref.String() + " in import batch")
			continue
		}

		// resolve tags: entry first, then existing library entry
		tags := normalizeTags(e.Tags)
		existing := -1
		if idx, ok := byID[id]; ok {
			existing = idx
		}
		if existing >= 0 && len(tags) == 0 {
			tags = normalizeTags(library[existing].Tags)
		}
		if len(tags) == 0 {
			reject("empty tags: provide at least one tag (or match an existing library verse that has tags)")
			continue
		}

		batchRefs[id] = true

		if existing >= 0 {
			v := &library[existing]
			v.Text = text
			v.Tags = unionTags(v.Tags, tags)
			summary.Updated++
			continue
		}
		library = append(library, Verse{
			ID:        id,
			Reference: ref.String(),
			Text:      text,
			Tags:      tags,
		})
		byID[id] = len(library) - 1
		summary.Imported++
	}

	if summary.Updated > 0 || summary.Imported > 0 {
		if err := saveLibraryLocked(); err != nil {
			return summary, fmt.Errorf("import validated but library could not be saved: %w", err)
		}
	}
	logger.Println(fmt.Sprintf("MemoryVerse: import finished — %d imported, %d updated, %d rejected",
		summary.Imported, summary.Updated, summary.Rejected))
	return summary, nil
}

func validIDFormat(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func normalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func unionTags(existing, added []string) []string {
	out := normalizeTags(existing)
	have := map[string]bool{}
	for _, t := range out {
		have[t] = true
	}
	for _, t := range normalizeTags(added) {
		if !have[t] {
			out = append(out, t)
			have[t] = true
		}
	}
	return out
}
