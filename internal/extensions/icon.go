package extensions

import (
	"encoding/base64"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxExtensionIconSize = 256 << 10

// ResolveIcon returns an embedded package icon or a legacy application icon name.
func ResolveIcon(extensionPath string, manifest Manifest) string {
	icon := strings.TrimSpace(manifest.Icon)
	if !isPackageIcon(icon) {
		return icon
	}
	data, err := os.ReadFile(filepath.Join(extensionPath, filepath.FromSlash(icon)))
	if err != nil || len(data) == 0 || len(data) > maxExtensionIconSize {
		return ""
	}
	mimeType := map[string]string{
		".png":  "image/png",
		".svg":  "image/svg+xml",
		".webp": "image/webp",
	}[strings.ToLower(path.Ext(icon))]
	if mimeType == "" {
		return ""
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}
