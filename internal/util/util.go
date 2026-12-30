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

// WriteFileAtomic writes b to path via a temporary file and rename. Any rename
// failure is returned to the caller; use WriteFileAtomicOnce for CAS-style
// write-once destinations that tolerate a pre-existing file.
func WriteFileAtomic(path string, b []byte, perm os.FileMode) error {
	return writeFileAtomic(path, b, perm, false)
}

// WriteFileAtomicOnce behaves like WriteFileAtomic but treats an already
// existing destination as success. It is intended for content-addressed,
// write-once stores where concurrent writers may race on the same path.
func WriteFileAtomicOnce(path string, b []byte, perm os.FileMode) error {
	return writeFileAtomic(path, b, perm, true)
}

func writeFileAtomic(path string, b []byte, perm os.FileMode, tolerateExisting bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil { return err }
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil { return err }
	tmp := f.Name()
	cleanup := func() { _ = os.Remove(tmp) }
	if _, err := f.Write(b); err != nil { _ = f.Close(); cleanup(); return err }
	if err := f.Chmod(perm); err != nil { _ = f.Close(); cleanup(); return err }
	if err := f.Close(); err != nil { cleanup(); return err }
	if err := os.Rename(tmp, path); err != nil {
		cleanup()
		if tolerateExisting {
			if _, statErr := os.Lstat(path); statErr == nil { return nil }
		}
		return err
	}
	return nil
}
func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil { return err }
	b = append(b, '\n')
	return WriteFileAtomic(path, b, 0o644)
}
