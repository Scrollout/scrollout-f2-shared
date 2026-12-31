package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/config"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// packageOfRecorder is the folder of the recorder in each Go module of the copy.
const packageOfRecorder = "craprecorder"

type instrumentOptions struct {
	config, out, scripts string
	recorders            []recorder
}

// recorder is one file of a recorder. The path is the one of the argument.
type recorder struct {
	language source.Language
	path     string
}

// original is a file of the repository, or of a recorder. The copy has the same permissions.
type original struct {
	content     []byte
	permissions fs.FileMode
}

// copying is one run of "instrument".
type copying struct {
	repository fs.FS
	// scripts is nil without the option --scripts.
	scripts   fs.FS
	recorders []recorder
	// isRecorder has the files of the recorders, with their paths from the root of the repository.
	isRecorder map[string]bool
	// goModules has the module path of each folder with a go.mod.
	goModules map[string]string
	// isMeasured has the folders of the Go modules with a file that imports the recorder.
	isMeasured map[string]bool
	modules    []source.Module
	// changed has the new text of each file with inserted text.
	changed map[string][]byte
}

// instrument writes a copy of the repository with inserted calls of the recorders, and the list of all modules.
func instrument(options instrumentOptions, at surroundings) error {
	settings, err := readSettings(options.config, at)
	if err != nil {
		return err
	}
	out, err := openEmpty(at.place(options.out))
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	names, err := readNames(at.input)
	if err != nil {
		return err
	}
	repository, err := os.OpenRoot(at.folder)
	if err != nil {
		return err
	}
	defer func() { _ = repository.Close() }()
	files, faults := settings.Assign(repository.FS(), names)
	if err := checkOptions(options, files); err != nil {
		return errors.Join(faults, err)
	}
	run := &copying{repository: repository.FS(), recorders: options.recorders, isMeasured: map[string]bool{}, changed: map[string][]byte{}}
	if options.scripts != "" {
		// A wrong name of the folder is a fault. Otherwise, no script would count.
		scripts, err := os.OpenRoot(at.place(options.scripts))
		if err != nil {
			return err
		}
		defer func() { _ = scripts.Close() }()
		run.scripts = scripts.FS()
	}
	if err := errors.Join(faults, run.findRecorders(at), run.findGoModules(names), run.read(files)); err != nil {
		return err
	}
	return run.write(out, names, at)
}

// openEmpty deletes the earlier measurement, because an old row must not count for new code. Each other file in the folder stays.
func openEmpty(folder string) (*os.Root, error) {
	if err := os.MkdirAll(folder, folderPermissions); err != nil { //nolint:gosec // G301: the user of a container reads the copy.
		return nil, err
	}
	out, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{nameOfModules, nameOfTable, nameOfTree, nameOfPaths, nameOfPassed, nameOfRecorder} {
		if err := out.RemoveAll(name); err != nil {
			return nil, errors.Join(err, out.Close())
		}
	}
	return out, nil
}

// folderPermissions let the user of a container read the copy, as in a clone of the repository.
const folderPermissions = 0o755

// readNames gives the lines of the list without the empty ones.
func readNames(from io.Reader) ([]string, error) {
	content, err := io.ReadAll(from)
	if err != nil {
		return nil, err
	}
	names := slices.DeleteFunc(strings.Split(string(content), "\n"), func(name string) bool { return name == "" })
	if len(names) == 0 {
		return nil, errors.New("no file to check")
	}
	return names, nil
}

// checkOptions refuses a call without the recorder of a language that has files, or without the scripts of the YAML files.
func checkOptions(options instrumentOptions, files []config.File) error {
	isGiven := func(language source.Language) bool {
		return slices.ContainsFunc(options.recorders, func(given recorder) bool { return given.language == language })
	}
	var faults []string
	for _, file := range files {
		language := source.Language(file.Kind)
		var fault string
		switch {
		case language.IsMeasured() && !isGiven(language):
			fault = fmt.Sprintf("the language %s has files, but no --recorder", language)
		case file.Kind == source.KindYAML && options.scripts == "":
			fault = "the kind yaml has files, but no --scripts"
		default:
			continue
		}
		if !slices.Contains(faults, fault) {
			faults = append(faults, fault)
		}
	}
	if len(faults) == 0 {
		return nil
	}
	return wrongArgument(strings.Join(faults, "\n"))
}

// findRecorders finds the recorders in the repository, because they get no inserted text.
func (c *copying) findRecorders(at surroundings) error {
	root, err := filepath.Abs(at.folder)
	if err != nil {
		return err
	}
	c.isRecorder = map[string]bool{}
	for _, given := range c.recorders {
		place, err := filepath.Abs(at.place(given.path))
		if err != nil {
			return err
		}
		// A path outside the repository starts with "..", so no file of the list has it.
		name, err := filepath.Rel(root, place)
		if err != nil {
			return err
		}
		c.isRecorder[filepath.ToSlash(name)] = true
	}
	return nil
}

// findGoModules reads each go.mod of the list.
func (c *copying) findGoModules(names []string) error {
	c.goModules = map[string]string{}
	line := regexp.MustCompile("(?m)^[ \t]*module[ \t]+[\"`]?([^\\s\"`(]+)")
	var faults []error
	for _, name := range names {
		if path.Base(name) != "go.mod" {
			continue
		}
		content, err := fs.ReadFile(c.repository, name)
		if err != nil {
			faults = append(faults, fmt.Errorf("%s: %w", name, err))
			continue
		}
		found := line.FindSubmatch(content)
		if found == nil {
			faults = append(faults, fmt.Errorf("%s: no line with the module path", name))
			continue
		}
		c.goModules[path.Dir(name)] = string(found[1])
	}
	return errors.Join(faults...)
}

