package memoryverse

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Bible reference handling for the Memory Verse library.
//
// Every library entry carries a stable ID derived from its canonical book
// slug plus chapter and verse ("psalm-119-114"). Aliases ("Psalms",
// "Song of Solomon", "I Samuel") normalize to the same slug so the same
// verse can never enter the library twice under different spellings.

// bookInfo is one canon book: display name and chapter count (used only as
// sanity bounds for imported references).
type bookInfo struct {
	name  string
	maxCh int
}

// maxVerses sanity bound for an imported chapter:verse. The longest chapter
// in the Bible is Psalm 119 with 176 verses, so 200 catches typos without
// rejecting anything real. This is NOT exact per-chapter verse validation.
const maxVerses = 200

var books = map[string]bookInfo{
	"genesis":         {"Genesis", 50},
	"exodus":          {"Exodus", 40},
	"leviticus":       {"Leviticus", 27},
	"numbers":         {"Numbers", 36},
	"deuteronomy":     {"Deuteronomy", 34},
	"joshua":          {"Joshua", 24},
	"judges":          {"Judges", 21},
	"ruth":            {"Ruth", 4},
	"1-samuel":        {"1 Samuel", 31},
	"2-samuel":        {"2 Samuel", 24},
	"1-kings":         {"1 Kings", 22},
	"2-kings":         {"2 Kings", 25},
	"1-chronicles":    {"1 Chronicles", 29},
	"2-chronicles":    {"2 Chronicles", 36},
	"ezra":            {"Ezra", 10},
	"nehemiah":        {"Nehemiah", 13},
	"esther":          {"Esther", 10},
	"job":             {"Job", 42},
	"psalm":           {"Psalm", 150},
	"proverbs":        {"Proverbs", 31},
	"ecclesiastes":    {"Ecclesiastes", 12},
	"song-of-songs":   {"Song of Songs", 8},
	"isaiah":          {"Isaiah", 66},
	"jeremiah":        {"Jeremiah", 52},
	"lamentations":    {"Lamentations", 5},
	"ezekiel":         {"Ezekiel", 48},
	"daniel":          {"Daniel", 12},
	"hosea":           {"Hosea", 14},
	"joel":            {"Joel", 3},
	"amos":            {"Amos", 9},
	"obadiah":         {"Obadiah", 1},
	"jonah":           {"Jonah", 4},
	"micah":           {"Micah", 7},
	"nahum":           {"Nahum", 3},
	"habakkuk":        {"Habakkuk", 3},
	"zephaniah":       {"Zephaniah", 3},
	"haggai":          {"Haggai", 2},
	"zechariah":       {"Zechariah", 14},
	"malachi":         {"Malachi", 4},
	"matthew":         {"Matthew", 28},
	"mark":            {"Mark", 16},
	"luke":            {"Luke", 24},
	"john":            {"John", 21},
	"acts":            {"Acts", 28},
	"romans":          {"Romans", 16},
	"1-corinthians":   {"1 Corinthians", 16},
	"2-corinthians":   {"2 Corinthians", 13},
	"galatians":       {"Galatians", 6},
	"ephesians":       {"Ephesians", 6},
	"philippians":     {"Philippians", 4},
	"colossians":      {"Colossians", 4},
	"1-thessalonians": {"1 Thessalonians", 5},
	"2-thessalonians": {"2 Thessalonians", 3},
	"1-timothy":       {"1 Timothy", 6},
	"2-timothy":       {"2 Timothy", 4},
	"titus":           {"Titus", 3},
	"philemon":        {"Philemon", 1},
	"hebrews":         {"Hebrews", 13},
	"james":           {"James", 5},
	"1-peter":         {"1 Peter", 5},
	"2-peter":         {"2 Peter", 3},
	"1-john":          {"1 John", 5},
	"2-john":          {"2 John", 1},
	"3-john":          {"3 John", 1},
	"jude":            {"Jude", 1},
	"revelation":      {"Revelation", 22},
}

