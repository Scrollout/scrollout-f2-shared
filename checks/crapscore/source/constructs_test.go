package source_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// readText reads a text as a file with the name "a".
func readText(t *testing.T, kind source.Kind, text string) source.Output {
	t.Helper()
	output, err := source.Read(kind, source.Input{Path: "a", Content: []byte(text), First: 1, Recorder: "example"})
	if err != nil {
		t.Fatal(err)
	}
	return output
}

// wantConstructs compares each module as "<name> <complexity>", and then each refusal as "a:<line>: <construct>".
func wantConstructs(t *testing.T, kind source.Kind, text string, want ...string) {
	t.Helper()
	output := readText(t, kind, text)
	var got []string
	for _, module := range output.Modules {
		got = append(got, fmt.Sprintf("%s %d", module.Name, module.Complexity))
	}
	for _, refusal := range output.Refused {
		got = append(got, refusal.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q for\n%s", got, want, text)
	}
}

// "go vet" refuses a statement that nothing can reach. So the path is completed at the end of a body only if the body can end there.
func TestEndOfAGoFunction(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		body   string
		canEnd bool
	}{
		"endless loop":                          {"for {\n}", false},
		"loop with a condition":                 {"for a {\n}", true},
		"break of the loop":                     {"for {\n\tif a {\n\t\tbreak\n\t}\n}", true},
		"break of an inner loop":                {"for {\n\tfor {\n\t\tbreak\n\t}\n}", false},
		"break of an inner switch":              {"for {\n\tswitch {\n\tcase a:\n\t\tbreak\n\t}\n}", false},
		"label of the outer loop":               {"outer:\n\tfor {\n\t\tfor {\n\t\t\tbreak outer\n\t\t}\n\t}", true},
		"label of the inner loop":               {"outer:\n\tfor {\n\tinner:\n\t\tfor {\n\t\t\tbreak inner\n\t\t}\n\t}", false},
		"continue":                              {"for {\n\tcontinue\n}", false},
		"break inside a function without name":  {"for {\n\tfunc() {\n\t\tfor {\n\t\t\tbreak\n\t\t}\n\t}()\n}", false},
		"block with a return":                   {"{\n\treturn\n}", false},
		"block without a return":                {"{\n\tb()\n}", true},
		"if with two ends":                      {"if a {\n\treturn\n} else {\n\tpanic(1)\n}", false},
		"if without else":                       {"if a {\n\treturn\n}", true},
		"else if without else":                  {"if a {\n\treturn\n} else if b() {\n\treturn\n}", true},
		"if with one end":                       {"if a {\n\tb()\n} else {\n\treturn\n}", true},
		"switch with a default":                 {"switch {\ncase a:\n\treturn\ndefault:\n\treturn\n}", false},
		"switch without a default":              {"switch {\ncase a:\n\treturn\n}", true},
		"switch with a break":                   {"switch {\ncase a:\n\tif b() {\n\t\tbreak\n\t}\n\treturn\ndefault:\n\treturn\n}", true},
		"select":                                {"select {\ncase <-c:\n\treturn\n}", false},
		"select with a branch that goes on":     {"select {\ncase <-c:\n\treturn\ncase <-d:\n}", true},
		"jump backwards":                        {"start:\n\tb()\n\tgoto start", false},
		"call of a function with the name exit": {"exit()", true},
	} {
		text := string(readText(t, source.KindGo, "package a\n\nfunc F() {\n"+test.body+"\n}\n").Text)
		if strings.HasSuffix(text, "; crapFrame1.Done() }\n") != test.canEnd {
			t.Errorf("%s: want a completed path at the end: %t, got\n%s", name, test.canEnd, text)
		}
	}
}

