package source

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/sqlc-dev/oliphant"
	"github.com/sqlc-dev/oliphant/parser"
)

// sqlText is a text with SQL: the complete file, the body of a function, or one query of a function.
type sqlText struct {
	content string
	// first is the line of the file for the first line of the text.
	first int
}

// line gives the line of the file for an offset in bytes.
func (t sqlText) line(offset int) int {
	return t.first + strings.Count(t.content[:min(max(offset, 0), len(t.content))], "\n")
}

type sqlReader struct{ file *file }

var (
	sqlCommand   = regexp.MustCompile(`(?m)^\\.*$`)
	sqlCondition = regexp.MustCompile(`(?m)^\\(if|elif)\b`)
)

func readSQL(input Input) Output {
	f := newFile(input, LanguageSQL)
	content := string(input.Content)
	// A command of psql is not SQL. Its line stays, so the next lines keep their numbers.
	for _, place := range sqlCondition.FindAllStringIndex(content, -1) {
		f.refuseUnknown(sqlText{content, 1}.line(place[0]), content[place[0]:place[1]])
	}
	text := sqlText{sqlCommand.ReplaceAllString(content, ""), 1}
	sqlReader{f}.read(text, nil)
	return f.output()
}

// read reads each statement of a text. Outside a function, the module is nil, and only the functions and the blocks count.
func (r sqlReader) read(text sqlText, m *module) {
	tree, err := oliphant.Parse(text.content)
	if err != nil {
		r.file.refuse(text.line(sqlOffset(text.content, err)), SyntaxFault)
		return
	}
	for _, statement := range tree.GetStmts() {
		start := int(statement.GetStmtLocation())
		end := len(text.content)
		if length := int(statement.GetStmtLen()); length > 0 {
			end = start + length
		}
		start += sqlSpace(text.content[start:])
		inner := sqlText{text.content[start:max(start, end)], text.line(start)}
		switch {
		case statement.GetStmt().GetDoStmt() != nil:
			r.block(inner, statement.GetStmt().GetDoStmt(), text)
		case statement.GetStmt().GetCreateFunctionStmt() != nil:
			r.function(inner, statement.GetStmt().GetCreateFunctionStmt(), text)
		case m != nil:
			r.walk(m, statement, text)
		default:
		}
	}
}

// sqlOffset gives the offset in bytes of a syntax fault. The parser counts characters, from 1.
func sqlOffset(content string, err error) int {
	fault, isFound := errors.AsType[*parser.Error](err)
	if !isFound {
		return 0
	}
	characters := 0
	for offset := range content {
		characters++
		if characters >= fault.Cursorpos {
			return offset
		}
	}
	return len(strings.TrimRight(content, " \t\n"))
}

var sqlIgnored = regexp.MustCompile(`^(\s+|--[^\n]*|/\*(?s:.*?)\*/)+`)

// sqlSpace gives the length of the spaces and the comments before a statement.
func sqlSpace(content string) int { return len(sqlIgnored.FindString(content)) }

// sqlRoutine is the language and the body of a function or of a block.
type sqlRoutine struct {
	language string
	// body is empty for a function with "RETURN" or "BEGIN ATOMIC".
	body sqlText
}

func routineOf(options []*oliphant.Node, language string, text sqlText) sqlRoutine {
	routine := sqlRoutine{language: language}
	for _, option := range options {
		element := option.GetDefElem()
		switch element.GetDefname() {
		case "language":
			routine.language = strings.ToLower(element.GetArg().GetString_().GetSval())
		case "as":
			// A function has a list, because one in C has two texts. A block has one text.
			body := element.GetArg().GetString_()
			if items := element.GetArg().GetList().GetItems(); len(items) > 0 {
				body = items[0].GetString_()
			}
			routine.body = sqlText{body.GetSval(), text.line(int(element.GetArgLocation()))}
		default:
		}
	}
	return routine
}

func (r sqlReader) block(statement sqlText, node *oliphant.DoStmt, text sqlText) {
	m := r.file.script(LanguageSQL, statement.first)
	r.routine(m, routineOf(node.GetArgs(), "plpgsql", text), statement.content)
}

func (r sqlReader) function(statement sqlText, node *oliphant.CreateFunctionStmt, text sqlText) {
	names := make([]string, 0, len(node.GetFuncname()))
	for _, name := range node.GetFuncname() {
		names = append(names, name.GetString_().GetSval())
	}
	m := r.file.module(strings.Join(names, "."), statement.first)
	if body := node.GetSqlBody(); body != nil {
		r.walk(m, body, text)
		return
	}
	r.routine(m, routineOf(node.GetOptions(), "sql", text), statement.content)
}

// routine reads a body that is a text.
func (r sqlReader) routine(m *module, routine sqlRoutine, statement string) {
	switch routine.language {
	case "sql":
		r.read(routine.body, m)
	case "plpgsql":
		plpgsqlReader{r, routine.body}.read(m, statement)
	case "c", "internal":
		// The body is only the name of a function in another program.
	default:
		r.file.refuse(routine.body.first, shellOtherProgram+routine.language)
	}
}

// walk adds each decision of a statement or of an expression.
func (r sqlReader) walk(m *module, tree any, text sqlText) {
	walkTree(reflect.ValueOf(tree), func(part reflect.Value) bool {
		return r.part(m, part.Addr().Interface(), text)
	})
}

