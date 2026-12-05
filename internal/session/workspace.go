package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry is one workspace tree entry.
type Entry struct {
	Type   string `json:"type,omitempty"`
	Blob   string `json:"blob,omitempty"`
	Mode   uint32 `json:"mode,omitempty"`
	Target string `json:"target,omitempty"`
}

// Tree is a content-addressed workspace snapshot.
type Tree struct {
	Entries map[string]Entry `json:"entries"`
}

// Change is one workspace mutation between two trees.
type Change struct {
	Op    string
	Path  string
	From  string
	To    string
	Entry Entry
}

// Workspace stores workspace tree manifests and file blobs.
type Workspace struct {
	dir   string
	blobs *PayloadStore
}

func NewWorkspace(dir string) *Workspace {
	return &Workspace{dir: dir, blobs: &PayloadStore{dir: filepath.Join(dir, "blobs")}}
}

// Snapshot stores the source tree and returns a tree reference.
func (w *Workspace) Snapshot(src string) (string, error) {
	entries := map[string]Entry{}
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || rel == "." {
			return err
		}
		entry := Entry{Mode: uint32(info.Mode().Perm())}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			entry.Type = "symlink"
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			entry.Target = target
		case info.IsDir():
			entry.Type = "dir"
		case info.Mode().IsRegular():
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			ref, err := w.blobs.Put(b)
			if err != nil {
				return err
			}
			entry.Type = "file"
			entry.Blob = ref
		default:
			return nil
		}
		entries[filepath.ToSlash(rel)] = entry
		return nil
	})
	if err != nil {
		return "", err
	}
	tree := Tree{Entries: entries}
	b, err := json.Marshal(tree)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	hexSum := hex.EncodeToString(sum[:])
	path := filepath.Join(w.dir, "trees", hexSum+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return "sha256:" + hexSum, nil
}

// LoadTree reads a tree manifest by reference.
func (w *Workspace) LoadTree(ref string) (Tree, error) {
	hexSum, err := treeHex(ref)
	if err != nil {
		return Tree{}, err
	}
	b, err := os.ReadFile(filepath.Join(w.dir, "trees", hexSum+".json"))
	if err != nil {
		return Tree{}, err
	}
	var tree Tree
	if err := json.Unmarshal(b, &tree); err != nil {
		return Tree{}, err
	}
	return tree, nil
}

// Restore materializes a tree into dest.
func (w *Workspace) Restore(ref, dest string) error {
	tree, err := w.LoadTree(ref)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(tree.Entries))
	for path := range tree.Entries {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		target, err := safeJoin(dest, path)
		if err != nil {
			return err
		}
		entry := tree.Entries[path]
		switch entry.Type {
		case "dir":
			if err := os.MkdirAll(target, os.FileMode(entry.Mode)&0o755); err != nil {
				return err
			}
		case "file":
			b, err := w.blobs.Get(entry.Blob)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(target, b, os.FileMode(entry.Mode)&0o755); err != nil {
				return err
			}
		case "symlink":
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(entry.Target, target); err != nil && !os.IsExist(err) {
				return err
			}
		}
	}
	return nil
}

// Diff compares two tree references.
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
	for _, path := range ordered {
		a, aok := before.Entries[path]
		b, bok := after.Entries[path]
		switch {
		case !bok:
			out = append(out, Change{Op: "delete", Path: path})
		case !aok:
			op := "write"
			if b.Type == "dir" {
				op = "mkdir"
			}
			out = append(out, Change{Op: op, Path: path, Entry: b})
		case a != b:
			if b.Type == "dir" && a.Type != "dir" {
				out = append(out, Change{Op: "delete", Path: path})
				out = append(out, Change{Op: "mkdir", Path: path, Entry: b})
			} else {
				out = append(out, Change{Op: "write", Path: path, Entry: b})
			}
		}
	}
	return out, nil
}

// ChangeAttrs converts a change to session record attrs.
func ChangeAttrs(change Change) map[string]any {
	attrs := map[string]any{
		AttrWorkspaceOp:   change.Op,
		AttrWorkspacePath: change.Path,
	}
	if change.From != "" {
		attrs[AttrWorkspaceFrom] = change.From
	}
	if change.To != "" {
		attrs[AttrWorkspaceTo] = change.To
	}
	if change.Entry.Type != "" {
		attrs[AttrWorkspaceType] = change.Entry.Type
	}
	if change.Entry.Blob != "" {
		attrs[AttrWorkspaceBlob] = change.Entry.Blob
	}
	if change.Entry.Mode != 0 {
		attrs[AttrWorkspaceMode] = change.Entry.Mode
	}
	if change.Entry.Target != "" {
		attrs[AttrWorkspaceTarget] = change.Entry.Target
	}
	return attrs
}

func safeJoin(root, rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	if rel == "" || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("session: unsafe workspace path %q", rel)
	}
	target := filepath.Join(root, rel)
	check, err := filepath.Rel(root, target)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("session: unsafe workspace path %q", rel)
	}
	return target, nil
}

func treeHex(ref string) (string, error) {
	hexSum := strings.TrimPrefix(ref, "sha256:")
	if len(hexSum) != 64 {
		return "", fmt.Errorf("session: invalid tree ref %q", ref)
	}
	for _, c := range hexSum {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", fmt.Errorf("session: invalid tree ref %q", ref)
		}
	}
	return hexSum, nil
}
