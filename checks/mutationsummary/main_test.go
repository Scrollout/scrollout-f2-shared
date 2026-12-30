package main

import (
	"bytes"
	"embed"
	"io/fs"
	"testing"
	"testing/iotest"
)

//go:embed testdata
var examples embed.FS

func example(t *testing.T, name string) []byte {
	t.Helper()
	content, err := fs.ReadFile(examples, "testdata/"+name)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func onGitHub(name string) string {
	return map[string]string{"GITHUB_SERVER_URL": "https://git.example", "GITHUB_REPOSITORY": "o/r", "GITHUB_SHA": "abc"}[name]
}

func elsewhere(string) string { return "" }

func TestSummary(t *testing.T) {
	t.Parallel()
	for want, test := range map[string]struct {
		log     string
		setting func(string) string
	}{
		"good.md":    {"good.txt", onGitHub},
		"links.md":   {"missed.txt", onGitHub},
		"low.md":     {"low.txt", elsewhere},
		"missed.md":  {"missed.txt", elsewhere},
		"nothing.md": {"nothing.txt", onGitHub},
		"stopped.md": {"stopped.txt", elsewhere},
	} {
		var got bytes.Buffer
		if err := run([]string{"Title", "module"}, test.setting, bytes.NewReader(example(t, test.log)), &got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), example(t, want)) {
			t.Errorf("%s: got\n%s", want, &got)
		}
	}
}

func TestWrongUse(t *testing.T) {
	t.Parallel()
	for _, arguments := range [][]string{nil, {"Title", "a", "b"}} {
		if err := run(arguments, elsewhere, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Errorf("no error for %q", arguments)
		}
	}
	if err := run([]string{"Title"}, elsewhere, iotest.ErrReader(iotest.ErrTimeout), &bytes.Buffer{}); err == nil {
		t.Error("no error for a log that nobody can read")
	}
}

func TestAModuleAtTheTopHasNoFolder(t *testing.T) {
	t.Parallel()
	if got, want := addressOf("", onGitHub), "https://git.example/o/r/blob/abc/"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
