package telegram

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// assetPath ищет файл в assets вверх по дереву от текущего каталога:
// так он находится и из корня репозитория, и из Docker (/app), и из go test.
func assetPath(name string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		path := filepath.Join(dir, "assets", name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("файл assets/%s не найден", name)
		}

		dir = parent
	}
}
