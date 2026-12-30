// Command mutationsummary prints a summary in Markdown from the output of the mutation check, for the summary page of a run on GitHub:
// mutationsummary <title> [<folder of the module>] < <log file>
// On GitHub, each place is a link to its line.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// addressOf gives the address of the files of a module on GitHub. Without the settings of GitHub, it is empty.
func addressOf(folder string, setting func(name string) string) string {
	repository := setting("GITHUB_REPOSITORY")
	if repository == "" {
		return ""
	}
	address := setting("GITHUB_SERVER_URL") + "/" + repository + "/blob/" + setting("GITHUB_SHA") + "/"
	if folder != "" {
		address += folder + "/"
	}
	return address
}

func run(arguments []string, setting func(name string) string, log io.Reader, out io.Writer) error {
	if len(arguments) < 1 || len(arguments) > 2 {
		return errors.New("use: mutationsummary <title> [<folder of the module>] < <log file>")
	}
	content, err := io.ReadAll(log)
	if err != nil {
		return err
	}
	files := addressOf(strings.Join(arguments[1:], ""), setting)
	_, err = io.WriteString(out, read(string(content), files).text(arguments[0]))
	return err
}

// result is what the log says.
type result struct {
	killed, efficacy string
	missed, endless  int
	// Rows of the table with the changes that no test noticed.
	rows, faults strings.Builder
}

func read(log, files string) *result {
	change := regexp.MustCompile(`^ *(LIVED|NOT COVERED) `)
	endless := regexp.MustCompile(`^ *(RUN )?TIMED OUT `)
	fault := regexp.MustCompile(`^ERROR|below .*threshold`)
	found := &result{}
	for line := range strings.Lines(log) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case change.MatchString(line):
			found.missed++
			_, _ = found.rows.WriteString(row(line, files))
		case endless.MatchString(line):
			found.endless++
		case strings.HasPrefix(line, "Killed: "):
			found.killed, _, _ = strings.Cut(strings.TrimPrefix(line, "Killed: "), ",")
		case strings.HasPrefix(line, "Test efficacy: "):
			found.efficacy, _, _ = strings.Cut(strings.TrimPrefix(line, "Test efficacy: "), " ")
		case fault.MatchString(line):
			_, _ = found.faults.WriteString(line + "\n")
		default:
			// The progress of the check, and other steps.
		}
	}
	return found
}

// row gives the line of the table for one change. A line of the log without a place gives none.
func row(line, files string) string {
	parts := regexp.MustCompile(`(?P<kind>[A-Z]+_[A-Z_]+) at (?P<file>[^ :]+):(?P<line>\d+):\d+`).FindStringSubmatch(line)
	if parts == nil {
		return ""
	}
	kind, place := parts[1], parts[2]+":"+parts[3]
	if files != "" {
		place = "[" + place + "](" + files + parts[2] + "#L" + parts[3] + ")"
	}
	meaning := map[string]string{
		"CONDITIONALS_NEGATION": "The opposite condition, e.g. `==` → `!=`",
		"CONDITIONALS_BOUNDARY": "The limit itself, e.g. `<` → `<=`",
		"INVERT_LOGICAL":        "`&&` ↔ `\\|\\|`",
	}
	if text, isKnown := meaning[kind]; isKnown {
		kind = text
	}
	return "| " + place + " | " + kind + " |\n"
}

func (r *result) text(title string) string {
	sign := "❌ "
	if r.killed != "" && r.faults.Len() == 0 {
		sign = "✅ "
	}
	text := "## " + sign + title + "\n\n" + r.table()
	if r.rows.Len() > 0 {
		text += "\n### No test noticed these changes\n\n| Place | Change |\n|---|---|\n" + r.rows.String()
	}
	if r.faults.Len() > 0 {
		text += "\n```text\n" + r.faults.String() + "```\n"
	}
	return text
}

func (r *result) table() string {
	if r.killed == "" {
		return "The check stopped before its end. See the log of the job.\n"
	}
	if r.killed == "0" && r.missed == 0 && r.endless == 0 {
		return "No condition changed, so there was nothing to check.\n"
	}
	text := "The check changes one condition of the code at a time. Then a test must fail.\n\n" +
		"| Result | Changes |\n|---|---|\n| ✅ A test failed | " + r.killed + " |\n"
	if r.endless > 0 {
		text += fmt.Sprintf("| ✅ The tests did not end | %d |\n", r.endless)
	}
	sign := "✅"
	if r.missed > 0 {
		sign = "⚠️"
	}
	return text + fmt.Sprintf("| %s No test noticed it | %d |\n\nNoticed: **%s**. The limit is 80 %%.\n", sign, r.missed, r.efficacy)
}