// bookAliases maps common alternate spellings onto canonical slugs.
var bookAliases = map[string]string{
	"psalms":               "psalm",
	"ps":                   "psalm",
	"song-of-solomon":      "song-of-songs",
	"solomons-song":        "song-of-songs",
	"song-of-song":         "song-of-songs",
	"canticles":            "song-of-songs",
	"highest-song":         "song-of-songs",
	"prov":                 "proverbs",
	"eccles":               "ecclesiastes",
	"mt":                   "matthew",
	"matt":                 "matthew",
	"lk":                   "luke",
	"jhn":                  "john",
	"rev":                  "revelation",
	"i-chronicles":         "1-chronicles",
	"ii-chronicles":        "2-chronicles",
	"iii-john":             "3-john",
	"first-samuel":         "1-samuel",
	"second-samuel":        "2-samuel",
	"first-kings":          "1-kings",
	"second-kings":         "2-kings",
	"first-corinthians":    "1-corinthians",
	"second-corinthians":   "2-corinthians",
	"first-thessalonians":  "1-thessalonians",
	"second-thessalonians": "2-thessalonians",
	"first-timothy":        "1-timothy",
	"second-timothy":       "2-timothy",
	"first-peter":          "1-peter",
	"second-peter":         "2-peter",
	"first-john":           "1-john",
	"second-john":          "2-john",
}

var refRe = regexp.MustCompile(`^([1-3]?\.?\s*[A-Za-z][A-Za-z]*(?:\s+(?:of|the)\s+[A-Za-z]+)*|\d)\s+(\d{1,3})\s*:\s*(\d{1,3})$`)

// normalizeBook resolves a book name to its canonical slug. It accepts
// case differences, punctuation, extra whitespace, and the aliases above.
func normalizeBook(name string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, ".", "")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, " ", "-")
	if _, ok := books[s]; ok {
		return s, true
	}
	if canon, ok := bookAliases[s]; ok {
		return canon, true
	}
	// no-space variants ("1john", "2kgs" style compounds)
	if compact := strings.ReplaceAll(s, "-", ""); compact != s {
		if _, ok := books[compact]; ok {
			return compact, true
		}
		if canon, ok := bookAliases[compact]; ok {
			return canon, true
		}
	}
	return "", false
}

// Ref is a parsed Bible reference.
type Ref struct {
	BookSlug string // canonical slug, e.g. "psalm"
	BookName string // display name, e.g. "Psalm"
	Chapter  int
	Verse    int
}

// ParseRef validates and parses a reference like "Psalm 119:114". Unknown
// books, out-of-range chapters, and nonsensical verses are rejected.
func ParseRef(s string) (Ref, error) {
	raw := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	m := refRe.FindStringSubmatch(raw)
	if m == nil {
		return Ref{}, fmt.Errorf("cannot parse reference %q", s)
	}
	slug, ok := normalizeBook(m[1])
	if !ok {
		return Ref{}, fmt.Errorf("unknown book %q in reference %q", m[1], s)
	}
	ch, _ := strconv.Atoi(m[2])
	v, _ := strconv.Atoi(m[3])
	info := books[slug]
	if ch < 1 || ch > info.maxCh {
		return Ref{}, fmt.Errorf("chapter %d is out of range for %s (1-%d)", ch, info.name, info.maxCh)
	}
	if v < 1 || v > maxVerses {
		return Ref{}, fmt.Errorf("verse %d is out of range for %s %d (1-%d)", v, info.name, ch, maxVerses)
	}
	return Ref{BookSlug: slug, BookName: info.name, Chapter: ch, Verse: v}, nil
}

// ID returns the stable library ID for the reference ("psalm-119-114").
func (r Ref) ID() string {
	return fmt.Sprintf("%s-%d-%d", r.BookSlug, r.Chapter, r.Verse)
}

// String renders the canonical display form ("Psalm 119:114").
func (r Ref) String() string {
	return fmt.Sprintf("%s %d:%d", r.BookName, r.Chapter, r.Verse)
}

// Spoken renders the reference the way it should be said aloud
// ("Psalm 119, verse 114") so TTS does not read the colon literally.
func (r Ref) Spoken() string {
	return fmt.Sprintf("%s %d, verse %d", r.BookName, r.Chapter, r.Verse)
}

// spokenReference renders a stored reference string for speech without
// requiring full validation (history snapshots must always be speakable
// even if the library entry was later edited or removed).
func spokenReference(stored string) string {
	raw := strings.Join(strings.Fields(strings.TrimSpace(stored)), " ")
	if r, err := ParseRef(raw); err == nil {
		return r.Spoken()
	}
	return raw
}
