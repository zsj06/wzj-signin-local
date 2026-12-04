package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// EnsureRuntimeFiles prepares runtime directories and creates default JSON files
// on first run so that a fresh clone works out of the box.
//
// It will not overwrite existing files.
func EnsureRuntimeFiles() error {
	// data/ is where runtime JSON is persisted.
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", overrideDir, err)
	}

	// local/ is the recommended place for untracked config.yml
	_ = os.MkdirAll("local", 0o755)

	// Create default JSON files if missing.
	if err := ensureFile(filepath.Join(overrideDir, overrideFile), []byte(defaultAppConfigJSON)); err != nil {
		return err
	}
	if err := ensureFile(filepath.Join(overrideDir, frontendSettingsFile), []byte(defaultFrontendSettingsJSON)); err != nil {
		return err
	}
	if err := ensureFile(filepath.Join(overrideDir, secretsFile), []byte(defaultSecretsJSON)); err != nil {
		return err
	}
	return nil
}

func ensureFile(path string, content []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	// Best-effort: only create if absent.
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

const defaultAppConfigJSON = `{
  "normal_delay": 20,
  "mail": {
    "enabled": false,
    "host": "",
    "port": 0,
    "username": "",
    "password": "",
    "from": ""
  }
}
`

const defaultFrontendSettingsJSON = `{
  "defaultEmail": "",
  "gpsLabels": []
}
`

const defaultSecretsJSON = `{
  "mailPassword": ""
}
`
