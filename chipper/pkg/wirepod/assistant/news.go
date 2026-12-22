package assistant

import (
	"fmt"
	"strings"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/news"
)

// Spoken news. General headlines come from keyless RSS (CBC + BBC);
// "news about X" goes through the GDELT topic search (self-throttled).

const maxSpokenHeadlines = 4

var newsPhrases = map[string]bool{
	"what's the news":        true,
	"whats the news":         true,
	"tell me the news":       true,
	"read the news":          true,
	"any news":               true,
	"read me the news":       true,
	"read the headlines":     true,
	"read me the headlines":  true,
	"give me the headlines":  true,
	"what are the headlines": true,
}

// truncateTitle keeps spoken headlines to a sane length.
func truncateTitle(s string) string {
	r := []rune(s)
	if len(r) <= 160 {
		return s
	}
	return strings.TrimSpace(string(r[:157])) + "..."
}

func handleNews(t, esn string) bool {
	if newsPhrases[t] {
		headlines := news.FetchTop(maxSpokenHeadlines)
		if len(headlines) == 0 {
			speak(esn, "I can't reach the news right now.")
			return true
		}
		ordinals := []string{"First", "Second", "Third", "Fourth"}
		var b strings.Builder
		b.WriteString("Here's the news. ")
		for i, h := range headlines {
			if i < len(ordinals) {
				fmt.Fprintf(&b, "%s: ", ordinals[i])
			}
			fmt.Fprintf(&b, "%s. From %s. ", truncateTitle(h.Title), h.Source)
		}
		speak(esn, strings.TrimSpace(b.String()))
		return true
	}

	if topic, ok := news.ParseNewsQuery(t); ok {
		logger.Println("news: topic search for " + topic)
		headlines, err := news.SearchGDELT(topic)
		if err != nil || len(headlines) == 0 {
			speak(esn, "I couldn't find any news about "+topic+" right now.")
			return true
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Here's what I found about %s. ", topic)
		for i, h := range headlines {
			if i >= 3 {
				break // topic search: three is plenty aloud
			}
			fmt.Fprintf(&b, "%s. Reported by %s. ", truncateTitle(h.Title), h.Source)
		}
		speak(esn, strings.TrimSpace(b.String()))
		return true
	}
	return false
}
