package source

import (
	"unsafe"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// node is one part of the syntax tree of Python, TypeScript, JavaScript, or Lua. It has no comments.
type node struct {
	// kind is the name of the grammar for this part. For a word or a sign, e.g. "else" or "?.", it is the text itself.
	kind string
	// field is the role in the outer part, e.g. "condition". Many parts have none.
	field string
	// isNamed is false for a word or a sign of the grammar.
	isNamed bool
	// start and end are offsets in bytes. The end is after the last byte.
	start, end int
	line       int
	parent     *node
	children   []*node
	content    []byte
}

// parse reads a complete file. With a syntax fault, it adds the refusal and gives nil.
func (f *file) parse(grammar unsafe.Pointer) *node {
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(sitter.NewLanguage(grammar)); err != nil {
		f.refuse(1, SyntaxFault)
		return nil
	}
	tree := parser.Parse(f.input.Content, nil)
	if tree == nil {
		f.refuse(1, SyntaxFault)
		return nil
	}
	defer tree.Close()
	if root := tree.RootNode(); root.HasError() {
		f.refuse(lineOfFault(root), SyntaxFault)
		return nil
	}
	cursor := tree.Walk()
	defer cursor.Close()
	return copyNode(cursor, nil, f.input.Content)
}

// lineOfFault gives the line of the first part that the parser left out or added, and that has no smaller such part in it.
func lineOfFault(outer *sitter.Node) int {
	for index := range outer.ChildCount() {
		if inner := outer.Child(index); inner != nil && (inner.HasError() || inner.IsMissing()) {
			return lineOfFault(inner)
		}
	}
	return lineOf(outer)
}

func lineOf(part *sitter.Node) int { return int(part.StartPosition().Row) + 1 }

// copyNode copies the part at the cursor with all its inner parts. The copy stays correct after the tree is closed.
func copyNode(cursor *sitter.TreeCursor, parent *node, content []byte) *node {
	original := cursor.Node()
	copied := &node{
		kind: original.Kind(), field: cursor.FieldName(), isNamed: original.IsNamed(),
		start: int(original.StartByte()), end: int(original.EndByte()), line: lineOf(original), parent: parent, content: content,
	}
	if !cursor.GotoFirstChild() {
		return copied
	}
	for hasNext := true; hasNext; hasNext = cursor.GotoNextSibling() {
		if !cursor.Node().IsExtra() {
			copied.children = append(copied.children, copyNode(cursor, copied, content))
		}
	}
	_ = cursor.GotoParent()
	return copied
}

// text gives the code of this part.
func (n *node) text() string { return string(n.content[n.start:n.end]) }

// child gives the first inner part with this role, or nil.
func (n *node) child(field string) *node {
	for _, inner := range n.children {
		if inner.field == field {
			return inner
		}
	}
	return nil
}

// first gives the first inner part of this kind, or nil. It also finds a word or a sign, e.g. "async" or "?.".
func (n *node) first(kind string) *node {
	for _, inner := range n.children {
		if inner.kind == kind {
			return inner
		}
	}
	return nil
}

// named gives the inner parts without the words and signs of the grammar.
func (n *node) named() []*node {
	var all []*node
	for _, inner := range n.children {
		if inner.isNamed {
			all = append(all, inner)
		}
	}
	return all
}
