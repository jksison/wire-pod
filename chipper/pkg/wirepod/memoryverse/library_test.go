package memoryverse

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSeedLibrary_Integrity(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))

	snap := librarySnapshot()
	if len(snap) != 250 {
		t.Errorf("seed library has %d verses, want 250", len(snap))
	}
	ids := map[string]bool{}
	tagCounts := map[string]int{}
	for _, v := range snap {
		if ids[v.ID] {
			t.Errorf("duplicate seed id %s", v.ID)
		}
		ids[v.ID] = true
		if len(v.Tags) == 0 {
			t.Errorf("%s has no tags", v.ID)
		}
		if !v.Readable() {
			t.Errorf("%s must ship with KJV text in the seed", v.ID)
		}
		if _, err := ParseRef(v.Reference); err != nil {
			t.Errorf("seed reference %q invalid: %v", v.Reference, err)
		}
		for _, tag := range v.Tags {
			tagCounts[tag]++
		}
	}
	// every supported category must be represented
	for _, tag := range supportedTags {
		if tagCounts[tag] == 0 {
			t.Errorf("no verses tagged %q", tag)
		}
	}
	// secondary tags were added where appropriate (at least one multi-tag verse)
	multi := 0
	for _, v := range snap {
		if len(v.Tags) > 1 {
			multi++
		}
	}
	if multi == 0 {
		t.Error("expected some verses with secondary tags")
	}
}

func TestLibrary_BootstrapCreatesFile(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	librarySnapshot() // triggers bootstrap
	if _, err := os.Stat(libraryPath()); err != nil {
		t.Errorf("library file should be created on first use: %v", err)
	}
	// reload from disk works
	mu.Lock()
	libLoaded = false
	library = nil
	mu.Unlock()
	snap := librarySnapshot()
	if len(snap) != 250 {
		t.Errorf("reloaded library has %d verses, want 250", len(snap))
	}
}

