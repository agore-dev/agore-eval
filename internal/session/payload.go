package session

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"github.com/agore-dev/agore-eval/internal/util"
)

type PayloadStore struct { dir string }

func (s *PayloadStore) Put(b []byte) (string, error) {
	sum := sha256.Sum256(b)
	hexSum := hex.EncodeToString(sum[:])
	ref := "sha256:" + hexSum
	if err := os.MkdirAll(s.dir, 0o755); err != nil { return "", err }
	path := filepath.Join(s.dir, hexSum)
	if _, err := os.Stat(path); err == nil { return ref, nil }
	if err := util.WriteFileAtomicOnce(path, b, 0o644); err != nil { return "", err }
	return ref, nil
}
func (s *PayloadStore) Get(ref string) ([]byte, error) {
	hexSum, err := payloadHex(ref)
	if err != nil { return nil, err }
	return os.ReadFile(filepath.Join(s.dir, hexSum))
}
func payloadHex(ref string) (string, error) {
	hexSum := strings.TrimPrefix(ref, "sha256:")
	if len(hexSum) != 64 { return "", fmt.Errorf("session: invalid payload ref %q", ref) }
	for _, c := range hexSum {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') { return "", fmt.Errorf("session: invalid payload ref %q", ref) }
	}
	return hexSum, nil
}
