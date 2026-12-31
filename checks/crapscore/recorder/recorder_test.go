package recorder

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/paths"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const (
	// nameOfProgram is the variable of the environment that makes a program out of the test binary.
	nameOfProgram = "CRAP_TEST_PROGRAM"
	// own is the first module of these programs. No repository has so many modules.
	// So the rows of these programs stay apart if the tests themselves run in a changed copy.
	own = 900_001
)

// flag is an own Boolean type, as measured code can have it.
type flag bool

// TestMain runs one of the programs below if the environment names it. A recorder needs a process of its own,
// because it reads its folder at the start, and because it ends the program after a fault.
func TestMain(m *testing.M) {
	name := os.Getenv(nameOfProgram)
	if name == "" {
		_ = m.Run()
		return
	}
	program := map[string]func(){
		"calls": useEachCall, "nested": nest, "unfinished": leaveUnfinished, "exit": exitAtOnce,
		"rank": countToTheRank, "prime": countToThePrime, "parallel": runInParallel, "loop": loop, "closed": writeToAClosedFile,
		"module 0": func() { _ = Enter(0, 1) }, "columns 0": func() { _ = Enter(own, 0) },
		"column 0": func() { Enter(own, 3).Hit(0) }, "column 3": func() { Enter(own, 3).Hit(3) },
		"false at the end": func() { _ = Decide(Enter(own, 3), 2, false) },
		"no frame":         func() { _ = Decide(nil, 1, true) }, "done without a frame": func() { _ = DoneWith(nil, "a") },
	}[name]
	// Measured code can recover each panic too. If the recorder ends the program, this text is missing.
	defer func() { _, _ = fmt.Println("survived:", recover()) }()
	program()
}

// want stops a program if a value is wrong.
func want(name string, got, expected any) {
	if got != expected {
		panic(fmt.Sprintf("%s: got %v, want %v", name, got, expected))
	}
}

type result struct {
	code           int
	output, faults string
}

// start runs a program with the folder for its rows. Without a folder, the variable does not exist.
func start(t *testing.T, name, folder string) result {
	t.Helper()
	command := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // G204: the test program itself.
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "CRAP_PATHS=") })
	command.Env = append(command.Env, nameOfProgram+"="+name)
	if folder != "" {
		command.Env = append(command.Env, "CRAP_PATHS="+folder)
	}
	output, faults := &bytes.Buffer{}, &bytes.Buffer{}
	command.Stdout, command.Stderr = output, faults
	if err := command.Run(); err != nil && command.ProcessState == nil {
		t.Error(err)
	}
	return result{command.ProcessState.ExitCode(), output.String(), faults.String()}
}

// wantEnd wants that a program came to its end without a fault.
func wantEnd(t *testing.T, got result) {
	t.Helper()
	if got.code != 0 || got.faults != "" || !strings.HasSuffix(got.output, "survived: <nil>\n") {
		t.Fatalf("got the exit code %d, the faults %q, and the output %q", got.code, got.faults, got.output)
	}
}

// rowsAfter runs a program to its end, and gives its rows and its output.
func rowsAfter(t *testing.T, name string) (rows []string, output string) {
	t.Helper()
	folder := t.TempDir()
	got := start(t, name, folder)
	wantEnd(t, got)
	return onlyFileIn(t, folder), got.output
}

func onlyFileIn(t *testing.T, folder string) []string {
	t.Helper()
	files := filesIn(t, folder)
	if len(files) != 1 {
		t.Fatalf("got the files %q, want one", files)
	}
	return files[0]
}

// filesIn gives the rows of the own modules in each file that has one.
func filesIn(t *testing.T, folder string) [][]string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(folder, "*.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var files [][]string
	for _, name := range names {
		content, err := os.ReadFile(name) //nolint:gosec // G304: a file of the test.
		if err != nil {
			t.Fatal(err)
		}
		if rows := ownRows(string(content)); len(rows) > 0 {
			files = append(files, rows)
		}
	}
	return files
}

