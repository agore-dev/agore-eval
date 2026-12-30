package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/util"
)

type LocalStore struct {
	root string
}

func DefaultDir() string {
	if v := strings.TrimSpace(os.Getenv("AGORE_EVAL_CACHE_DIR")); v != "" {
		return v
	}
	dir, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "agore-eval", "cache", "v1")
}

func ResolveDir(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	return DefaultDir()
}

func NewLocalStore(dir string) *LocalStore { return &LocalStore{root: ResolveDir(dir)} }
func (s *LocalStore) Root() string         { return s.root }
func (s *LocalStore) Dir() string          { return s.root }

func validateHash(hash string) error {
	if len(hash) != 64 {
		return ErrMiss
	}
	for _, c := range hash {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ErrMiss
		}
	}
	return nil
}

func (s *LocalStore) blobPath(hash string) string {
	return filepath.Join(s.root, "objects", "sha256", hash[:2], hash[2:])
}

func (s *LocalStore) BlobPath(hash string) (string, bool) {
	if validateHash(hash) != nil {
		return "", false
	}
	path := s.blobPath(hash)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return path, true
	}
	return "", false
}

func (s *LocalStore) HasBlob(hash string) (bool, error) {
	if validateHash(hash) != nil {
		return false, nil
	}
	info, err := os.Stat(s.blobPath(hash))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return !info.IsDir(), nil
}

func (s *LocalStore) GetBlob(hash string) ([]byte, error) {
	if validateHash(hash) != nil {
		return nil, ErrMiss
	}
	b, err := os.ReadFile(s.blobPath(hash))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMiss
		}
		return nil, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != hash {
		return nil, ErrMiss
	}
	return b, nil
}

func (s *LocalStore) PutBlob(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	path := s.blobPath(hash)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return hash, nil
	}
	if err := util.WriteFileAtomic(path, data, 0o644); err != nil {
		return "", err
	}
	return hash, nil
}

func validKind(kind string) bool { return kind == KindRollout || kind == KindScore }

func (s *LocalStore) entryPath(kind, key string) (string, error) {
	if !validKind(kind) || validateHash(key) != nil {
		return "", ErrMiss
	}
	return filepath.Join(s.root, kind, key[:2], key+".json"), nil
}

func (s *LocalStore) GetEntry(kind, key string) ([]byte, error) {
	path, err := s.entryPath(kind, key)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMiss
		}
		return nil, err
	}
	return b, nil
}

func (s *LocalStore) PutEntry(kind, key string, data []byte) error {
	path, err := s.entryPath(kind, key)
	if err != nil {
		return err
	}
	return util.WriteFileAtomic(path, data, 0o644)
}

func (s *LocalStore) EntryModTime(kind, key string) (time.Time, error) {
	path, err := s.entryPath(kind, key)
	if err != nil {
		return time.Time{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return time.Time{}, ErrMiss
		}
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

func (s *LocalStore) TouchEntry(kind, key string) error {
	path, err := s.entryPath(kind, key)
	if err != nil {
		return err
	}
	now := time.Now()
	return os.Chtimes(path, now, now)
}

type scannedEntry struct {
	kind    string
	key     string
	path    string
	modTime time.Time
	size    int64
	blobs   []string
	valid   bool
}

type scannedObject struct {
	hash string
	path string
	size int64
}

func scanEntries(root string) []scannedEntry {
	var out []scannedEntry
	for _, kind := range []string{KindRollout, KindScore} {
		dir := filepath.Join(root, kind)
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), ".json")
			if validateHash(name) != nil {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			entry := scannedEntry{kind: kind, key: name, path: path, modTime: info.ModTime(), size: info.Size()}
			b, err := os.ReadFile(path)
			if err == nil {
				var envelope struct {
					Blobs []string `json:"blobs"`
				}
				if json.Unmarshal(b, &envelope) == nil {
					entry.valid = true
					entry.blobs = envelope.Blobs
				}
			}
			out = append(out, entry)
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].modTime.Equal(out[j].modTime) {
			return out[i].path < out[j].path
		}
		return out[i].modTime.Before(out[j].modTime)
	})
	return out
}

func scanObjects(root string) []scannedObject {
	var out []scannedObject
	dir := filepath.Join(root, "objects", "sha256")
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		parent := filepath.Base(filepath.Dir(path))
		hash := parent + d.Name()
		if validateHash(hash) != nil {
			return nil
		}
		out = append(out, scannedObject{hash: hash, path: path, size: info.Size()})
		return nil
	})
	return out
}

