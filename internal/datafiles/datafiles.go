package datafiles

import (
	"os"
	"path/filepath"
)

// OptionalDataFiles returns the device dylib paths that may be present in the
// package root. They are optional: the shell/plist path works alone.
func OptionalDataFiles(root string) []string {
	candidates := []string{
		"Library/MobileSubstrate/DynamicLibraries/TetherRev.dylib",
		"Library/MobileSubstrate/DynamicLibraries/TetherRevUI.dylib",
	}
	var out []string
	for _, c := range candidates {
		p := filepath.Join(root, c)
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}