// ownRows gives the lines of the own modules. A line end that is missing stays visible.
func ownRows(text string) []string {
	var rows []string
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "9000") {
			row, isComplete := strings.CutSuffix(line, "\n")
			if !isComplete {
				row += " without a line end"
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func wantRows(t *testing.T, got []string, expected ...string) {
	t.Helper()
	if !slices.Equal(got, expected) {
		t.Errorf("got the rows %q, want %q", got, expected)
	}
}

func useEachCall() {
	frame := Enter(own, 7)
	want("true", Decide(frame, 1, true), true)
	want("false", Decide(frame, 3, flag(false)), flag(false))
	want("true again", Decide(frame, 3, flag(true)), flag(true))
	want("false again", Decide(frame, 3, 1 > 2), false)
	frame.Hit(5)
	frame.Hit(6)
	frame.Hit(6)
	frame.Hit(6)
	frame.Done()
	// The path is complete, so a deferred "Done" adds nothing.
	frame.Hit(5)
	frame.Done()
	fault := errors.New("fault")
	other := Enter(own+1, 1)
	want("argument of panic", DoneWith(other, fault), fault)
	want("second argument", DoneWith(other, nil), nil)
}

func TestEachCall(t *testing.T) {
	t.Parallel()
	rows, _ := rowsAfter(t, "calls")
	wantRows(t, rows, "900001\t1\t1\t0\t1\t2\t1\t3", "900002\t1")
}

// nest has a frame of the same module inside another frame, as a function that calls itself.
func nest() {
	outer := Enter(own, 3)
	outer.Hit(1)
	inner := Enter(own, 3)
	inner.Hit(2)
	inner.Hit(2)
	inner.Done()
	outer.Hit(1)
	outer.Done()
}

func TestNestedCalls(t *testing.T) {
	t.Parallel()
	rows, _ := rowsAfter(t, "nested")
	wantRows(t, rows, "900001\t1\t0\t2", "900001\t1\t2\t0")
}

// leaveUnfinished has a call that a fault of a called function leaves. So "Done" is missing.
func leaveUnfinished() {
	func() {
		defer func() { want("fault", recover(), "fault") }()
		frame := Enter(own, 2)
		frame.Hit(1)
		panic("fault")
	}()
	Enter(own, 2).Done()
}

func TestCallWithoutAnExit(t *testing.T) {
	t.Parallel()
	rows, _ := rowsAfter(t, "unfinished")
	wantRows(t, rows, "900001\t1\t0")
}

func exitAtOnce() {
	Enter(own, 1).Done()
	os.Exit(3) //nolint:revive // deep-exit: the test needs a program that stops here.
}

// A row is in the file before "Done" returns, because the program can stop at any time.
func TestExitAfterARow(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	if got := start(t, "exit", folder); got.code != 3 {
		t.Fatalf("got %+v", got)
	}
	wantRows(t, onlyFileIn(t, folder), "900001\t1")
}

// countToTheRank prints the row of each call. The calls use more outcomes step by step, and the outcome 7 is the sum of 1 and 2.
func countToTheRank() {
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: the test needs the same numbers in each run.
	for call := range 2000 {
		frame := Enter(own, 9)
		for column := 1; column <= min(6, call/200); column++ {
			frame.counts[column] = random.Int64N(4)
		}
		frame.counts[7] = frame.counts[1] + frame.counts[2]
		row := []string{strconv.Itoa(own)}
		for _, count := range frame.counts {
			row = append(row, strconv.FormatInt(count, 10))
		}
		_, _ = fmt.Println(strings.Join(row, "\t"))
		frame.Done()
	}
}

// The written rows have the exact rank of all rows, and no row more.
func TestOnlyRowsThatAddToTheRank(t *testing.T) {
	t.Parallel()
	written, output := rowsAfter(t, "rank")
	all := ownRows(output)
	if rank := rankOf(t, all); len(all) != 2000 || rank != 7 {
		t.Fatalf("got %d calls with the rank %d", len(all), rank)
	}
	if rank := rankOf(t, written); len(written) != 7 || rank != 7 {
		t.Errorf("got %d rows with the rank %d, want 7: %q", len(written), rank, written)
	}
}

// rankOf gives the exact rank of rows with 9 columns. The last one is always 0, so the rank is not above the complexity 8.
func rankOf(t *testing.T, rows []string) source.TestedPaths {
	t.Helper()
	outcomes := slices.Repeat([]source.Outcome{{Decision: 1, Name: "case"}}, 8)
	exact, err := paths.New([]source.Module{{
		Number: 1, File: "a.go", Name: "F", Line: 1, Language: source.LanguageGo, Complexity: 8, Outcomes: outcomes, Measured: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(strings.Join(rows, "\n")+"\n", strconv.Itoa(own)+"\t", "1\t")
	if err = exact.Read("rows", strings.NewReader(text)); err != nil {
		t.Fatal(err)
	}
	rank, err := exact.Tested(1)
	if err != nil {
		t.Fatal(err)
	}
	return rank
}

// countToThePrime has counts that are equal modulo the prime.
func countToThePrime() {
	for _, count := range []int64{prime, 0, 2 * prime, prime + 1, 5} {
		frame := Enter(own, 2)
		frame.counts[1] = count
		frame.Done()
	}
}

// A row in the file has the counts themselves. Only the rank is modulo the prime.
func TestLargeCounts(t *testing.T) {
	t.Parallel()
	rows, _ := rowsAfter(t, "prime")
	wantRows(t, rows, "900001\t1\t67108859", "900001\t1\t67108860")
}

// runInParallel has calls of three modules at the same time. Each call has 7 decisions.
func runInParallel() {
	var group sync.WaitGroup
	for worker := range 16 {
		group.Go(func() {
			for call := range 1000 {
				frame := Enter(own+call%3, 3)
				for step := range 7 {
					_ = Decide(frame, 1, step < (worker+call)%8)
				}
				frame.Done()
			}
		})
	}
	group.Wait()
}

func TestParallelCalls(t *testing.T) {
	t.Parallel()
	rows, _ := rowsAfter(t, "parallel")
	wantParallelRows(t, rows)
}

// wantParallelRows wants two rows for each of the three modules, and 7 outcomes in each row. The order of the calls is open.
func wantParallelRows(t *testing.T, rows []string) {
	t.Helper()
	correct := regexp.MustCompile(`^90000[123]\t1\t(0\t7|1\t6|2\t5|3\t4|4\t3|5\t2|6\t1|7\t0)$`)
	var modules []string
	for _, row := range rows {
		if !correct.MatchString(row) {
			t.Errorf("wrong row %q", row)
		}
		modules = append(modules, row[:len("900001")])
	}
	slices.Sort(modules)
	wantRows(t, modules, "900001", "900001", "900002", "900002", "900003", "900003")
}

// Several processes with one folder have a file each.
func TestParallelProcesses(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	const processes = 4
	results := make(chan result, processes)
	for range processes {
		go func() { results <- start(t, "parallel", folder) }()
	}
	for range processes {
		wantEnd(t, <-results)
	}
	files := filesIn(t, folder)
	if len(files) != processes {
		t.Errorf("got %d files, want %d", len(files), processes)
	}
	for _, rows := range files {
		wantParallelRows(t, rows)
	}
}

// loop has 100,000 calls with 20 conditions and other counts in each call. After a few calls, no row adds to the rank.
func loop() {
	for call := range 100_000 {
		frame := Enter(own, 41)
		for condition := range 20 {
			_ = Decide(frame, 2*condition+1, call>>condition&1 == 0)
		}
		frame.Done()
	}
}

func TestCostOfALoop(t *testing.T) {
	t.Parallel()
	begin := time.Now()
	rows, output := rowsAfter(t, "loop")
	// The usual time is far below one second. The limit leaves room for a slow computer and for the race detector.
	if duration := time.Since(begin); duration > 10*time.Second {
		t.Errorf("the loop took %s: %s", duration, output)
	}
	// The numbers below 100,000 have 17 digits, so 17 conditions have both outcomes.
	if len(rows) != 18 {
		t.Errorf("got %d rows, want 18: %q", len(rows), rows)
	}
}

func writeToAClosedFile() {
	Enter(own, 1).Done()
	want("close", rows.file.Close(), nil)
	Enter(own+1, 1).Done()
}

// A recorder that cannot write ends the program. The measured code cannot recover this fault.
func TestFaults(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	absent := filepath.Join(folder, "absent")
	for _, each := range []struct{ program, folder, fault string }{
		{"exit", "", "CRAP_PATHS"},
		{"exit", absent, absent},
		{"closed", folder, "file already closed"},
		{"module 0", folder, "parameter module: "},
		{"columns 0", folder, "parameter columns: "},
		{"column 0", folder, "parameter column: "},
		{"column 3", folder, "parameter column: "},
		{"false at the end", folder, "parameter column: "},
		{"no frame", folder, "parameter frame: "},
		{"done without a frame", folder, "parameter frame: "},
	} {
		_ = t.Run(each.program, func(t *testing.T) {
			t.Parallel()
			got := start(t, each.program, each.folder)
			if got.code != 1 || got.output != "" || !strings.HasPrefix(got.faults, "crap recorder: ") || !strings.Contains(got.faults, each.fault) {
				t.Errorf("got %+v, want the fault %q", got, each.fault)
			}
			if strings.Count(got.faults, "\n") != 1 {
				t.Errorf("got the faults %q, want one line", got.faults)
			}
		})
	}
}
