//go:build !windows

package central

import "os"

func steamDir() string { return os.Getenv("STEAM_DIR") }
