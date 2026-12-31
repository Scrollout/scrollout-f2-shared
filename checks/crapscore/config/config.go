// Package config reads crap.yaml: the kinds of the files, the test groups, and the recorded deviations.
package config

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// Config is the content of crap.yaml.
type Config struct {
	Files      []Rule      `yaml:"files"`
	Groups     []Group     `yaml:"groups"`
	Deviations []Deviation `yaml:"deviations"`
}

// Rule gives a kind to each file that matches its pattern. The first rule that matches a file counts.
type Rule struct {
	Pattern string      `yaml:"pattern"`
	Kind    source.Kind `yaml:"kind"`
	Reason  string      `yaml:"reason"`
}

// Group is a group of tests. The coverage uses only a group that counts.
type Group struct {
	Name   string `yaml:"name"`
	Counts bool   `yaml:"counts"`
	Reason string `yaml:"reason"`
}

// Deviation permits a score above the limit for one module.
type Deviation struct {
	File          string   `yaml:"file"`
	Name          string   `yaml:"name"`
	Rule          string   `yaml:"rule"`
	Circumstances string   `yaml:"circumstances"`
	Reason        string   `yaml:"reason"`
	Precautions   string   `yaml:"precautions"`
	Locations     []string `yaml:"locations"`
}

// File is one file of the repository with its kind.
type File struct {
	Path string
	Kind source.Kind
}

// anyFolders is the part of a pattern for any number of folders.
const anyFolders = "**"

// Read reads crap.yaml and checks each field that needs no list of files. It gives all faults.
// An empty detail of a deviation is no fault here, because the report names it.
func Read(content []byte) (Config, error) {
	if err := source.Parameter("content", content != nil, "nil is not a value for it"); err != nil {
		return Config{}, err
	}
	var read Config
	faults := decode(content, &read)
	for _, rule := range read.Files {
		faults = append(faults, rule.faults()...)
	}
	for _, group := range read.Groups {
		// The name of a group is the name of a file too.
		if name := group.Name; name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
			faults = append(faults, fmt.Errorf("group %q: wrong name", name))
		}
	}
	if len(faults) > 0 {
		return Config{}, errors.Join(faults...)
	}
	return read, nil
}

// decode gives one fault for each field with a wrong name or type. The other fields still get their values.
func decode(content []byte, to *Config) []error {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	var faults []error
	err := decoder.Decode(to)
	if errors.Is(err, io.EOF) {
		// The file is empty or has only comments.
		return nil
	}
	if wrongFields, isFound := errors.AsType[*yaml.TypeError](err); isFound {
		for _, text := range wrongFields.Errors {
			faults = append(faults, errors.New(text))
		}
	} else if err != nil {
		// After a wrong syntax, no value is reliable.
		*to = Config{}
		return []error{err}
	}
	var next yaml.Node
	err = decoder.Decode(&next)
	switch {
	case err == nil:
		faults = append(faults, errors.New("more than one YAML document"))
	case !errors.Is(err, io.EOF):
		faults = append(faults, err)
	default:
	}
	return faults
}

func (r Rule) faults() []error {
	var all []error
	if !isPattern(r.Pattern) {
		all = append(all, fmt.Errorf("pattern %q: wrong pattern", r.Pattern))
	}
	if !r.Kind.IsKnown() {
		all = append(all, fmt.Errorf("pattern %q: unknown kind %q", r.Pattern, r.Kind))
	}
	if r.Kind == source.KindNone && strings.TrimSpace(r.Reason) == "" {
		all = append(all, fmt.Errorf("pattern %q: the kind none needs a reason", r.Pattern))
	}
	return all
}

func isPattern(pattern string) bool {
	for part := range strings.SplitSeq(pattern, "/") {
		// Match reads the complete pattern, also if the name does not match.
		if _, err := path.Match(part, ""); err != nil {
			return false
		}
	}
	return pattern != ""
}

// Assign gives each file its kind, in the order of the paths. It gives all faults: first the ones of the files, then the ones of
// the patterns. With a fault, the list has the files that have a kind.
func (c Config) Assign(repository fs.FS, paths []string) ([]File, error) {
	if err := errors.Join(
		source.Parameter("repository", repository != nil, "nil is not a value for it"),
		source.Parameter("paths", !slices.Contains(paths, ""), "an empty path is no file"),
	); err != nil {
		return nil, err
	}
	var files []File
	var faults []error
	isUsed := make([]bool, len(c.Files))
	for _, name := range paths {
		kind, isFound := c.kindOf(name, isUsed)
		if !isFound {
			faults = append(faults, fmt.Errorf("%s: no pattern gives this file a kind", name))
			continue
		}
		files = append(files, File{Path: name, Kind: kind})
		if kind == source.KindNone {
			faults = append(faults, checkNoProgram(repository, name))
		}
	}
	for index, rule := range c.Files {
		if !isUsed[index] {
			faults = append(faults, fmt.Errorf("pattern %q matches no file", rule.Pattern))
		}
	}
	// Join leaves out each nil.
	return files, errors.Join(faults...)
}

// kindOf gives the kind of the first pattern that matches. It marks each pattern that matches, also a later one.
func (c Config) kindOf(name string, isUsed []bool) (source.Kind, bool) {
	var kind source.Kind
	isFound := false
	parts := strings.Split(name, "/")
	for index, rule := range c.Files {
		if !matches(strings.Split(rule.Pattern, "/"), parts) {
			continue
		}
		isUsed[index] = true
		if !isFound {
			kind, isFound = rule.Kind, true
		}
	}
	return kind, isFound
}

// matches compares the parts of a pattern with the parts of a path. The last part of a path is the file.
func matches(pattern, name []string) bool {
	for index, part := range pattern {
		if part == anyFolders {
			return matchesBelow(pattern[index+1:], name[index:])
		}
		if index == len(name) {
			return false
		}
		// Read refuses a wrong pattern. Here, it matches nothing.
		if isMatch, err := path.Match(part, name[index]); err != nil || !isMatch {
			return false
		}
	}
	return len(pattern) == len(name)
}

// matchesBelow leaves out any number of folders. Without a further part, the pattern matches each file, but not nothing.
func matchesBelow(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) > 0
	}
	for start := range name {
		if matches(pattern, name[start:]) {
			return true
		}
	}
	return false
}

// checkNoProgram refuses a file whose first line names an interpreter, for example "#!/bin/sh".
func checkNoProgram(repository fs.FS, name string) error {
	file, err := repository.Open(name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer func() { _ = file.Close() }()
	// ReadLine stops at the size of its buffer. So a large file without a line end does not fill the memory.
	line, _, err := bufio.NewReader(file).ReadLine()
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: %w", name, err)
	}
	interpreter, isFound := strings.CutPrefix(string(line), "#!")
	if isFound && strings.HasPrefix(strings.TrimLeft(interpreter, " \t"), "/") {
		return fmt.Errorf("%s: the kind is none, but the first line names an interpreter: %s", name, line)
	}
	return nil
}
