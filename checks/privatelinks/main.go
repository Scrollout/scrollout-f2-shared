// Command privatelinks finds links in a public repository that only insiders can open.
// It reads the names of the files from its input, and the arguments are the public repositories of the owner:
//
//	git ls-files | privatelinks owner/first owner/second
//
// It reports each other repository of the same owner on GitHub, and each URL with an internal name or a private address.
// So the public repository does not have to name a private one.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
)

func main() { os.Exit(start(os.Stdin, os.Stderr, os.Args[1:])) }

// start gives the exit code.
func start(names io.Reader, report io.Writer, public []string) int {
	found, err := check(names, report, public)
	if err != nil {
		_, _ = fmt.Fprintln(report, err)
	}
	if err != nil || found > 0 {
		return 1
	}
	return 0
}

// check gives the number of links that are not public.
func check(names io.Reader, report io.Writer, public []string) (int, error) {
	if err := validate(public); err != nil {
		return 0, err
	}
	found, files := 0, 0
	list := bufio.NewScanner(names)
	for list.Scan() {
		content, err := os.ReadFile(list.Text())
		if err != nil {
			return found, err
		}
		inFile, err := checkFile(list.Text(), string(content), report, public)
		found += inFile
		if err != nil {
			return found, err
		}
		files++
	}
	if files == 0 {
		return found, errors.New("no file to check")
	}
	return found, list.Err()
}

func validate(public []string) error {
	if len(public) == 0 {
		return errors.New("name each public repository: owner/name")
	}
	for _, repository := range public {
		if owner, name, _ := strings.Cut(repository, "/"); owner == "" || name == "" {
			return fmt.Errorf("not a repository with its owner: %q", repository)
		}
	}
	return nil
}

func checkFile(name, content string, report io.Writer, public []string) (int, error) {
	found, number := 0, 0
	for line := range strings.Lines(content) {
		number++
		for _, link := range find(line, public) {
			found++
			if _, err := fmt.Fprintf(report, "%s:%d: not public: %s\n", name, number, link); err != nil {
				return found, err
			}
		}
	}
	return found, nil
}

// find gives each repository and each host in the text that is not public, in lower case.
func find(text string, public []string) []string {
	text = strings.ToLower(text)
	return append(privateRepositories(text, public), internalHosts(text)...)
}

func privateRepositories(text string, public []string) []string {
	var all []string
	repository := regexp.MustCompile(`^([a-z0-9-]+)/([a-z0-9._-]+)`)
	// GitHub gives the files and the API of a repository from two other hosts.
	for _, host := range []string{"github.com/", "github.com:", "raw.githubusercontent.com/", "api.github.com/repos/"} {
		for _, rest, found := strings.Cut(text, host); found; _, rest, found = strings.Cut(rest, host) {
			match := repository.FindStringSubmatch(rest)
			if match == nil {
				continue
			}
			owner, name := match[1], strings.TrimSuffix(strings.TrimRight(match[2], "."), ".git")
			isOwn := func(one string) bool { return strings.HasPrefix(strings.ToLower(one), owner+"/") }
			isPublic := func(one string) bool { return strings.EqualFold(one, owner+"/"+name) }
			if slices.ContainsFunc(public, isOwn) && !slices.ContainsFunc(public, isPublic) {
				all = append(all, owner+"/"+name)
			}
		}
	}
	return all
}

func internalHosts(text string) []string {
	var all []string
	// Scheme, user and host (RFC 3986). A value of a program is no host, e.g. https://${host}.
	address := regexp.MustCompile(`[a-z][a-z0-9+.-]*://(?:[^\s/@]*@)?(?:\[([0-9a-f:.]+)\]|([a-z0-9._-]+))`)
	for _, match := range address.FindAllStringSubmatch(text, -1) {
		// A sentence can end after the host.
		if host := strings.TrimRight(match[1]+match[2], "."); isInternal(host) {
			all = append(all, host)
		}
	}
	return all
}

// isInternal knows the private addresses, and the names that the public DNS never has or that companies use inside.
func isInternal(host string) bool {
	if address, err := netip.ParseAddr(host); err == nil {
		return address.IsPrivate()
	}
	names := []string{".internal", ".local", ".localdomain", ".lan", ".corp", ".intranet", ".home", ".home.arpa"}
	return slices.ContainsFunc(names, func(name string) bool { return strings.HasSuffix(host, name) })
}
