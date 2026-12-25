package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"adidas-crawler/internal/models"
)

func WriteJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".observation-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err = errors.Join(enc.Encode(v), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
func Load(path string) ([]models.Product, error) {
	var p []models.Product
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	e = json.Unmarshal(b, &p)
	return p, e
}
