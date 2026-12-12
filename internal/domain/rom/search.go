package rom

import (
	"path"
	"sort"
	"strings"
)

var accentFolder = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a",
	"ç", "c",
	"è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i",
	"ñ", "n",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o",
	"ù", "u", "ú", "u", "û", "u", "ü", "u",
	"ý", "y", "ÿ", "y",
	"&", " and ",
	"'", "", "’", "", "`", "",
)

var romanNumerals = map[string]string{
	"ii": "2", "iii": "3", "iv": "4", "v": "5", "vi": "6", "vii": "7", "viii": "8", "ix": "9",
}

// SearchWords normalizes text into the words search compares.
func SearchWords(s string) []string {
	s = strings.ToLower(s)
	s = stripKnownExtension(s)
	s = accentFolder.Replace(s)
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return ' '
	}, s)
	words := strings.Fields(s)
	for i, w := range words {
		if digit, ok := romanNumerals[w]; ok {
			words[i] = digit
		}
	}
	return words
}

func stripKnownExtension(s string) string {
	ext := path.Ext(s)
	if ext == "" {
		return s
	}
	for _, known := range [][]string{archiveExtensions, imageExtensions, romExtensions} {
		for _, k := range known {
			if ext == k {
				return strings.TrimSuffix(s, ext)
			}
		}
	}
	return s
}

func dropArticle(words []string) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		if w != "the" {
			out = append(out, w)
		}
	}
	return out
}

func queryWords(text string) []string {
	words := SearchWords(text)
	if kept := dropArticle(words); len(kept) > 0 {
		return kept
	}
	return words
}

func hasPrefixWord(words []string, prefix string) bool {
	for _, w := range words {
		if strings.HasPrefix(w, prefix) {
			return true
		}
	}
	return false
}

func everyPrefixWord(words, queries []string) bool {
	for _, q := range queries {
		if !hasPrefixWord(words, q) {
			return false
		}
	}
	return true
}

func matchWords(titleWords, queries []string) bool {
	if everyPrefixWord(titleWords, queries) {
		return true
	}
	return strings.Contains(strings.Join(titleWords, ""), strings.Join(queries, ""))
}

// MatchesTitle reports whether text matches title.
func MatchesTitle(title, text string) bool {
	queries := queryWords(text)
	if len(queries) == 0 {
		return true
	}
	return matchWords(dropArticle(SearchWords(title)), queries)
}

// FilterByTitle returns the games whose title matches text. An empty text
// keeps every game. The input is not modified.
func FilterByTitle(games []Game, text string) []Game {
	if strings.TrimSpace(text) == "" {
		return games
	}
	queries := queryWords(text)
	if len(queries) == 0 {
		return games
	}
	out := make([]Game, 0, len(games))
	for _, g := range games {
		if matchWords(dropArticle(SearchWords(g.Title)), queries) {
			out = append(out, g)
		}
	}
	return out
}

func relevanceRank(title string, queries []string) int {
	base := dropArticle(SearchWords(baseTitle(title)))
	if strings.Join(base, " ") == strings.Join(queries, " ") {
		return 0
	}
	if len(base) >= len(queries) {
		ordered := true
		for i, q := range queries {
			if !strings.HasPrefix(base[i], q) {
				ordered = false
				break
			}
		}
		if ordered {
			return 1
		}
	}
	if everyPrefixWord(base, queries) {
		return 2
	}
	return 3
}

// RankByRelevance orders games by how closely their title matches text; equal ranks keep their order.
func RankByRelevance(games []Game, text string) {
	queries := queryWords(text)
	if len(queries) == 0 {
		return
	}
	ranks := make(map[string]int, len(games))
	rank := func(g Game) int {
		if r, ok := ranks[g.ID]; ok {
			return r
		}
		r := relevanceRank(g.Title, queries)
		ranks[g.ID] = r
		return r
	}
	sort.SliceStable(games, func(i, j int) bool { return rank(games[i]) < rank(games[j]) })
}

// CollapseMirrors keeps one game per platform and title, recording the other sources in Mirrors.
func CollapseMirrors(games []Game) []Game {
	out := make([]Game, 0, len(games))
	index := make(map[string]int, len(games))
	for _, g := range games {
		key := g.Platform + "\x00" + strings.Join(SearchWords(g.Title), " ")
		at, seen := index[key]
		if !seen {
			g.Mirrors = append([]string(nil), g.Mirrors...)
			index[key] = len(out)
			out = append(out, g)
			continue
		}
		kept := &out[at]
		if g.Source == kept.Source || containsString(kept.Mirrors, g.Source) {
			continue
		}
		kept.Mirrors = append(kept.Mirrors, g.Source)
	}
	for i := range out {
		if len(out[i].Mirrors) == 0 {
			out[i].Mirrors = nil
		}
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
