package romsource

import (
	"path"
	"strings"
)

// cartridgeExtensions maps, for each platform, the extensions homebrew authors
// use for its cartridge images to the one its library folder holds. Game Boy
// and Game Boy Color images share one format, and the header tells them apart.
var cartridgeExtensions = map[string]map[string]string{
	"gb":  {".gbc": ".gb", ".cgb": ".gb"},
	"gbc": {".gb": ".gbc", ".cgb": ".gbc"},
	"gba": {".bin": ".gba"},
}

// cartridgeExtension returns the extension a published file is installed under.
func cartridgeExtension(platform, name string) string {
	ext := strings.ToLower(path.Ext(name))
	if installed, ok := cartridgeExtensions[platform][ext]; ok {
		return installed
	}
	return ext
}
