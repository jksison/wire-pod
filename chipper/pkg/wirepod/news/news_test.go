package news

import "testing"

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <title>News</title>
  <item><title>First headline &amp; more</title><link>https://a/1</link></item>
  <item><title><![CDATA[Second <b>headline</b>]]></title><link>https://a/2</link></item>
  <item><title>Third headline</title><link>https://a/3</link></item>
  <item><title></title><link>https://a/4</link></item>
</channel></rss>`

func TestParseRSS(t *testing.T) {
	got, err := ParseRSS([]byte(sampleRSS), "Test Feed")
	if err != nil {
		t.Fatalf("ParseRSS: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 headlines (empty title skipped), got %d: %+v", len(got), got)
	}
	if got[0].Title != "First headline & more" {
		t.Errorf("entity not decoded: %q", got[0].Title)
	}
	if got[1].Title != "Second <b>headline</b>" {
		t.Errorf("CDATA not handled: %q", got[1].Title)
	}
	for _, h := range got {
		if h.Source != "Test Feed" {
			t.Errorf("source not set: %+v", h)
		}
	}
}

func TestParseRSSGarbage(t *testing.T) {
	if _, err := ParseRSS([]byte("not xml at all <<<"), "x"); err == nil {
		t.Error("expected error on garbage input")
	}
}

func TestSelectHeadlines(t *testing.T) {
	feeds := [][]Headline{
		{{Title: "a1", Source: "A"}, {Title: "a2", Source: "A"}, {Title: "a3", Source: "A"}},
		{{Title: "b1", Source: "B"}, {Title: "b2", Source: "B"}},
	}
	got := SelectHeadlines(feeds, 4)
	if len(got) != 4 {
		t.Fatalf("want 4, got %d: %+v", len(got), got)
	}
	// round-robin: alternate sources so a single outlet doesn't dominate
	wantOrder := []string{"a1", "b1", "a2", "b2"}
	for i, w := range wantOrder {
		if got[i].Title != w {
			t.Errorf("position %d = %q, want %q", i, got[i].Title, w)
		}
	}
	// max larger than supply
	if got := SelectHeadlines(feeds, 99); len(got) != 5 {
		t.Errorf("want all 5, got %d", len(got))
	}
	// empty feeds
	if got := SelectHeadlines(nil, 3); len(got) != 0 {
		t.Errorf("want 0 from nil feeds, got %d", len(got))
	}
}

const sampleGDELT = `{"articles":[
  {"title":"Global story one","domain":"example.com","language":"eng"},
  {"title":"Another report","domain":"news.test","language":"eng"}
]}`

func TestParseGDELT(t *testing.T) {
	got, err := ParseGDELT([]byte(sampleGDELT))
	if err != nil {
		t.Fatalf("ParseGDELT: %v", err)
	}
	if len(got) != 2 || got[0].Title != "Global story one" || got[0].Source != "example.com" {
		t.Errorf("unexpected parse: %+v", got)
	}
}

func TestParseNewsQuery(t *testing.T) {
	cases := []struct {
		in    string
		topic string
		ok    bool
	}{
		{"what's the news about ukraine", "ukraine", true},
		{"whats the news about AI", "ai", true},
		{"any news about the election", "the election", true},
		{"news about space", "space", true},
		{"what's the news", "", false},
		{"read me the headlines", "", false},
		{"news about", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		topic, ok := ParseNewsQuery(c.in)
		if ok != c.ok || topic != c.topic {
			t.Errorf("ParseNewsQuery(%q) = (%q, %v), want (%q, %v)", c.in, topic, ok, c.topic, c.ok)
		}
	}
}