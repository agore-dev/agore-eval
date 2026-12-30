package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/util"
	"os"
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
type Tree struct { Entries map[string]Entry `json:"entries"` }
type Change struct {
	Op, Path, From, To string
	Entry              Entry
}
type Workspace struct {
	dir   string
	blobs *PayloadStore
}

func NewWorkspace(dir string) *Workspace { return &Workspace{dir: dir, blobs: &PayloadStore{dir: filepath.Join(dir, "blobs")}} }
func (w *Workspace) ReadBlob(ref string) ([]byte, error) { return w.blobs.Get(ref) }
func (w *Workspace) Snapshot(src string) (string, error) {
	entries := map[string]Entry{}
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil { return err }
		rel, err := filepath.Rel(src, path)
		if err != nil || rel == "." { return err }
		e := Entry{Mode: uint32(info.Mode().Perm())}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			e.Type = "symlink"
			if e.Target, err = os.Readlink(path); err != nil { return err }
		case info.IsDir():
			e.Type = "dir"
		case info.Mode().IsRegular():
			b, err := os.ReadFile(path)
			if err != nil { return err }
			if e.Blob, err = w.blobs.Put(b); err != nil { return err }
			e.Type = "file"
		default:
			return nil
		}
		entries[filepath.ToSlash(rel)] = e
		return nil
	})
	if err != nil { return "", err }
	if len(entries) == 0 { return "", nil }
	b, err := json.Marshal(Tree{Entries: entries})
	if err != nil { return "", err }
	sum := sha256.Sum256(b)
	hx := hex.EncodeToString(sum[:])
	path := filepath.Join(w.dir, "trees", hx+".json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := util.WriteFileAtomic(path, b, 0o644); err != nil { return "", err }
	}
	return "sha256:" + hx, nil
}
func (w *Workspace) LoadTree(ref string) (Tree, error) {
	if ref == "" { return Tree{Entries: map[string]Entry{}}, nil }
	hx, err := treeHex(ref)
	if err != nil { return Tree{}, err }
	b, err := os.ReadFile(filepath.Join(w.dir, "trees", hx+".json"))
	if err != nil { return Tree{}, err }
	var t Tree
	if err := json.Unmarshal(b, &t); err != nil { return Tree{}, err }
	if t.Entries == nil { t.Entries = map[string]Entry{} }
	return t, nil
}
func (w *Workspace) Restore(ref, dest string) error {
	if ref == "" { return nil }
	tree, err := w.LoadTree(ref)
	if err != nil { return err }
	if err := cleanDir(dest); err != nil { return err }
	var paths []string
	for p := range tree.Entries { paths = append(paths, p) }
	sort.Strings(paths)
	for _, p := range paths {
		target, err := safeJoin(dest, p)
		if err != nil { return err }
		e := tree.Entries[p]
		switch e.Type {
		case "dir":
			err = os.MkdirAll(target, os.FileMode(e.Mode)&0o755)
		case "file":
			var b []byte
			if b, err = w.blobs.Get(e.Blob); err == nil { err = os.MkdirAll(filepath.Dir(target), 0o755) }
			if err == nil { err = os.WriteFile(target, b, os.FileMode(e.Mode)&0o755) }
		case "symlink":
			if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
				if err = os.Symlink(e.Target, target); os.IsExist(err) { err = nil }
			}
		}
		if err != nil { return err }
	}
	return nil
}
func (w *Workspace) Diff(parent, child string) ([]Change, error) {
	before, err := w.LoadTree(parent)
	if err != nil { return nil, err }
	after, err := w.LoadTree(child)
	if err != nil { return nil, err }
	paths := map[string]bool{}
	for p := range before.Entries { paths[p] = true }
	for p := range after.Entries { paths[p] = true }
	ordered := make([]string, 0, len(paths))
	for p := range paths { ordered = append(ordered, p) }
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
			if b.Type == "dir" { op = "mkdir" }
			out = append(out, Change{Op: op, Path: p, Entry: b})
		case a != b:
			if b.Type == "dir" && a.Type != "dir" {
				out = append(out, Change{Op: "delete", Path: p}, Change{Op: "mkdir", Path: p, Entry: b})
			} else { out = append(out, Change{Op: "write", Path: p, Entry: b}) }
		}
	}
	return out, nil
}
func ChangeAttrs(c Change) map[string]any {
	a := map[string]any{AttrWorkspaceOp: c.Op, AttrWorkspacePath: c.Path}
	if c.From != "" { a[AttrWorkspaceFrom] = c.From }
	if c.To != "" { a[AttrWorkspaceTo] = c.To }
	if c.Entry.Type != "" { a[AttrWorkspaceType] = c.Entry.Type }
	if c.Entry.Blob != "" { a[AttrWorkspaceBlob] = c.Entry.Blob }
	if c.Entry.Mode != 0 { a[AttrWorkspaceMode] = c.Entry.Mode }
	if c.Entry.Target != "" { a[AttrWorkspaceTarget] = c.Entry.Target }
	return a
}
// cleanDir empties dest so restores never leave stale fixture files behind.
func cleanDir(dest string) error {
	if strings.TrimSpace(dest) == "" { return fmt.Errorf("session: restore destination is empty") }
	entries, err := os.ReadDir(dest)
	if err != nil {
		if os.IsNotExist(err) { return os.MkdirAll(dest, 0o755) }
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dest, entry.Name())); err != nil { return err }
	}
	return nil
}
func safeJoin(root, rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	if rel == "" || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") { return "", fmt.Errorf("session: unsafe workspace path %q", rel) }
	target := filepath.Join(root, rel)
	check, err := filepath.Rel(root, target)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) { return "", fmt.Errorf("session: unsafe workspace path %q", rel) }
	return target, nil
}
func treeHex(ref string) (string, error) {
	hx := strings.TrimPrefix(ref, "sha256:")
	if len(hx) != 64 { return "", fmt.Errorf("session: invalid tree ref %q", ref) }
	for _, c := range hx {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') { return "", fmt.Errorf("session: invalid tree ref %q", ref) }
	}
	return hx, nil
}