// read finds the modules of all files. It gives the faults of all files.
func (c *copying) read(files []config.File) error {
	var faults []error
	for _, file := range files {
		if file.Kind != source.KindNone {
			faults = append(faults, c.readFile(file))
		}
	}
	return errors.Join(faults...)
}

func (c *copying) readFile(file config.File) error {
	input, err := c.inputOf(file)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Path, err)
	}
	output, err := source.Read(file.Kind, input)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Path, err)
	}
	if len(output.Refused) > 0 {
		var faults []error
		for _, refusal := range output.Refused {
			faults = append(faults, errors.New(refusal.String()))
		}
		return errors.Join(faults...)
	}
	isRecorder := c.isRecorder[file.Path]
	for _, module := range output.Modules {
		module.Measured = module.Measured && !isRecorder
		c.modules = append(c.modules, module)
	}
	if output.Text != nil && !isRecorder {
		c.changed[file.Path] = output.Text
	}
	return nil
}

func (c *copying) inputOf(file config.File) (source.Input, error) {
	content, err := fs.ReadFile(c.repository, file.Path)
	if err != nil {
		return source.Input{}, err
	}
	input := source.Input{Path: file.Path, Content: content, First: source.Number(len(c.modules) + 1)}
	switch file.Kind { //nolint:exhaustive // The other kinds need nothing more.
	case source.KindGo:
		input.Recorder, err = c.importOfRecorder(file.Path)
	case source.KindYAML:
		input.Scripts, err = source.ReadScripts(c.scripts, file.Path)
	default:
		input.Recorder = c.nameOfRecorder(source.Language(file.Kind))
	}
	return input, err
}

// importOfRecorder gives the path for the import of the recorder in the Go module of a file.
func (c *copying) importOfRecorder(file string) (string, error) {
	for folder := path.Dir(file); ; folder = path.Dir(folder) {
		if module, isFound := c.goModules[folder]; isFound {
			c.isMeasured[folder] = true
			return module + "/" + packageOfRecorder, nil
		}
		if folder == path.Dir(folder) {
			return "", errors.New("no go.mod above this file")
		}
	}
}

// nameOfRecorder gives the name for the import of the recorder in Python and Lua: its first file without the extension.
func (c *copying) nameOfRecorder(language source.Language) string {
	for _, given := range c.recorders {
		if given.language == language {
			name := filepath.Base(given.path)
			return strings.TrimSuffix(name, filepath.Ext(name))
		}
	}
	return ""
}

// write writes the list of the modules last, so it exists only after a complete run.
func (c *copying) write(out *os.Root, names []string, at surroundings) error {
	for _, name := range names {
		file, err := readOriginal(c.repository, name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if text, isChanged := c.changed[name]; isChanged {
			file.content = text
		}
		if err := writeFile(out, path.Join(nameOfTree, name), file); err != nil {
			return err
		}
	}
	if err := c.writeRecorders(out, at); err != nil {
		return err
	}
	for _, name := range []string{nameOfPaths, nameOfPassed} {
		if err := out.Mkdir(name, folderPermissions); err != nil {
			return err
		}
	}
	var list bytes.Buffer
	if err := source.WriteModules(&list, c.modules); err != nil {
		return err
	}
	return out.WriteFile(nameOfModules, list.Bytes(), 0o600)
}

func (c *copying) writeRecorders(out *os.Root, at surroundings) error {
	isWritten := map[string]bool{}
	for _, given := range c.recorders {
		folder, name := filepath.Split(at.place(given.path))
		file, err := readOriginal(os.DirFS(filepath.Clean(folder)), name)
		if err != nil {
			return fmt.Errorf("recorder %s: %w", given.path, err)
		}
		for _, target := range c.foldersFor(given.language) {
			// TypeScript and JavaScript can have the same recorder. Two different files with one name are a fault.
			place := path.Join(target, name)
			if key := place + " " + given.path; !isWritten[key] {
				isWritten[key] = true
				err = errors.Join(err, writeFile(out, place, file))
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// foldersFor gives the places of a recorder. For Go, it is a package in each module of the copy, so no go.mod changes.
// A module without a measured file gets none, because it can be the input of a test.
func (c *copying) foldersFor(language source.Language) []string {
	if language != source.LanguageGo {
		return []string{nameOfRecorder}
	}
	var folders []string
	for _, folder := range slices.Sorted(maps.Keys(c.isMeasured)) {
		folders = append(folders, path.Join(nameOfTree, folder, packageOfRecorder))
	}
	return folders
}

func readOriginal(folder fs.FS, name string) (original, error) {
	content, err := fs.ReadFile(folder, name)
	if err != nil {
		return original{}, err
	}
	entry, err := fs.Stat(folder, name)
	if err != nil {
		return original{}, err
	}
	return original{content: content, permissions: entry.Mode().Perm()}, nil
}

// writeFile refuses a file that exists, so no file replaces another one.
func writeFile(out *os.Root, name string, file original) error {
	if err := out.MkdirAll(path.Dir(name), folderPermissions); err != nil {
		return err
	}
	created, err := out.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = created.Write(file.content)
	// The permissions of a new file depend on the settings of the user. Chmod sets them exactly.
	return errors.Join(err, created.Chmod(file.permissions), created.Close())
}
