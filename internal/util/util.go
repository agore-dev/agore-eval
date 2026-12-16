package util

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func NewID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil { return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano()) }
	return fmt.Sprintf("%s_%s%s", prefix, time.Now().UTC().Format("20060102T150405"), hex.EncodeToString(b)[:8])
}
func WriteFileAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { return err }
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, perm); err != nil { return err }
	return os.Rename(tmp, path)
}
func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil { return err }
	b = append(b, '\n')
	return WriteFileAtomic(path, b, 0o644)
}
