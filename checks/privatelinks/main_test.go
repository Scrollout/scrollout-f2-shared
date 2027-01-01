package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	t.Parallel()
	public := []string{"example/gateway", "example/shared"}
	for name, test := range map[string]struct {
		text string
		want []string
	}{
		"a public repository":         {"https://github.com/example/gateway/issues", nil},
		"with .git":                   {"git@github.com:example/shared.git", nil},
		"at the end of a sentence":    {"See github.com/Example/Shared.", nil},
		"a module in a folder":        {"github.com/example/shared/checks v0.1.4", nil},
		"another repository":          {"https://github.com/example/design", []string{"example/design"}},
		"another one with git":        {"git@github.com:example/design.git", []string{"example/design"}},
		"a name that starts the same": {"github.com/example/gateway-plans", []string{"example/gateway-plans"}},
		"another owner":               {"https://github.com/other/design", nil},
		"a part of another name":      {"github.com/my-example/design", nil},
		"a public host":               {"https://www.ietf.org/rfc/rfc9457.html", nil},
		"a host for documentation":    {"http://192.0.2.7:8081 and https://login.example", nil},
		"this computer":               {"http://127.0.0.1:8081 and http://[::1]/", nil},
		"a service of the cluster":    {"http://config-read and https://x.f2.svc", nil},
		"an internal name":            {"see https://wiki.corp.internal/page", []string{"wiki.corp.internal"}},
		"upper case":                  {"HTTPS://Wiki.LAN:8443", []string{"wiki.lan"}},
		"with a user":                 {"https://me@build.local/x", []string{"build.local"}},
		"a private address":           {"http://10.1.2.3:80/ http://172.20.0.1 http://192.168.1.1", []string{"10.1.2.3", "172.20.0.1", "192.168.1.1"}},
		"a private address of IPv6":   {"http://[fd00::1]:80/", []string{"fd00::1"}},
		"a public address":            {"http://172.32.0.1/", nil},
		"a word with this end":        {"https://example.org/x.local", nil},
		"a value of the program":      {"https://${host}/ and https://{{ .name }}", nil},
		"a file of another one":       {"https://raw.githubusercontent.com/example/design/main/a.md", []string{"example/design"}},
		"a file of a public one":      {"https://raw.githubusercontent.com/example/gateway/main/a.md", nil},
		"the API for another one":     {"https://api.github.com/repos/example/design/issues", []string{"example/design"}},
		"files of two other ones":     {"https://raw.githubusercontent.com/example/design/a and https://raw.githubusercontent.com/example/plans/b", []string{"example/design", "example/plans"}},
		"two in one line":             {"github.com/example/shared, github.com/example/design, git@github.com:example/plans.git", []string{"example/design", "example/plans"}},
		"with www":                    {"https://www.github.com/example/design", []string{"example/design"}},
		"after a line break in code":  {`"see:\ngithub.com/example/design"`, []string{"example/design"}},
		"in the path of another one":  {"https://github.com/other/github.com/example/design", []string{"example/design"}},
		"only the owner":              {"https://github.com/example and https://github.com/", nil},
		"a mark after the name":       {"See https://wiki.corp. Or http://10.1.2.3, then", []string{"wiki.corp", "10.1.2.3"}},
		"in Markdown":                 {"| https://wiki.internal| **https://build.lan:8443**", []string{"wiki.internal", "build.lan"}},
		"another scheme":              {"postgres://user:x@db.internal:5432/x", []string{"db.internal"}},
	} {
		_ = t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := find(test.text, public); !slices.Equal(got, test.want) {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestReport(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, []byte("one\nhttp://10.1.2.3/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := &bytes.Buffer{}
	found, err := check(strings.NewReader(file+"\n"), report, []string{"example/gateway"})
	if err != nil || found != 1 {
		t.Errorf("found %d, error %v", found, err)
	}
	if want := file + ":2: "; !strings.HasPrefix(report.String(), want) {
		t.Errorf("got %q, want %q at the start", report, want)
	}
}

// Without the right exit code, the check would pass in spite of its findings.
func TestTheExitCode(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for name, content := range map[string]string{"good": "https://example.org/\n", "private": "http://10.1.2.3/\n"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for file, test := range map[string]struct {
		report string
		code   int
	}{
		"good":    {"", 0},
		"private": {"not public: 10.1.2.3", 1},
		"absent":  {"no such file", 1},
	} {
		var report bytes.Buffer
		code := start(strings.NewReader(filepath.Join(folder, file)), &report, []string{"example/gateway"})
		if code != test.code || !strings.Contains(report.String(), test.report) || (test.report == "") != (report.Len() == 0) {
			t.Errorf("%s: exit code %d, report %q", file, code, &report)
		}
	}
}

// A wrong list must not look like a good result.
func TestWrongInput(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		files  string
		public []string
		want   string
	}{
		"no file":       {"", []string{"example/gateway"}, "no file to check"},
		"absent file":   {"main.go\nabsent.txt\nmain.go\n", []string{"example/gateway"}, "absent.txt"},
		"no repository": {"main.go\n", nil, "name each public repository"},
		"no owner":      {"main.go\n", []string{"gateway"}, `"gateway"`},
	} {
		if _, err := check(strings.NewReader(test.files), &bytes.Buffer{}, test.public); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got the error %v, want %s", name, err, test.want)
		}
	}
}
