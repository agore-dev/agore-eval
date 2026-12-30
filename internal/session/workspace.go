package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/util"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type Entry struct {
	Type   string `json:"type,omitempty"`
	Blob   string `json:"blob,omitempty"`
	Mode   uint32 `json:"mode,omitempty"`
	Target string `json:"target,omitempty"`
}
type Tree struct {
	Entries map[string]Entry `json:"entries"`
}
type Change struct {
	Op, Path, From, To string
	Entry              Entry
}
type Workspace struct {
	dir   string
	blobs *PayloadStore
}

func NewWorkspace(dir string) *Workspace {
	return &Workspace{dir: dir, blobs: &PayloadStore{dir: filepath.Join(dir, "blobs")}}
}
func (w *Workspace) ReadBlob(ref string) ([]byte, error) { return w.blobs.Get(ref) }

const (
	maxSnapshotFileBytes  = 32 << 20
	maxSnapshotTotalBytes = 256 << 20
)

func ignoredSnapshotDir(name string) bool {
	switch name {
	case ".git", "node_modules", "__pycache__":
		return true
	}
	return false
}

func (w *Workspace) Snapshot(src string) (string, error) {
	root, err := os.OpenRoot(src)
	if err != nil {
		return "", err
	}
	defer root.Close()
	entries := map[string]Entry{}
	var total int64
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == "." {
			return nil
		}
		if d.IsDir() && ignoredSnapshotDir(d.Name()) {
			return fs.SkipDir
		}
		info, err := root.Lstat(p)
		if err != nil {
			return err
		}
		e := Entry{Mode: uint32(info.Mode().Perm())}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			e.Type = "symlink"
			if e.Target, err = root.Readlink(p); err != nil {
				return err
			}
		case info.IsDir():
			e.Type = "dir"
		case info.Mode().IsRegular():
			if info.Size() > maxSnapshotFileBytes {
				return fmt.Errorf("session: %s exceeds snapshot file limit (%d bytes)", p, maxSnapshotFileBytes)
			}
			if info.Size() > maxSnapshotTotalBytes-total {
				return fmt.Errorf("session: workspace exceeds snapshot total limit (%d bytes)", maxSnapshotTotalBytes)
			}
			f, err := root.Open(p)
			if err != nil {
				return err
			}
			b, readErr := io.ReadAll(io.LimitReader(f, maxSnapshotFileBytes+1))
			_ = f.Close()
			if readErr != nil {
				return readErr
			}
			if len(b) > maxSnapshotFileBytes {
				return fmt.Errorf("session: %s exceeds snapshot file limit (%d bytes)", p, maxSnapshotFileBytes)
			}
			if int64(len(b)) > maxSnapshotTotalBytes-total {
				return fmt.Errorf("session: workspace exceeds snapshot total limit (%d bytes)", maxSnapshotTotalBytes)
			}
			total += int64(len(b))
			if e.Blob, err = w.blobs.Put(b); err != nil {
				return err
			}
			e.Type = "file"
		default:
			return nil
		}
		entries[p] = e
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", nil
	}
	b, err := json.Marshal(Tree{Entries: entries})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	hx := hex.EncodeToString(sum[:])
	path := filepath.Join(w.dir, "trees", hx+".json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := util.WriteFileAtomicOnce(path, b, 0o644); err != nil {
			return "", err
		}
	}
	return "sha256:" + hx, nil
}
func (w *Workspace) LoadTree(ref string) (Tree, error) {
	if ref == "" {
		return Tree{Entries: map[string]Entry{}}, nil
	}
	hx, err := treeHex(ref)
	if err != nil {
		return Tree{}, err
	}
	b, err := os.ReadFile(filepath.Join(w.dir, "trees", hx+".json"))
	if err != nil {
		return Tree{}, err
	}
	var t Tree
	if err := json.Unmarshal(b, &t); err != nil {
		return Tree{}, err
	}
	if t.Entries == nil {
		t.Entries = map[string]Entry{}
	}
	return t, nil
}
func (w *Workspace) Restore(ref, dest string) error {
	if ref == "" {
		return nil
	}
	tree, err := w.LoadTree(ref)
	if err != nil {
		return err
	}
	if err := cleanDir(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	var paths []string
	for p := range tree.Entries {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	type pendingSymlink struct{ rel, target string }
	var symlinks []pendingSymlink
	for _, p := range paths {
		rel, err := cleanRel(p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		e := tree.Entries[p]
		switch e.Type {
		case "dir":
			mode := os.FileMode(e.Mode) & 0o755
			if mode == 0 {
				mode = 0o755
			}
			if err = root.MkdirAll(relSlash, mode|0o700); err != nil {
				return err
			}
		case "file":
			if validatePayloadHash(e.Blob) != nil {
				return fmt.Errorf("session: invalid blob ref for %q", p)
			}
			b, getErr := w.blobs.Get(e.Blob)
			if getErr != nil {
				return getErr
			}
			if dir := path.Dir(relSlash); dir != "." {
				if err = root.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if info, statErr := root.Lstat(relSlash); statErr == nil && !info.Mode().IsRegular() {
				return fmt.Errorf("session: refusing to overwrite non-regular path %q", p)
			}
			mode := os.FileMode(e.Mode) & 0o755
			if mode == 0 {
				mode = 0o644
			}
			if err = root.WriteFile(relSlash, b, mode); err != nil {
				return err
			}
		case "symlink":
			if err = validateRestoreSymlink(relSlash, e.Target); err != nil {
				return err
			}
			symlinks = append(symlinks, pendingSymlink{rel: relSlash, target: e.Target})
		}
	}
	// Symlinks are created only after every directory and file so a restored
	// link can never redirect a later write outside the destination root.
	for _, link := range symlinks {
		if err := root.Symlink(link.target, link.rel); err != nil {
			if os.IsExist(err) {
				continue
			}
			return err
		}
	}
	return nil
}

func validateRestoreSymlink(rel, target string) error {
	if target == "" || strings.HasPrefix(target, "/") || filepath.IsAbs(target) {
		return fmt.Errorf("session: refusing unsafe symlink target %q for %q", target, rel)
	}
	cleaned := path.Clean(path.Join(path.Dir(rel), filepath.ToSlash(target)))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return fmt.Errorf("session: refusing escaping symlink target %q for %q", target, rel)
	}
	return nil
}

func (w *Workspace) Diff(parent, child string) ([]Change, error) {
	before, err := w.LoadTree(parent)
	if err != nil {
		return nil, err
	}
	after, err := w.LoadTree(child)
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for p := range before.Entries {
		paths[p] = true
	}
	for p := range after.Entries {
		paths[p] = true
	}
	ordered := make([]string, 0, len(paths))
	for p := range paths {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	var out []Change
	for _, p := range ordered {
		a, aok := before.Entries[p]
		b, bok := after.Entries[p]
		switch {
		case !bok:
			out = append(out, Change{Op: "delete", Path: p})
		case !aok:
			op := "write"
			if b.Type == "dir" {
				op = "mkdir"
			}
			out = append(out, Change{Op: op, Path: p, Entry: b})
		case a != b:
			if b.Type == "dir" && a.Type != "dir" {
				out = append(out, Change{Op: "delete", Path: p}, Change{Op: "mkdir", Path: p, Entry: b})
			} else {
				out = append(out, Change{Op: "write", Path: p, Entry: b})
			}
		}
	}
	return out, nil
}
func ChangeAttrs(c Change) map[string]any {
	a := map[string]any{AttrWorkspaceOp: c.Op, AttrWorkspacePath: c.Path}
	if c.From != "" {
		a[AttrWorkspaceFrom] = c.From
	}
	if c.To != "" {
		a[AttrWorkspaceTo] = c.To
	}
	if c.Entry.Type != "" {
		a[AttrWorkspaceType] = c.Entry.Type
	}
	if c.Entry.Blob != "" {
		a[AttrWorkspaceBlob] = c.Entry.Blob
	}
	if c.Entry.Mode != 0 {
		a[AttrWorkspaceMode] = c.Entry.Mode
	}
	if c.Entry.Target != "" {
		a[AttrWorkspaceTarget] = c.Entry.Target
	}
	return a
}

// cleanDir empties dest so restores never leave stale fixture files behind.
func cleanDir(dest string) error {
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("session: restore destination is empty")
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(dest, 0o755)
		}
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dest, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}
func cleanRel(p string) (string, error) {
	rel := filepath.FromSlash(p)
	if rel == "" || rel == "." || filepath.IsAbs(rel) {
		return "", fmt.Errorf("session: unsafe workspace path %q", p)
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".." {
			return "", fmt.Errorf("session: unsafe workspace path %q", p)
		}
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("session: unsafe workspace path %q", p)
	}
	return clean, nil
}
func safeJoin(root, rel string) (string, error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, clean)
	check, err := filepath.Rel(root, target)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("session: unsafe workspace path %q", rel)
	}
	return target, nil
}
func validatePayloadHash(ref string) error {
	hx := strings.TrimPrefix(ref, "sha256:")
	if len(hx) != 64 {
		return fmt.Errorf("invalid payload ref %q", ref)
	}
	for _, c := range hx {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return fmt.Errorf("invalid payload ref %q", ref)
		}
	}
	return nil
}
func treeHex(ref string) (string, error) {
	hx := strings.TrimPrefix(ref, "sha256:")
	if len(hx) != 64 {
		return "", fmt.Errorf("session: invalid tree ref %q", ref)
	}
	for _, c := range hx {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", fmt.Errorf("session: invalid tree ref %q", ref)
		}
	}
	return hx, nil
}