func (s *LocalStore) Stats() (Stats, error) {
	var st Stats
	entries := scanEntries(s.root)
	objects := scanObjects(s.root)
	refs := map[string]bool{}
	for _, e := range entries {
		if e.kind == KindRollout {
			st.Rollouts++
		} else {
			st.Scores++
		}
		st.EntryBytes += e.size
		if e.valid {
			for _, b := range e.blobs {
				refs[b] = true
			}
		}
	}
	for _, obj := range objects {
		st.Objects++
		st.ObjectBytes += obj.size
		if !refs[obj.hash] {
			st.OrphanObjects++
			st.OrphanBytes += obj.size
		}
	}
	st.TotalBytes = st.EntryBytes + st.ObjectBytes
	return st, nil
}

func (s *LocalStore) Prune(opts PruneOptions) (PruneResult, error) {
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	res := PruneResult{DryRun: opts.DryRun}
	entries := scanEntries(s.root)
	objects := scanObjects(s.root)
	objByHash := map[string]scannedObject{}
	for _, obj := range objects {
		objByHash[obj.hash] = obj
	}
	var keep []scannedEntry
	var remove []scannedEntry
	for _, e := range entries {
		if !e.valid || (opts.MaxAge > 0 && opts.Now.Sub(e.modTime) > opts.MaxAge) {
			remove = append(remove, e)
			continue
		}
		keep = append(keep, e)
	}
	refCount := map[string]int{}
	for _, e := range keep {
		for _, b := range e.blobs {
			refCount[b]++
		}
	}
	orphan := map[string]scannedObject{}
	for _, obj := range objects {
		if refCount[obj.hash] == 0 {
			orphan[obj.hash] = obj
		}
	}
	total := int64(0)
	for _, e := range keep {
		total += e.size
	}
	for hash := range refCount {
		if obj, ok := objByHash[hash]; ok && refCount[hash] > 0 {
			total += obj.size
		}
	}
	if opts.MaxSizeBytes > 0 && total > opts.MaxSizeBytes {
		sort.SliceStable(keep, func(i, j int) bool { return keep[i].modTime.Before(keep[j].modTime) })
		remaining := make([]scannedEntry, 0, len(keep))
		for i, e := range keep {
			if total <= opts.MaxSizeBytes {
				remaining = append(remaining, keep[i:]...)
				break
			}
			remove = append(remove, e)
			total -= e.size
			for _, b := range e.blobs {
				refCount[b]--
				if refCount[b] == 0 {
					if obj, ok := objByHash[b]; ok {
						orphan[b] = obj
						total -= obj.size
					}
				}
			}
		}
		keep = remaining
	}
	for _, e := range remove {
		if e.kind == KindRollout {
			res.RemovedRollouts++
		} else {
			res.RemovedScores++
		}
		res.FreedBytes += e.size
	}
	for hash, obj := range orphan {
		if opts.DryRun {
			res.RemovedObjects++
			res.FreedBytes += obj.size
			continue
		}
		if err := os.Remove(obj.path); err == nil || os.IsNotExist(err) {
			res.RemovedObjects++
			res.FreedBytes += obj.size
		}
		delete(orphan, hash)
	}
	if !opts.DryRun {
		for _, e := range remove {
			_ = os.Remove(e.path)
		}
	}
	for _, e := range keep {
		if e.kind == KindRollout {
			res.KeptRollouts++
		} else {
			res.KeptScores++
		}
	}
	res.RemainingBytes = total
	if opts.DryRun {
		// Project the remaining size after the planned removals.
		var rem int64
		for _, e := range keep {
			rem += e.size
		}
		keptRefs := map[string]bool{}
		for _, e := range keep {
			for _, b := range e.blobs {
				keptRefs[b] = true
			}
		}
		for hash := range keptRefs {
			if obj, ok := objByHash[hash]; ok {
				rem += obj.size
			}
		}
		res.RemainingBytes = rem
	}
	return res, nil
}

func (s *LocalStore) Clear(scope string) error {
	switch scope {
	case "all":
		for _, d := range []string{"objects", "rollouts", "scores"} {
			if err := os.RemoveAll(filepath.Join(s.root, d)); err != nil {
				return err
			}
		}
		return nil
	case "rollout":
		return os.RemoveAll(filepath.Join(s.root, KindRollout))
	case "score":
		return os.RemoveAll(filepath.Join(s.root, KindScore))
	default:
		return errors.New("cache: invalid clear scope " + scope)
	}
}
