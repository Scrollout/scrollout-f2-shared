package source

import (
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sqlc-dev/oliphant"
	"github.com/sqlc-dev/oliphant/parser"
)

// plpgsqlReader reads the body of one function or of one block.
type plpgsqlReader struct {
	sqlReader

	body sqlText
}

// read adds the decisions of the body. The statement is the complete one, because the parser needs the names of the parameters.
func (r plpgsqlReader) read(m *module, statement string) {
	result, err := oliphant.ParsePlPgSqlToJSON(statement)
	for _, kind := range []string{"text", "record"} {
		if err != nil {
			result, err = parseWithType(statement, kind, err)
		}
	}
	var tree any
	if err == nil {
		tree, err = plpgsqlTree(result)
	}
	if err != nil {
		r.file.refuse(r.line(plpgsqlLine(err)), SyntaxFault)
		return
	}
	r.walk(m, tree, r.body.first)
}

// plpgsqlSpecial has the special variables of a trigger, e.g. TG_OP. The parser writes "{}}" for each one, and this is not JSON.
var plpgsqlSpecial = regexp.MustCompile(`(\{\}\},)+`)

func plpgsqlTree(result string) (any, error) {
	var tree any
	if json.Unmarshal([]byte(result), &tree) == nil {
		return tree, nil
	}
	// They come before each text of the function, so the first place is the correct one.
	if place := plpgsqlSpecial.FindStringIndex(result); place != nil {
		result = result[:place[0]] + result[place[1]:]
	}
	err := json.Unmarshal([]byte(result), &tree)
	return tree, err
}

// line gives the line of the file for a line of the body, from 1.
func (r plpgsqlReader) line(number int) int { return r.body.first + max(number, 1) - 1 }

var plpgsqlNear = regexp.MustCompile(`near line (\d+)$`)

func plpgsqlLine(err error) int {
	fault, isFound := errors.AsType[*parser.Error](err)
	if !isFound {
		return 1
	}
	place := plpgsqlNear.FindStringSubmatch(fault.Context)
	if place == nil {
		return 1
	}
	number, _ := strconv.Atoi(place[1])
	return number
}

// parseWithType replaces the types of the parameters and of the result. The parser has only a list of the types of PostgreSQL, so it
// refuses a correct function with an own type. A text can stand in a list of several targets, and a record can have fields.
// Without a function, or if the result is wrong too, it gives an error.
func parseWithType(statement, kind string, fault error) (string, error) {
	tree, err := oliphant.Parse(statement)
	if err != nil {
		return "", err
	}
	function := tree.GetStmts()[0].GetStmt().GetCreateFunctionStmt()
	if function == nil {
		return "", fault
	}
	for _, node := range function.GetParameters() {
		parameter := node.GetFunctionParameter()
		replaceType(parameter.GetArgType(), kind)
		// The parser does not know the arrays of all types.
		if parameter.GetMode() == oliphant.FunctionParameterMode_FUNC_PARAM_VARIADIC {
			parameter.Mode = oliphant.FunctionParameterMode_FUNC_PARAM_IN
		}
	}
	replaceType(function.GetReturnType(), kind)
	changed, err := oliphant.Deparse(tree)
	if err != nil {
		return "", err
	}
	return oliphant.ParsePlPgSqlToJSON(changed)
}

var plpgsqlSpecialType = regexp.MustCompile(`^(record|trigger|event_trigger|void|any.*)$`)

// replaceType keeps a type with a special meaning. A record replaces only a type with its own schema, or the type of a column.
func replaceType(kind *oliphant.TypeName, name string) {
	names := kind.GetNames()
	if len(names) == 0 || plpgsqlSpecialType.MatchString(names[len(names)-1].GetString_().GetSval()) {
		return
	}
	isOwn := kind.GetPctType() || len(names) > 1 && names[0].GetString_().GetSval() != "pg_catalog"
	if len(kind.GetArrayBounds()) > 0 {
		name = "text"
	}
	if name == "text" || isOwn {
		kind.Names, kind.PctType, kind.Typmods = []*oliphant.Node{oliphant.MakeStrNode(name)}, false, nil
	}
}

// walk adds each decision of the tree. It has one object for each part: {"PLpgSQL_stmt_if": {"lineno": 3, "cond": ...}}.
func (r plpgsqlReader) walk(m *module, tree any, line int) {
	if list, isList := tree.([]any); isList {
		for _, element := range list {
			r.walk(m, element, line)
		}
	}
	object, _ := tree.(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(object)) {
		// The target of a statement repeats the complete variable. The list of the variables has it too.
		if key == "var" || key == "target" {
			continue
		}
		inner := line
		if name, isPart := strings.CutPrefix(key, "PLpgSQL_"); isPart {
			fields, _ := object[key].(map[string]any)
			if number, hasLine := fields["lineno"].(float64); hasLine {
				inner = r.line(int(number))
			}
			r.part(m, name, fields, inner)
		}
		r.walk(m, object[key], inner)
	}
}

