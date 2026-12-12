package rom

import "sort"

// SortByTitle orders games by title, keeping games with equal titles in their
// current order.
func SortByTitle(games []Game) {
	sort.SliceStable(games, func(i, j int) bool { return games[i].Title < games[j].Title })
}

// MergeGames joins lists in the order given. When several games share an ID the
// first one wins, so the order of the lists is the priority of their sources.
func MergeGames(lists ...[]Game) []Game {
	var out []Game
	seen := map[string]bool{}
	for _, list := range lists {
		for _, g := range list {
			if seen[g.ID] {
				continue
			}
			seen[g.ID] = true
			out = append(out, g)
		}
	}
	return out
}
