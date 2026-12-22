package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
)

// Replace writes a complete file before replacing the destination on the same filesystem.
func Replace(filename string, data []byte, mode os.FileMode) (resultErr error) {
	directory := filepath.Dir(filename)
	temporary, err := os.CreateTemp(directory, ".lazycat-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %q: %w", filename, err)
	}
	temporaryName := temporary.Name()
	defer func() {
		if resultErr != nil {
			_ = os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("set temporary file mode for %q: %w", filename, err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write temporary file for %q: %w", filename, err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync temporary file for %q: %w", filename, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary file for %q: %w", filename, err)
	}
	if err := os.Rename(temporaryName, filename); err != nil {
		return fmt.Errorf("replace file %q: %w", filename, err)
	}
	return nil
}