func TestPythonMatch(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"match a:\n    case 1:\n        b()\n":                                                               "<main> 2",
		"match a,:\n    case (1,):\n        b()\n":                                                           "<main> 2",
		"match a:\n    case _:\n        b()\n":                                                               "<main> 1",
		"match a, b:\n    case 1, 2:\n        b()\n    case _:\n        c()\n":                               "<main> 2",
		"match(a):\n    case 1 if b:\n        b()\n    case 2 | 3:\n        c()\n    case d:\n        d()\n": "<main> 4",
		"match a:\n    case _ if b:\n        b()\n    case c if c:\n        c()\n":                           "<main> 5",
		"match a:\n    # No branch.\nb()\n":                                                                  "a:1: syntax fault",
	} {
		wantConstructs(t, source.KindPython, text, want)
	}
}

// The parser of PL/pgSQL knows only the types of PostgreSQL. A function with other types is correct too.
func TestPLpgSQLWithOwnTypes(t *testing.T) {
	t.Parallel()
	const (
		variable = "begin if a is null then return; end if; end"
		field    = "begin a.name := 'x'; if a.name = 'b' or a.size = 1 then return; end if; end"
		declared = "declare x text; begin select a.name into x; if x = 'b' then return; end if; end"
	)
	for _, test := range []struct{ signature, body, want string }{
		{"function f(a kind) returns void", variable, "f 2"},
		{"function f(a app.kind, b int) returns void", variable, "f 2"},
		{"function f(a app.things.name%type) returns void", variable, "f 2"},
		{"function f(variadic a app.kind[]) returns void", variable, "f 2"},
		{"function app.f(a app.kind) returns void", field, "app.f 3"},
		{"function f(a app.kind, b pg_catalog.int4, c kind, d app.kind[]) returns void", field, "f 3"},
		{"function f(a app.kind) returns void", declared, "f 2"},
		{"procedure f(a app.kind)", field, "f 3"},
		// The other type does not hide a fault in the body.
		{"function f(a app.kind) returns void", "begin if a then; end", "a:1: syntax fault"},
	} {
		wantConstructs(t, source.KindSQL, "create "+test.signature+" language plpgsql as $$ "+test.body+" $$;\n", test.want)
	}
}

func TestProgramsOfAwk(t *testing.T) {
	t.Parallel()
	for command, want := range map[string][]string{
		"awk 'a && b' list":                     {"<main> 1", "<script 1> 3"},
		"awk -F : -v b=1 'a' list":              {"<main> 1", "<script 1> 2"},
		"awk -v b=1 -e 'a' -e 'a || b' list":    {"<main> 1", "<script 1> 2", "<script 2> 3"},
		"find . -name list -exec awk 'a' {} +":  {"<main> 1", "<script 1> 2"},
		"awk -f program.awk list":               {"<main> 1"},
		"awk -F : -f program.awk 'name a' list": {"<main> 1"},
		"command -v awk sed":                    {"<main> 1"},
		"awk":                                   {"<main> 1"},
		"awk -e":                                {"<main> 1"},
		"awk --source='a' list":                 {"a:1: --source= has no rule"},
	} {
		wantConstructs(t, source.KindShell, command+"\n", want...)
	}
}

// A program text in a pipe is refused only if it is in this file.
func TestProgramTextFromAnotherCommand(t *testing.T) {
	t.Parallel()
	const fault = "a:1: program text from another command for "
	for command, want := range map[string]string{
		"echo 'a || b' | sh":             fault + "sh has no rule",
		"printf '%s\\n' 'a || b' | bash": fault + "bash has no rule",
		"cat <<END | sh\na || b\nEND":    fault + "sh has no rule",
		"cat <<<'a || b' | sh":           fault + "sh has no rule",
		"(cd /tmp && echo a) | sh":       fault + "sh has no rule",
		". <(echo a)":                    fault + ". has no rule",
		"echo a | python3":               "a:1: program text for another interpreter: python3",
		"curl --silent address | sh":     "<main> 1",
		"cat <program.sh | sh":           "<main> 1",
		"cat <<<\"${text}\" | sh":        "<main> 1",
		"echo \"${text}\" | sh":          "<main> 1",
		"printf '%s\\n' \"$1\" | sh":     "<main> 1",
		". <(curl --silent address)":     "<main> 1",
	} {
		wantConstructs(t, source.KindShell, command+"\n", want)
	}
}
