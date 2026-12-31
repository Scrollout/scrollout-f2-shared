package source

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// makeReader reads the recipes of a Makefile. Each recipe is one script.
type makeReader struct {
	file *file
	// recipe is nil outside a recipe. It is empty after the line with the target.
	recipe *shellText
	// isDefinition says that the line is between "define" and "endef".
	isDefinition bool
}

func readMake(input Input) Output {
	r := &makeReader{file: newFile(input, LanguageShell)}
	for number, line := range logicalLines(string(input.Content)) {
		r.line(number, line)
	}
	r.endRecipe()
	return r.file.output()
}

// logicalLines gives each line with the number of its first part. A backslash at the end of a line continues it.
func logicalLines(content string) func(yield func(int, string) bool) {
	return func(yield func(int, string) bool) {
		first, open := 1, ""
		lines := strings.Split(content, "\n")
		for index, line := range lines {
			if strings.HasSuffix(line, `\`) && index+1 < len(lines) {
				open += line + "\n"
				continue
			}
			if !yield(first, open+line) {
				return
			}
			first, open = index+2, ""
		}
	}
}

var (
	makeDirective  = regexp.MustCompile(`^ *(ifeq|ifneq|ifdef|ifndef)\b`)
	makeDefinition = regexp.MustCompile(`^ *((export|override|private) +)*[^\s=:?+!#]+\s*(:{0,3}|\?|\+|!)=`)
	makeSetting    = regexp.MustCompile(`^ *((export|override) +)*(SHELL|\.RECIPEPREFIX)\s*[:?+]*=\s*(\S*)`)
	makePrefix     = regexp.MustCompile(`^[@+\-\s]*`)
	makeDefine     = regexp.MustCompile(`^ *((export|override) +)*define\b`)
	makeEndef      = regexp.MustCompile(`^\s*endef\b`)
)

func (r *makeReader) line(number int, line string) {
	isRecipe := strings.HasPrefix(line, "\t") && r.recipe != nil
	switch {
	case r.isDefinition:
		r.isDefinition = !makeEndef.MatchString(line)
		r.refuseDecision(number, line)
	case isRecipe:
		r.addCommand(number, line[1:])
	case strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#"):
		// It can stand between two lines of a recipe.
	default:
		r.endRecipe()
		r.otherLine(number, line)
	}
}

// otherLine reads a line outside of a recipe. A decision there belongs to no script.
func (r *makeReader) otherLine(number int, line string) {
	if directive := makeDirective.FindStringSubmatch(line); directive != nil {
		r.file.refuseUnknown(number, directive[1])
		return
	}
	if setting := makeSetting.FindStringSubmatch(line); setting != nil {
		r.setting(number, setting[3], setting[4])
	}
	r.isDefinition = makeDefine.MatchString(line)
	if r.isDefinition || makeDefinition.MatchString(line) {
		r.refuseDecision(number, line)
		return
	}
	target, command, hasCommand := strings.Cut(line, ";")
	r.refuseDecision(number, target)
	if strings.Contains(target, ":") {
		r.recipe = &shellText{}
	}
	if hasCommand && r.recipe != nil {
		r.addCommand(number+strings.Count(target, "\n"), command)
	}
}

func (r *makeReader) setting(number int, name, value string) {
	if name == ".RECIPEPREFIX" {
		r.file.refuseUnknown(number, name)
		return
	}
	if program := path.Base(value); shellFamily(program) != familyShell && !strings.Contains(value, "$") {
		r.file.refuse(number, shellOtherProgram+program)
	}
}

// refuseDecision refuses a value of make with a decision of the shell, because a recipe with this value would hide it.
func (r *makeReader) refuseDecision(number int, line string) {
	text := &shellText{}
	r.expand(text, line, number)
	if shellHasDecision(text.String()) {
		r.file.refuseUnknown(number, "decision in a value of make")
	}
}

// addCommand adds one line of a recipe, without the signs of make in front of it.
func (r *makeReader) addCommand(number int, line string) {
	line = strings.ReplaceAll(line, "\\\n\t", "\\\n")
	if len(r.recipe.content) > 0 {
		r.recipe.addByte('\n', number)
	}
	r.expand(r.recipe, line[len(makePrefix.FindString(line)):], number)
}

func (r *makeReader) endRecipe() {
	if r.recipe != nil && len(bytes.TrimSpace(r.recipe.content)) > 0 {
		readShellText(r.file, r.recipe)
	}
	r.recipe = nil
}

// expand adds the text that make gives to the shell. "$$" is "$", "$(shell ...)" is a command of the shell, and each other value is a word.
func (r *makeReader) expand(text *shellText, line string, number int) {
	for line != "" {
		before, after, hasValue := strings.Cut(line, "$")
		text.add([]byte(before), number, "")
		number += strings.Count(before, "\n")
		if !hasValue || after == "" {
			return
		}
		if after[0] == '$' {
			text.addByte('$', number)
			line = after[1:]
			continue
		}
		value := makeValue(after)
		r.addValue(text, value, number)
		number += strings.Count(value, "\n")
		line = after[len(value):]
	}
}

// addValue adds one value of make. A decision of the shell inside another function than "shell", e.g. "foreach", is refused.
func (r *makeReader) addValue(text *shellText, value string, number int) {
	inner := value[min(1, len(value)-1):max(len(value)-1, 1)]
	if command, isShell := strings.CutPrefix(inner, "shell "); isShell {
		text.add([]byte("$("), number, "")
		r.expand(text, command, number)
		text.addByte(')', number)
		return
	}
	text.addValue(shellValue, number)
	if len(value) > 1 {
		r.refuseDecision(number, inner)
	}
}

// makeValue gives the part after "$": one character, or a text in parentheses with the inner ones.
func makeValue(text string) string {
	closing := map[byte]byte{'(': ')', '{': '}'}[text[0]]
	if closing == 0 {
		return text[:1]
	}
	depth := 0
	for index := range len(text) {
		switch text[index] {
		case text[0]:
			depth++
		case closing:
			depth--
		default:
		}
		if depth == 0 {
			return text[:index+1]
		}
	}
	return text
}

// dockerReader reads the instructions of a Dockerfile. Each RUN is one script.
type dockerReader struct {
	file  *file
	lines []string
	// next is the index of the next line.
	next int
}

func readDocker(input Input) Output {
	r := &dockerReader{file: newFile(input, LanguageShell), lines: strings.Split(string(input.Content), "\n")}
	for r.next < len(r.lines) {
		line := r.next + 1
		r.instruction(line, r.command())
	}
	return r.file.output()
}

var (
	dockerContinued = regexp.MustCompile(`\\[ \t]*$`)
	dockerEscape    = regexp.MustCompile(`(?i)^#\s*escape\s*=\s*[^\\\s]`)
	dockerWord      = regexp.MustCompile(`(?i)^\s*(?:ONBUILD\s+)?([a-z]+)\s*`)
	dockerOption    = regexp.MustCompile(`^(--[a-z-]+(=\S*)?|\\\n)\s*`)
	dockerDocument  = regexp.MustCompile(`<<(-?)(["']?)([a-zA-Z_][a-zA-Z0-9_.]*)`)
	dockerTexts     = regexp.MustCompile(`'[^']*'|"(\\.|[^"\\])*"|<<<`)
	dockerOnlyText  = regexp.MustCompile(`^<<-?["']?[a-zA-Z0-9_.]+["']?\s*$`)
)

// command reads one instruction with all its lines. Docker leaves out a comment and an empty line between them, so each one is only a
// continued line here.
func (r *dockerReader) command() string {
	if r.next == 0 && dockerEscape.MatchString(r.lines[0]) {
		r.file.refuseUnknown(1, "escape")
	}
	command := &strings.Builder{}
	isOpen := true
	for isOpen && r.next < len(r.lines) {
		line := r.lines[r.next]
		r.next++
		isEmpty := strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#")
		isOpen = dockerContinued.MatchString(line) || isEmpty && command.Len() > 0
		if isEmpty {
			line = `\`
		}
		_, _ = command.WriteString(dockerContinued.ReplaceAllString(line, `\`) + "\n")
	}
	return command.String()
}

func (r *dockerReader) instruction(line int, command string) {
	name := dockerWord.FindStringSubmatch(command)
	if name == nil {
		return
	}
	arguments := command[len(name[0]):]
	for option := dockerOption.FindString(arguments); option != ""; option = dockerOption.FindString(arguments) {
		arguments = arguments[len(option):]
	}
	first := line + strings.Count(command[:len(command)-len(arguments)], "\n")
	switch strings.ToUpper(name[1]) {
	case "RUN":
		r.run(line, first, arguments)
	case "COPY", "ADD":
		if text := r.documents(arguments); strings.HasPrefix(text, "#!") {
			r.file.refuseUnknown(line+1, "program text in "+strings.ToUpper(name[1]))
		}
	case "CMD", "ENTRYPOINT", "HEALTHCHECK":
		arguments = strings.TrimPrefix(strings.TrimSpace(arguments), "CMD")
		if shellHasDecision(cmp.Or(dockerList(arguments), arguments)) {
			r.file.refuseUnknown(line, "decision in "+strings.ToUpper(name[1]))
		}
	case "SHELL":
		r.shell(line, arguments)
	default:
	}
}

func (r *dockerReader) shell(line int, arguments string) {
	var words []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(arguments)), &words); err != nil || len(words) == 0 {
		r.file.refuse(line, SyntaxFault)
		return
	}
	if name := path.Base(words[0]); shellFamily(name) != familyShell {
		r.file.refuse(line, shellOtherProgram+name)
	}
}

// run adds the script of one RUN. Its line is the one of the word RUN.
func (r *dockerReader) run(line, first int, arguments string) {
	text := &shellText{}
	body := r.documents(arguments)
	switch list := dockerList(arguments); {
	case list != "":
		text.add([]byte(list), first, "")
	case dockerOnlyText.MatchString(arguments):
		// The last line is the end of the here-document.
		body = strings.TrimSuffix(body, "\n")
		text.add([]byte(body[:strings.LastIndex(body, "\n")+1]), first+1, "")
	default:
		text.add([]byte(arguments+body), first, "")
	}
	if name := shellFirstLine(text); name != "" && shellFamily(name) != familyShell {
		r.file.refuse(line, shellOtherProgram+name)
		return
	}
	if len(text.lines) > 0 {
		text.lines[0] = line
		readShellText(r.file, text)
	}
}

// dockerList gives the command of a list such as ["sh", "-c", "text"]. For a shell, its text is the script. Without a list, it is empty.
func dockerList(arguments string) string {
	var words []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(strings.ReplaceAll(arguments, "\\\n", ""))), &words); err != nil || len(words) == 0 {
		return ""
	}
	if len(words) == 3 && shellFamily(path.Base(words[0])) == familyShell && shellTextOption.MatchString(words[1]) {
		return words[2]
	}
	for index, word := range words {
		words[index] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	return strings.Join(words, " ")
}

// documents reads the here-documents of an instruction, with their last lines.
func (r *dockerReader) documents(arguments string) string {
	body := &strings.Builder{}
	// A sign inside quotes is only text, but the last word of a here-document can have quotes.
	code := dockerTexts.ReplaceAllStringFunc(arguments, func(text string) string {
		if strings.ContainsAny(text, " <\n") {
			return ""
		}
		return text
	})
	for _, document := range dockerDocument.FindAllStringSubmatch(code, -1) {
		isLast := false
		for !isLast && r.next < len(r.lines) {
			line := r.lines[r.next]
			r.next++
			_, _ = body.WriteString(line + "\n")
			if document[1] == "-" {
				line = strings.TrimLeft(line, "\t")
			}
			isLast = line == document[3]
		}
	}
	return body.String()
}

// yamlScript is the text of a script after its header.
type yamlScript struct {
	line int
	text []byte
}

var yamlLine = regexp.MustCompile(`(?m)^# line: (\d{1,9})$\n?`)

func readYAML(input Input) Output {
	f := newFile(input, LanguageShell)
	var scripts []yamlScript
	for _, script := range input.Scripts {
		place := yamlLine.FindSubmatchIndex(script.Content)
		if place == nil {
			f.refuse(1, "script "+script.Name+" without a line")
			continue
		}
		line, _ := strconv.Atoi(string(script.Content[place[2]:place[3]]))
		if name := shellFirstLine(newShellText(script.Content[:place[0]], 1)); name != "" && shellFamily(name) != familyShell {
			f.refuse(line, shellOtherProgram+name)
			continue
		}
		scripts = append(scripts, yamlScript{line, script.Content[place[1]:]})
	}
	slices.SortStableFunc(scripts, func(a, b yamlScript) int { return a.line - b.line })
	for _, script := range scripts {
		if len(bytes.TrimSpace(script.text)) > 0 {
			readShellText(f, newShellText(script.text, script.line))
		}
	}
	return f.output()
}

// ReadScripts gives the scripts of one YAML file, sorted by their number.
func ReadScripts(folder fs.FS, yamlPath string) ([]Script, error) {
	if err := Parameter("folder", folder != nil, "nil is not a value for it"); err != nil {
		return nil, err
	}
	if err := Parameter("path", yamlPath != "", "set a text"); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(folder, yamlPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var scripts []Script
	numbers := map[string]int{}
	for _, entry := range entries {
		number, err := strconv.Atoi(strings.TrimSuffix(entry.Name(), ".sh"))
		if err != nil || !strings.HasSuffix(entry.Name(), ".sh") {
			return nil, fmt.Errorf("%s/%s: the name must be <number>.sh", yamlPath, entry.Name())
		}
		content, err := fs.ReadFile(folder, yamlPath+"/"+entry.Name())
		if err != nil {
			return nil, err
		}
		numbers[entry.Name()] = number
		scripts = append(scripts, Script{Name: entry.Name(), Content: content})
	}
	slices.SortFunc(scripts, func(a, b Script) int { return cmp.Compare(numbers[a.Name], numbers[b.Name]) })
	return scripts, nil
}
