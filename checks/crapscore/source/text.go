package source

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// insertion is a text for one offset. At the same offset, the smaller group comes first, and then the smaller order.
type insertion struct {
	offset, group, order int
	text                 string
}

const (
	groupAfter = iota
	groupStart
	groupInsert
	groupBefore
)

// insert adds text at an offset in bytes of the original. At the same offset, the order of the calls counts.
func (f *file) insert(offset int, text string) {
	f.inserted = append(f.inserted, insertion{offset, groupInsert, len(f.inserted), text})
}

// start is as insert, but its text comes before the one of each insert at this offset. The start of a frame needs it,
// because the reader knows the number of columns only after the walk through the body.
func (f *file) start(offset int, text string) {
	f.inserted = append(f.inserted, insertion{offset, groupStart, len(f.inserted), text})
}

// wrap adds text around a part of the original. Call it for the outer part before the inner part.
func (f *file) wrap(start, end int, before, after string) {
	if start == end {
		f.insert(start, before+after)
		return
	}
	order := len(f.inserted)
	// The text after the inner part comes first, so the latest call has the smallest order.
	f.inserted = append(f.inserted, insertion{start, groupBefore, order, before}, insertion{end, groupAfter, -order, after})
}

// text gives the original with all inserted text. It is never nil.
func (f *file) text() []byte {
	slices.SortFunc(f.inserted, func(a, b insertion) int {
		return cmp.Or(cmp.Compare(a.offset, b.offset), cmp.Compare(a.group, b.group), cmp.Compare(a.order, b.order))
	})
	changed := bytes.NewBuffer([]byte{})
	last := 0
	for _, part := range f.inserted {
		_, _ = changed.Write(f.input.Content[last:part.offset])
		_, _ = changed.WriteString(part.text)
		last = part.offset
	}
	_, _ = changed.Write(f.input.Content[last:])
	return changed.Bytes()
}

// recorder is the name of the recorder in each changed file.
const recorder = "crapRecorder"

// frame is the name of the variable with the frame of one call.
func (m *module) frame() string { return fmt.Sprintf("crapFrame%d", m.number()) }

// mark gives a new name for a variable. It keeps the counts from the start of a "try" block, so the handler can take them back.
func (m *module) mark() string {
	m.marks++
	return fmt.Sprintf("crapMark%dx%d", m.number(), m.marks)
}

// enter gives the call that starts a frame. Use it after the walk through the body, because it needs the number of columns.
func (m *module) enter() string {
	return fmt.Sprintf("%s.%s(%d, %d)", recorder, m.method("enter"), m.number(), m.columns())
}

// call gives a call of the frame, e.g. "crapFrame12.reset(crapMark12x1)".
func (m *module) call(method, arguments string) string {
	point := "."
	if m.language == LanguageLua {
		point = ":"
	}
	return m.frame() + point + m.method(method) + "(" + arguments + ")"
}

// hit gives the call that counts one outcome.
func (m *module) hit(column Column) string { return m.call("hit", fmt.Sprint(column)) }

// method gives the name of a method of the recorder. In Go, it starts with a capital letter.
func (m *module) method(name string) string {
	if m.language == LanguageGo {
		return strings.ToUpper(name[:1]) + name[1:]
	}
	return name
}

// decide puts a condition into a call that counts its outcome. The second pair of parentheses keeps a part with a comma one value.
func (f *file) decide(m *module, column Column, start, end int) {
	before := fmt.Sprintf("%s.Decide(%s, %d, (", recorder, m.frame(), column)
	if m.language != LanguageGo {
		before = strings.TrimSuffix(m.call("decide", fmt.Sprintf("%d, (", column)), ")")
	}
	f.wrap(start, end, before, "))")
}

// done puts the values of "return", or of a statement that raises a fault, into the call that completes the path.
// In Lua, it keeps the number of the values. In Python, TypeScript, and JavaScript, values with a comma are one value.
// Go needs other statements, so its reader does not use it.
func (f *file) done(m *module, start, end int) {
	before, after := "(", "))"
	if m.language == LanguageLua {
		before, after = "", ")"
	}
	f.wrap(start, end, strings.TrimSuffix(m.call("done", before), ")"), after)
}