// part adds the decision of one part of the tree.
func (r plpgsqlReader) part(m *module, name string, fields map[string]any, line int) {
	switch name {
	case "stmt_if", "if_elsif", "stmt_while":
		_ = m.condition()
	case "stmt_exit":
		if fields["cond"] != nil {
			_ = m.condition()
		}
	case "stmt_case":
		clauses, _ := fields["case_when_list"].([]any)
		_ = m.decision(casesOf(len(clauses))...)
	case "stmt_fori", "stmt_fors", "stmt_forc", "stmt_dynfors", "stmt_foreach_a", "exception":
		_ = m.decision(outcomeEntered, outcomeNext)
	case "stmt_assert":
		r.file.refuseUnknown(line, "ASSERT")
	case "expr":
		query, _ := fields["query"].(string)
		mode, _ := fields["parseMode"].(float64)
		r.expression(m, sqlText{query, line}, int(mode))
	case "rec":
		r.record(m, fields)
	default:
		r.neutral(name, line)
	}
}

func (r plpgsqlReader) neutral(name string, line int) {
	if !slices.Contains(plpgsqlNeutral(), name) {
		r.file.refuseUnknown(line, name)
	}
}

// plpgsqlNeutral has each part that decides nothing itself.
func plpgsqlNeutral() []string {
	return []string{
		"function", "stmt_block", "exception_block", "condition", "case_when", "stmt_loop", "stmt_assign", "stmt_return",
		"stmt_return_next", "stmt_return_query", "stmt_raise", "raise_option", "stmt_execsql", "stmt_dynexecute", "stmt_getdiag", "diag_item",
		"stmt_open", "stmt_fetch", "stmt_close", "stmt_perform", "stmt_call", "stmt_commit", "stmt_rollback",
		"var", "row", "recfield", "type",
	}
}

// The parser says what the text of an expression is. Each other number is an assignment.
const (
	plpgsqlStatement  = 0
	plpgsqlType       = 1
	plpgsqlExpression = 2
)

func (r plpgsqlReader) expression(m *module, text sqlText, mode int) {
	switch mode {
	case plpgsqlStatement:
		r.sqlReader.read(text, m)
	case plpgsqlType:
	case plpgsqlExpression:
		r.value(m, text.content, text.first)
	default:
		// The target can have an expression too, e.g. in "a[coalesce(i, 1)] := 2".
		tokens := plpgsqlTokens(text.content)
		index := slices.IndexFunc(tokens, func(token plpgsqlToken) bool { return token.depth == 0 && token.isAssignment() })
		if index < 0 {
			r.file.refuse(text.first, SyntaxFault)
			return
		}
		target := text.content[:tokens[index].start]
		if strings.Contains(target, "[") {
			r.value(m, target, text.first)
		}
		r.value(m, text.content[tokens[index].end:], text.first+strings.Count(target, "\n"))
	}
}

// value reads an expression. Alone, it is not a statement.
func (r plpgsqlReader) value(m *module, expression string, line int) {
	r.sqlReader.read(sqlText{"select " + expression, line}, m)
}

// record reads the initial value of a variable with the type "record", because the tree does not have it.
func (r plpgsqlReader) record(m *module, fields map[string]any) {
	name, _ := fields["refname"].(string)
	number, _ := fields["lineno"].(float64)
	tokens := plpgsqlTokens(r.body.content)
	for index, token := range tokens {
		isDeclared := index+1 < len(tokens) && token.line == int(number) && strings.EqualFold(strings.Trim(token.text, `"`), name)
		// A loop declares its variable too. It has no initial value.
		if !isDeclared || strings.EqualFold(tokens[index+1].text, "in") || tokens[index+1].text == "," {
			continue
		}
		rest := tokens[index+1:]
		end := slices.IndexFunc(rest, func(token plpgsqlToken) bool { return token.text == ";" })
		start := slices.IndexFunc(rest, plpgsqlToken.isAssignment)
		if start >= 0 && start < end {
			r.value(m, r.body.content[rest[start].end:rest[end].start], r.line(int(number)))
		}
		return
	}
}

// plpgsqlToken is one word or sign. Its depth counts the open brackets and parentheses before it.
type plpgsqlToken struct {
	text                    string
	start, end, line, depth int
}

func (t plpgsqlToken) isAssignment() bool {
	return t.text == ":=" || t.text == "=" || strings.EqualFold(t.text, "default")
}

// plpgsqlTokens gives no token for a text that the parser refuses.
func plpgsqlTokens(content string) []plpgsqlToken {
	result, err := oliphant.Scan(content)
	if err != nil {
		return nil
	}
	var tokens []plpgsqlToken
	depth := 0
	for _, part := range result.GetTokens() {
		token := plpgsqlToken{start: int(part.GetStart()), end: int(part.GetEnd())}
		token.text = content[token.start:token.end]
		token.line = 1 + strings.Count(content[:token.start], "\n")
		if token.text == ")" || token.text == "]" {
			depth--
		}
		token.depth = depth
		if token.text == "(" || token.text == "[" {
			depth++
		}
		tokens = append(tokens, token)
	}
	return tokens
}
