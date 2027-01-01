// Command sqltext finds SQL text in the files of all languages. A query belongs in a .sql file.
// It reads the names of the files from its input: git ls-files | sqltext
//
// It has no list of statements to compare with. At each word that can start a statement, the grammar of PostgreSQL 18
// tries to read one. So it needs no knowledge about the language of the file, and it finds SQL in comments too.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	pgquery "github.com/sqlc-dev/oliphant"
	"github.com/sqlc-dev/oliphant/parser"
)

// finding is the start of a statement in a file.
type finding struct {
	line int
	text string
}

func main() { os.Exit(start(os.Stdin, os.Stderr)) }

// start gives the exit code.
func start(names io.Reader, report io.Writer) int {
	found, err := check(names, report)
	if err != nil {
		_, _ = fmt.Fprintln(report, err)
	}
	if err != nil || found > 0 {
		return 1
	}
	return 0
}

// check gives the number of places with SQL. A long statement can count more than once.
func check(names io.Reader, report io.Writer) (int, error) {
	found, files := 0, 0
	lines := bufio.NewScanner(names)
	for lines.Scan() {
		content, err := os.ReadFile(lines.Text())
		if err != nil {
			return found, err
		}
		files++
		for _, statement := range find(string(content)) {
			found++
			if _, err := fmt.Fprintf(report, "%s:%d: SQL text, write it in a .sql file: %.60q\n", lines.Text(), statement.line, statement.text); err != nil {
				return found, err
			}
		}
	}
	if files == 0 {
		return found, errors.New("no file to check")
	}
	return found, lines.Err()
}

func find(content string) []finding {
	var all []finding
	next := 0
	// unescaped keeps the length, so each place stays the same.
	unescaped := strings.NewReplacer(`\n`, "  ", `\r`, "  ", `\t`, "  ", `\"`, ` "`)
	content = unescaped.Replace(content)
	// firstWords are the words that can start a statement of PostgreSQL. ABORT and END are not in it: they are other words for
	// ROLLBACK and COMMIT, and many languages use them.
	firstWords := regexp.MustCompile(`(?i)\b(?:alter|analyze|begin|call|checkpoint|close|cluster|comment|commit|copy|create|deallocate|` +
		`declare|delete|discard|do|drop|execute|explain|fetch|grant|import|insert|listen|load|lock|merge|move|notify|prepare|reassign|` +
		`refresh|reindex|release|reset|revoke|rollback|savepoint|security|select|set|show|start|table|truncate|unlisten|update|vacuum|` +
		`values|with)\b`)
	// inserted are the values that a language puts into a text, e.g. ${name} or {{ .name }}.
	inserted := regexp.MustCompile(`\$\{[^{}]*\}|\{\{[^{}]*\}\}|%[sdvq]`)
	for _, word := range firstWords.FindAllStringIndex(content, -1) {
		if word[0] < next {
			continue
		}
		length := statementLength(content[word[0]:], content[word[0]:word[1]], inserted)
		if length > 0 {
			next = word[0] + length
			all = append(all, finding{1 + strings.Count(content[:word[0]], "\n"), content[word[0]:next]})
		}
	}
	return all
}

// statementLength gives 0 if no statement starts here. It tries each place where the text can end, the nearest one first.
func statementLength(content, word string, inserted *regexp.Regexp) int {
	// longest is the longest statement that the check reads.
	const longest = 4000
	content = content[:min(len(content), longest)]
	// limits are the characters that can end a text in a file.
	const limits = "\"'`;\n)"
	for end := range len(content) + 1 {
		if end < len(content) && !strings.Contains(limits, content[end:end+1]) {
			continue
		}
		text := inserted.ReplaceAllString(content[:end], "x")
		tree, err := pgquery.Parse(text)
		if err == nil && isStatement(tree, word) {
			return end
		}
		if err != nil && isWrongBeforeItsEnd(err, text) {
			return 0
		}
	}
	return 0
}

// isWrongBeforeItsEnd says that no longer text can be correct either. An open quotation can still end later.
func isWrongBeforeItsEnd(err error, text string) bool {
	fault, found := errors.AsType[*parser.Error](err)
	if !found || fault.Cursorpos <= 0 || strings.Contains(fault.Message, "unterminated") {
		return false
	}
	characters := []rune(text)
	if fault.Cursorpos > len(characters) {
		return false
	}
	// The last word can be incomplete.
	return strings.ContainsAny(string(characters[fault.Cursorpos-1:]), " \n")
}

// isStatement leaves out normal sentences that are correct SQL too, e.g. "select a domain" or "show details".
// In upper case, they count as SQL.
func isStatement(tree *pgquery.ParseResult, word string) bool {
	if len(tree.GetStmts()) == 0 {
		return false
	}
	if word == strings.ToUpper(word) {
		return true
	}
	if word = strings.ToLower(word); word == "table" || word == "values" {
		return false
	}
	statement := tree.GetStmts()[0].GetStmt()
	if query := statement.GetSelectStmt(); query != nil {
		return isQuery(query)
	}
	_, kind, _ := strings.Cut(fmt.Sprintf("%T", statement.GetNode()), "Node_")
	// sentences are the statements that can also be a normal sentence, e.g. "show details", "close it" or "begin".
	sentences := []string{
		"CheckPoint", "ClosePortal", "Cluster", "Deallocate", "Discard", "Execute", "Fetch", "Listen", "Load", "Lock", "Notify", "Reindex", "Repack",
		"Transaction", "Unlisten", "Vacuum", "VariableSet", "VariableShow",
	}
	return !slices.Contains(sentences, strings.TrimSuffix(kind, "Stmt"))
}

// isQuery says that the query reads a table, or that its first value is a call or a fixed value.
func isQuery(query *pgquery.SelectStmt) bool {
	if len(query.GetTargetList()) == 0 {
		return false
	}
	value := query.GetTargetList()[0].GetResTarget().GetVal()
	return len(query.GetFromClause()) > 0 || value.GetFuncCall() != nil || value.GetAConst() != nil || value.GetTypeCast() != nil
}
