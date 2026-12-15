package public

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed build favicon.ico
var Files embed.FS

// HasBuild reports whether a compiled Vite manifest is embedded in the binary.
func HasBuild() bool {
	_, err := fs.Stat(Files, "build/manifest.json")
	return err == nil
}

// ExtractTo writes the embedded public assets into destDir so Laravel's static
// file server and Vite manifest loader can serve them without a repo checkout.
func ExtractTo(destDir string) error {
	return fs.WalkDir(Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." {
			return os.MkdirAll(destDir, 0o755)
		}

		target := filepath.Join(destDir, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}

		data, err := Files.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", path, err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", filepath.Dir(target), err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", target, err)
		}
		return nil
	})
}
