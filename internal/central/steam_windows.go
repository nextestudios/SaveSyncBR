package central

import (
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
)

func steamDir() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if p, _, e := k.GetStringValue("SteamPath"); e == nil && local(p) {
			return filepath.Clean(p)
		}
	}
	return filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam")
}
