package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/tree"
	"github.com/charmbracelet/x/ansi"
)

// FileTree renders a set of file paths as a lipgloss tree.
type FileTree struct {
	root  string
	paths []string
}

func NewFileTree(root string, paths ...string) *FileTree {
	return &FileTree{root: root, paths: append([]string(nil), paths...)}
}

func (t *FileTree) Add(path string) *FileTree {
	t.paths = append(t.paths, path)
	return t
}

func (t *FileTree) Render() string {
	node := newFileNode(t.root)
	for _, path := range t.paths {
		node.add(path)
	}
	tr := tree.New().
		Enumerator(tree.RoundedEnumerator).
		EnumeratorStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8")).PaddingRight(1)).
		IndenterStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8")).PaddingRight(1)).
		ItemStyle(lipgloss.NewStyle()).
		RootStyle(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")))
	if t.root != "" {
		tr = tr.Root(t.root)
	}
	for _, child := range node.children {
		tr = tr.Child(child.tree())
	}
	out := tr.String()
	if !interactive {
		out = ansi.Strip(out)
	}
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

type fileNode struct {
	name     string
	children []*fileNode
	byName   map[string]*fileNode
}

func newFileNode(name string) *fileNode {
	return &fileNode{name: name, byName: map[string]*fileNode{}}
}

func (n *fileNode) add(path string) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(path), "/"), "/")
	current := n
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		child := current.byName[part]
		if child == nil {
			child = newFileNode(part)
			current.byName[part] = child
			current.children = append(current.children, child)
		}
		current = child
	}
}

func (n *fileNode) tree() *tree.Tree {
	tr := tree.Root(n.name)
	for _, child := range n.children {
		tr = tr.Child(child.tree())
	}
	return tr
}