// part adds the decision of one part. It gives false if the walk must not go on to its inner parts.
func (r sqlReader) part(m *module, part any, text sqlText) bool {
	switch part := part.(type) {
	case *oliphant.CreateFunctionStmt, *oliphant.DoStmt:
		return false
	case *oliphant.BoolExpr:
		// "NOT" has one part.
		repeatCondition(m, len(part.GetArgs())-1)
	case *oliphant.CoalesceExpr:
		repeatCondition(m, len(part.GetArgs())-1)
	case *oliphant.CaseExpr:
		_ = m.decision(casesOf(len(part.GetArgs()))...)
	case *oliphant.MergeStmt:
		r.file.refuseUnknown(text.line(int(part.GetRelation().GetLocation())), "MERGE")
		return false
	case *oliphant.OnConflictClause:
		r.file.refuseUnknown(text.line(int(part.GetLocation())), "ON CONFLICT")
	case *oliphant.WithClause:
		if part.GetRecursive() {
			r.file.refuseUnknown(text.line(int(part.GetLocation())), "WITH RECURSIVE")
		}
	default:
		r.other(part, text)
	}
	return true
}

// other refuses a default value inside a query, and each part that is not in sqlNeutral.
func (r sqlReader) other(part any, text sqlText) {
	switch part := part.(type) {
	case *oliphant.JsonBehavior:
		if part.GetBtype() == oliphant.JsonBehaviorType_JSON_BEHAVIOR_DEFAULT {
			r.file.refuseUnknown(text.line(int(part.GetLocation())), "DEFAULT of a JSON function")
		}
	case *oliphant.RangeTableFuncCol:
		if part.GetColdefexpr() != nil {
			r.file.refuseUnknown(text.line(int(part.GetLocation())), "DEFAULT of XMLTABLE")
		}
	default:
		name := reflect.TypeOf(part).Elem().Name()
		if name != "Node" && !strings.HasPrefix(name, "Node_") && !strings.HasSuffix(name, "Stmt") && !slices.Contains(sqlNeutral(), name) {
			r.file.refuseUnknown(text.first, name)
		}
	}
}

func repeatCondition(m *module, count int) {
	for range count {
		_ = m.condition()
	}
}

// casesOf gives the outcomes of a CASE. Without "ELSE", the implicit default is an outcome too.
func casesOf(count int) []string {
	outcomes := make([]string, 0, count+1)
	for index := range count {
		outcomes = append(outcomes, outcomeOfBranch(index))
	}
	return append(outcomes, outcomeDefault)
}

// sqlNeutral has each part of a statement that decides nothing itself. A statement has a name with "Stmt" at its end.
func sqlNeutral() []string {
	return []string{
		// Values, names, types, and lists.
		"List", "String", "Integer", "Float", "Boolean", "BitString", "A_Const", "A_Star", "ColumnRef", "ParamRef", "TypeName", "TypeCast",
		"A_Const_Ival", "A_Const_Fval", "A_Const_Boolval", "A_Const_Sval", "A_Const_Bsval",
		"RowExpr", "A_ArrayExpr", "A_Indices", "A_Indirection", "SetToDefault", "SQLValueFunction", "CurrentOfExpr", "MultiAssignRef",
		// Operators and calls. Each one evaluates all its arguments.
		"A_Expr", "CaseWhen", "NullTest", "BooleanTest", "MinMaxExpr", "CollateClause", "FuncCall", "NamedArgExpr", "GroupingFunc", "SubLink",
		// Clauses of a query.
		"ResTarget", "RangeVar", "RangeSubselect", "RangeFunction", "RangeTableSample", "RangeTableFunc", "JoinExpr", "Alias", "IntoClause",
		"SortBy", "WindowDef", "GroupingSet", "LockingClause", "CommonTableExpr", "CTESearchClause", "CTECycleClause", "InferClause",
		"ReturningClause", "ReturningOption", "IndexElem",
		// XML and JSON.
		"XmlExpr", "XmlSerialize", "JsonFormat", "JsonReturning", "JsonOutput", "JsonValueExpr", "JsonParseExpr", "JsonScalarExpr",
		"JsonSerializeExpr", "JsonIsPredicate", "JsonArgument", "JsonFuncExpr", "JsonKeyValue", "JsonObjectConstructor",
		"JsonArrayConstructor", "JsonArrayQueryConstructor", "JsonAggConstructor", "JsonObjectAgg", "JsonArrayAgg", "JsonTable",
		"JsonTableColumn", "JsonTablePathSpec",
		// Parts of a statement that changes the objects of a database.
		"DefElem", "ColumnDef", "Constraint", "RoleSpec", "AccessPriv", "ObjectWithArgs", "FunctionParameter", "AlterTableCmd",
		"TableLikeClause", "PartitionSpec", "PartitionElem", "PartitionBoundSpec", "PartitionRangeDatum", "PartitionCmd",
		"SinglePartitionSpec", "CreateOpClassItem", "VacuumRelation", "PublicationObjSpec", "PublicationTable", "StatsElem",
		"TriggerTransition", "ATAlterConstraint", "CallContext", "InlineCodeBlock",
	}
}
