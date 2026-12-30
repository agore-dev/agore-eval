package cache

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const orphanGrace = 5 * time.Minute

type LocalStore struct {
	root string
}

func DefaultDir() string {
	if v := strings.TrimSpace(os.Getenv("AGORE_EVAL_CACHE_DIR")); v != "" {
		return v
	}
	dir, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		// Bind the fallback to the current UID so cache entries on a shared
		// temp directory cannot be read or poisoned across users.
		return filepath.Join(os.TempDir(), "agore-eval-"+currentUID(), "cache", "v1")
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

func (s *LocalStore) openRoot(create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(s.root, 0o700); err != nil {
			return nil, err
		}
		_ = os.Chmod(s.root, 0o700)
	} else {
		if _, err := os.Stat(s.root); err != nil {
			if os.IsNotExist(err) {
				return nil, nil
			}
			return nil, err
		}
	}
	return os.OpenRoot(s.root)
}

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

func blobRel(hash string) string {
	return path.Join("objects", "sha256", hash[:2], hash[2:])
}

func (s *LocalStore) BlobPath(hash string) (string, bool) {
	if validateHash(hash) != nil {
		return "", false
	}
	root, err := s.openRoot(false)
	if err != nil || root == nil {
		return "", false
	}
	defer root.Close()
	info, err := root.Lstat(blobRel(hash))
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return s.blobPath(hash), true
}

func (s *LocalStore) HasBlob(hash string) (bool, error) {
	if validateHash(hash) != nil {
		return false, nil
	}
	root, err := s.openRoot(false)
	if err != nil || root == nil {
		return false, err
	}
	defer root.Close()
	info, err := root.Lstat(blobRel(hash))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

func (s *LocalStore) BlobReader(hash string) ([]byte, error) {
	if validateHash(hash) != nil {
		return nil, ErrMiss
	}
	root, err := s.openRoot(false)
	if err != nil || root == nil {
		return nil, ErrMiss
	}
	defer root.Close()
	info, err := root.Lstat(blobRel(hash))
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrMiss
	}
	f, err := root.Open(blobRel(hash))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMiss
		}
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != hash {
		return nil, ErrMiss
	}
	return b, nil
}

func (s *LocalStore) GetBlob(hash string) ([]byte, error) {
	return s.BlobReader(hash)
}

func (s *LocalStore) PutBlob(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	root, err := s.openRoot(true)
	if err != nil {
		return "", err
	}
	defer root.Close()
	rel := blobRel(hash)
	if info, err := root.Lstat(rel); err == nil {
		if info.Mode().IsRegular() {
			return hash, nil
		}
		if err := root.Remove(rel); err != nil {
			return "", err
		}
	}
	if err := atomicWriteRoot(root, rel, data, 0o444, true); err != nil {
		return "", err
	}
	return hash, nil
}

func validKind(kind string) bool { return kind == KindRollout || kind == KindScore }

func entryRel(kind, key string) (string, error) {
	if !validKind(kind) || validateHash(key) != nil {
		return "", ErrMiss
	}
	return path.Join(kind, key[:2], key+".json"), nil
}

func (s *LocalStore) entryPath(kind, key string) (string, error) {
	rel, err := entryRel(kind, key)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.root, filepath.FromSlash(rel)), nil
}

func (s *LocalStore) GetEntry(kind, key string) ([]byte, error) {
	rel, err := entryRel(kind, key)
	if err != nil {
		return nil, err
	}
	root, err := s.openRoot(false)
	if err != nil || root == nil {
		return nil, ErrMiss
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMiss
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrMiss
	}
	b, err := root.ReadFile(rel)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMiss
		}
		return nil, err
	}
	return b, nil
}

func (s *LocalStore) PutEntry(kind, key string, data []byte) error {
	rel, err := entryRel(kind, key)
	if err != nil {
		return err
	}
	root, err := s.openRoot(true)
	if err != nil {
		return err
	}
	defer root.Close()
	return atomicWriteRoot(root, rel, data, 0o600, false)
}