func TestImport_ValidationAndSummary(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))

	payload := `[
	  {"reference": "Psalm 119:114", "text": "KJV text one"},
	  {"reference": "Romans 8:28", "text": "KJV text two", "tags": ["hope", "comfort"]},
	  {"reference": "John 3:16", "text": ""},
	  {"reference": "Nonexistent 1:1", "text": "x"},
	  {"reference": "Malachi 5:1", "text": "x"},
	  {"reference": "Psalm 119:114", "text": "duplicate reference in batch"},
	  {"reference": "Proverbs 1:7", "text": "no tags and not in library yet"}
	]`
	summary, err := ImportJSON([]byte(payload))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if summary.Imported != 1 {
		t.Errorf("imported = %d, want 1 (Romans 8:28 is new)", summary.Imported)
	}
	if summary.Updated != 2 {
		t.Errorf("updated = %d, want 2 (Psalm 119:114 and Proverbs 1:7 exist in the seed)", summary.Updated)
	}
	if summary.Rejected != 4 {
		t.Errorf("rejected = %d, want 4 (missing text, bad book, bad chapter, dup ref, no tags -> see details)", summary.Rejected)
	}
	// rejections carry reasons
	reasons := map[string]string{}
	for _, r := range summary.Rejections {
		reasons[r.Reference] = r.Reason
	}
	if reasons["John 3:16"] == "" {
		t.Error("missing-text rejection not reported")
	}

	// the seeded verse was updated in place, keeping its seed tag
	snap := librarySnapshot()
	byID := map[string]Verse{}
	for _, v := range snap {
		byID[v.ID] = v
	}
	p := byID["psalm-119-114"]
	if p.Text != "KJV text one" {
		t.Errorf("seeded verse text not updated: %q", p.Text)
	}
	if !p.HasTag("hope") {
		t.Errorf("seeded tag lost on update: %v", p.Tags)
	}
	r := byID["romans-8-28"]
	if r.Text != "KJV text two" || len(r.Tags) != 2 {
		t.Errorf("new verse wrong: %+v", r)
	}
	if len(snap) != 251 {
		t.Errorf("library size = %d, want 251 (250 seeded + 1 new)", len(snap))
	}
}
func TestImport_DuplicateReferenceInBatch(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// The same reference twice in one batch: the second copy is rejected.
	payload := `[
	  {"reference": "Proverbs 31:10", "text": "a", "tags": ["wisdom"]},
	  {"reference": "Proverbs 31:10", "text": "b", "tags": ["wisdom"]}
	]`
	summary, err := ImportJSON([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Imported != 1 || summary.Rejected != 1 {
		t.Errorf("got %+v, want 1 imported / 1 rejected", summary)
	}
}

func TestImport_IDMustMatchVerse(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// An explicit id that is not the canonical id of the reference is
	// rejected, so one verse can never be stored under another's stable ID.
	summary, err := ImportJSON([]byte(`[{"id": "custom-1", "reference": "Psalm 27:14", "text": "x", "tags": ["hope"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Rejected != 1 || summary.Imported != 0 || summary.Updated != 0 {
		t.Errorf("mismatched id must be rejected: %+v", summary)
	}
}

func TestImport_ExplicitMatchingID(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// An explicit id equal to the canonical id is fine (and updates the
	// seeded verse).
	summary, err := ImportJSON([]byte(`[{"id": "psalm-27-14", "reference": "Psalm 27:14", "text": "x", "tags": ["hope"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Updated != 1 || summary.Rejected != 0 {
		t.Errorf("matching explicit id should update: %+v", summary)
	}
}

func TestLibrary_EmptyFileBootstrapsSeed(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// docker/entrypoint.sh pre-creates empty config files; an empty library
	// file must behave like a missing one and seed the starter references.
	if err := os.WriteFile(libraryPath(), []byte(""), 0600); err != nil {
		t.Fatal(err)
	}
	snap := librarySnapshot()
	if len(snap) != 250 {
		t.Errorf("empty library file should bootstrap 250 verses, got %d", len(snap))
	}
}

func TestImport_RejectsNonKJV(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// A top-level translation claim other than KJV refuses the whole import.
	_, err := ImportJSON([]byte(`{"translation": "NKJV", "verses": [{"reference": "John 3:16", "text": "x"}]}`))
	if err == nil {
		t.Error("top-level non-KJV translation must be refused")
	}
	// A per-entry translation claim other than KJV rejects that entry.
	summary, err := ImportJSON([]byte(`[{"reference": "John 3:16", "text": "x", "translation": "NKJV"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Rejected != 1 || summary.Imported != 0 || summary.Updated != 0 {
		t.Errorf("per-entry non-KJV translation must be rejected: %+v", summary)
	}
	// An explicit KJV claim is accepted (and updates the seeded verse, whose
	// tags are kept because the entry carries none).
	summary, err = ImportJSON([]byte(`[{"reference": "John 3:16", "text": "KJV wording", "translation": "KJV"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Updated != 1 || summary.Rejected != 0 {
		t.Errorf("explicit KJV translation should be accepted: %+v", summary)
	}
}

func TestImport_EmptyTagsRejected(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// A brand-new reference with no tags anywhere must be rejected.
	summary, err := ImportJSON([]byte(`[{"reference": "Psalm 34:16", "text": "x"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Rejected != 1 || summary.Imported != 0 {
		t.Errorf("empty-tags entry must be rejected: %+v", summary)
	}
}

func TestImport_AliasReferenceMatchesSeed(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	summary, err := ImportJSON([]byte(`[{"reference": "Psalms 119:114", "text": "alias text"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if summary.Updated != 1 {
		t.Errorf("alias should update the seeded verse, got %+v", summary)
	}
	snap := librarySnapshot()
	for _, v := range snap {
		if v.ID == "psalm-119-114" && v.Text != "alias text" {
			t.Errorf("alias import did not fill seeded verse: %+v", v)
		}
	}
}

func TestImport_MalformedPayload(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	for _, p := range []string{"", "not json", "{}", "[]"} {
		if _, err := ImportJSON([]byte(p)); err == nil {
			t.Errorf("payload %q should error", p)
		}
	}
}

func TestLibraryFileRoundTrip(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	b, err := os.ReadFile(libraryPath())
	if err != nil {
		t.Fatal(err)
	}
	var verses []Verse
	if err := json.Unmarshal(b, &verses); err != nil {
		t.Fatal(err)
	}
	if len(verses) != 4 {
		t.Errorf("library file has %d verses, want 4", len(verses))
	}
}
