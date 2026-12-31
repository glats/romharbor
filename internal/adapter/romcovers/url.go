package romcovers

import (
	"net/url"
	"strings"

	"app.ddd/internal/domain/rom/catalog"
)

const thumbnailForbidden = "&*/:`<>?\\|"

func CoverURL(platform catalog.Platform, title string) string {
	if platform.Thumbnails() == "" || title == "" {
		return ""
	}
	return "https://raw.githubusercontent.com/libretro-thumbnails/" +
		thumbnailName(platform.Thumbnails()) +
		"/master/Named_Boxarts/" +
		url.PathEscape(thumbnailTitle(title)) + ".png"
}

func (s *Store) CoverURL(platform catalog.Platform, title string) string {
	return CoverURL(platform, title)
}

func thumbnailTitle(title string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(thumbnailForbidden, r) {
			return '_'
		}
		return r
	}, title)
}

func thumbnailName(set string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || strings.ContainsRune(thumbnailForbidden, r) {
			return '_'
		}
		return r
	}, set)
}