func (s *LocalStore) EntryModTime(kind, key string) (time.Time, error) {
	rel, err := entryRel(kind, key)
	if err != nil {
		return time.Time{}, err
	}
	root, err := s.openRoot(false)
	if err != nil || root == nil {
		return time.Time{}, ErrMiss
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil {
		if os.IsNotExist(err) {
			return time.Time{}, ErrMiss
		}
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

func (s *LocalStore) TouchEntry(kind, key string) error {
	rel, err := entryRel(kind, key)
	if err != nil {
		return err
	}
	root, err := s.openRoot(false)
	if err != nil || root == nil {
		return ErrMiss
	}
	defer root.Close()
	now := time.Now()
	return root.Chtimes(rel, now, now)
}

func atomicWriteRoot(root *os.Root, rel string, b []byte, perm os.FileMode, tolerateExisting bool) error {
	rel = path.Clean(strings.TrimPrefix(filepath.ToSlash(rel), "/"))
	dir := path.Dir(rel)
	if dir != "." {
		if err := root.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	var f *os.File
	var tmp string
	for attempt := 0; attempt < 16; attempt++ {
		var rb [8]byte
		if _, err := rand.Read(rb[:]); err != nil {
			return err
		}
		tmp = path.Join(dir, ".tmp-"+hex.EncodeToString(rb[:]))
		if dir == "." {
			tmp = ".tmp-" + hex.EncodeToString(rb[:])
		}
		var err error
		f, err = root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return err
		}
	}
	if f == nil {
		return fmt.Errorf("cache: could not create temporary file in %s", dir)
	}
	cleanup := func() {
		_ = f.Close()
		_ = root.Remove(tmp)
	}
	if _, err := f.Write(b); err != nil {
		cleanup()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	if err := root.Rename(tmp, rel); err != nil {
		_ = root.Remove(tmp)
		if tolerateExisting {
			if info, statErr := root.Lstat(rel); statErr == nil && info.Mode().IsRegular() {
				return nil
			}
		}
		return err
	}
	return nil
}

type scannedEntry struct {
	kind    string
	key     string
	rel     string
	path    string
	modTime time.Time
	created time.Time
	size    int64
	blobs   []string
	valid   bool
}

type scannedObject struct {
	hash    string
	rel     string
	path    string
	size    int64
	modTime time.Time
}

func scanEntries(root *os.Root, rootAbs string) []scannedEntry {
	var out []scannedEntry
	for _, kind := range []string{KindRollout, KindScore} {
		base := kind
		_ = fs.WalkDir(root.FS(), base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), ".json")
			if validateHash(name) != nil {
				return nil
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			entry := scannedEntry{kind: kind, key: name, rel: p, path: filepath.Join(rootAbs, filepath.FromSlash(p)), modTime: info.ModTime(), size: info.Size()}
			b, err := root.ReadFile(p)
			if err == nil {
				var envelope struct {
					Blobs     []string  `json:"blobs"`
					CreatedAt time.Time `json:"created_at"`
				}
				if json.Unmarshal(b, &envelope) == nil {
					entry.valid = true
					entry.blobs = envelope.Blobs
					entry.created = envelope.CreatedAt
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

func scanObjects(root *os.Root, rootAbs string) []scannedObject {
	var out []scannedObject
	base := path.Join("objects", "sha256")
	_ = fs.WalkDir(root.FS(), base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		parent := path.Base(path.Dir(p))
		hash := parent + d.Name()
		if validateHash(hash) != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, scannedObject{hash: hash, rel: p, path: filepath.Join(rootAbs, filepath.FromSlash(p)), size: info.Size(), modTime: info.ModTime()})
		return nil
	})
	return out
}

func (s *LocalStore) Stats() (Stats, error) {
	var st Stats
	root, err := s.openRoot(false)
	if err != nil {
		return st, err
	}
	if root == nil {
		return st, nil
	}
	defer root.Close()
	entries := scanEntries(root, s.root)
	objects := scanObjects(root, s.root)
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
	grace := opts.OrphanGrace
	if grace <= 0 {
		grace = orphanGrace
	}
	res := PruneResult{DryRun: opts.DryRun}
	root, err := s.openRoot(true)
	if err != nil {
		return res, err
	}
	defer root.Close()
	unlock, err := lockPrune(filepath.Join(s.root, ".prune.lock"))
	if err != nil {
		return res, err
	}
	defer unlock()
	entries := scanEntries(root, s.root)
	objects := scanObjects(root, s.root)
	objByHash := map[string]scannedObject{}
	for _, obj := range objects {
		objByHash[obj.hash] = obj
	}
	var keep []scannedEntry
	var remove []scannedEntry
	for _, e := range entries {
		ageBase := e.modTime
		if !e.created.IsZero() {
			ageBase = e.created
		}
		if !e.valid || (opts.MaxAge > 0 && opts.Now.Sub(ageBase) > opts.MaxAge) {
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
	// Delete expired/evicted entries first, then reclaim orphan blobs that
	// have outlived the grace period. Fresh orphans may still be in-flight
	// writes from another process.
	type objPlan struct {
		obj scannedObject
		del bool
	}
	var plans []objPlan
	for _, obj := range orphan {
		del := opts.Now.Sub(obj.modTime) > grace
		plans = append(plans, objPlan{obj: obj, del: del})
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].obj.rel < plans[j].obj.rel })
	if !opts.DryRun {
		for _, e := range remove {
			_ = root.Remove(e.rel)
		}
	}
	for _, p := range plans {
		if !p.del {
			continue
		}
		if opts.DryRun {
			res.RemovedObjects++
			res.FreedBytes += p.obj.size
			continue
		}
		if err := root.Remove(p.obj.rel); err == nil || os.IsNotExist(err) {
			res.RemovedObjects++
			res.FreedBytes += p.obj.size
		}
	}
	for _, e := range keep {
		if e.kind == KindRollout {
			res.KeptRollouts++
		} else {
			res.KeptScores++
		}
	}
	// Remaining bytes: kept entries plus all objects that remain (referenced
	// objects and fresh orphans that were not reclaimed yet).
	rem := int64(0)
	for _, e := range keep {
		rem += e.size
	}
	deletedObj := map[string]bool{}
	for _, p := range plans {
		if p.del {
			deletedObj[p.obj.hash] = true
		}
	}
	for _, obj := range objects {
		if !deletedObj[obj.hash] {
			rem += obj.size
		}
	}
	res.RemainingBytes = rem
	return res, nil
}

func (s *LocalStore) Clear(scope string) error {
	switch scope {
	case "all", "rollout", "score":
	default:
		return errors.New("cache: invalid clear scope " + scope)
	}
	root, err := s.openRoot(false)
	if err != nil {
		return err
	}
	if root == nil {
		return nil
	}
	defer root.Close()
	switch scope {
	case "all":
		for _, d := range []string{"objects", KindRollout, KindScore} {
			if err := root.RemoveAll(d); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		return nil
	case "rollout":
		return root.RemoveAll(KindRollout)
	case "score":
		return root.RemoveAll(KindScore)
	}
	return errors.New("cache: invalid clear scope " + scope)
}
