// Package example_test uses the package postgres as a service does: with the login of an owner, .sql files and a migration.
package example_test

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Scrollout/scrollout-f2-shared/expect"
	"github.com/Scrollout/scrollout-f2-shared/postgres"
	"github.com/Scrollout/scrollout-f2-shared/postgrestest"
	"github.com/Scrollout/scrollout-f2-shared/wait"
)

var (
	//go:embed migrations/*.sql
	migrations embed.FS
	//go:embed add_thing.sql
	addThing embed.FS
	//go:embed add_a.sql
	addA string
	//go:embed broken/*.sql
	broken embed.FS
	//go:embed no_half.sql
	noHalf string
	//go:embed find_things.sql
	findThings embed.FS
)

// owner is a role of roles.sql in tools/.
const owner = "example-owner"

func rule() postgres.Rule {
	return postgres.Rule{IsValid: func(value any) bool { text, isText := value.(string); return isText && text != "" }, Text: "set a text"}
}

func files() fs.FS { return expect.Must(fs.Sub(migrations, "migrations")) }

func newDatabase(t *testing.T) *postgrestest.Database {
	t.Helper()
	return postgrestest.New(t, owner, files())
}

func connect(t *testing.T, address string) (*pgxpool.Pool, *postgres.Sender) {
	t.Helper()
	pool := expect.Must(pgxpool.New(t.Context(), address))
	t.Cleanup(pool.Close)
	return pool, expect.Must(postgres.NewSender(pool, rule()))
}

func find(ctx context.Context, s *postgres.Sender, name string) (string, error) {
	return postgres.One(ctx, s, findThings, postgres.Values{"name": name}, pgx.RowTo[string])
}

func TestAQueryComesFromItsFile(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	_, sender := connect(t, database.Address(owner, database.Name()))
	expect.Equal(t, "changed rows", expect.Must(sender.Execute(t.Context(), addThing, postgres.Values{"name": "a"})), int64(1))
	expect.Equal(t, "row", expect.Must(find(t.Context(), sender, "a")), "a")
	expect.Equal(t, "rows", expect.Must(postgres.Many(t.Context(), sender, findThings, postgres.Values{"name": "a"}, pgx.RowTo[string])), []string{"a"})
	if _, err := find(t.Context(), sender, "b"); !errors.Is(err, pgx.ErrNoRows) || postgres.IsAway(err) {
		t.Errorf("an absent row gave %v", err)
	}
	if _, err := sender.Execute(t.Context(), addThing, postgres.Values{"name": "a"}); err == nil || postgres.IsAway(err) {
		t.Errorf("a second row with the same key gave %v", err)
	}
	if _, err := sender.Execute(t.Context(), migrations, nil); err == nil {
		t.Error("a folder is accepted as a query")
	}
}

func TestATransactionKeepsNothingAfterAFault(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	pool, sender := connect(t, database.Address(owner, database.Name()))
	fault := errors.New("fault")
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := sender.WithTx(tx).Execute(t.Context(), addThing, postgres.Values{"name": "a"})
		return errors.Join(err, fault)
	})
	if !errors.Is(err, fault) {
		t.Errorf("the transaction gave %v", err)
	}
	if _, err = find(t.Context(), sender, "a"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("the row stays: %v", err)
	}
}

func TestTheMigrationCanRunAgain(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	expect.NoError(t, postgres.Migrate(t.Context(), logger, database.Address(owner, database.Name()), files()))
	if !strings.Contains(log.String(), "newest version") || strings.Contains(log.String(), "migration done") {
		t.Errorf("log = %s", log.String())
	}
}

func TestTheMigrationWaitsForPostgreSQL(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	proxy := postgrestest.NewProxy(t, database)
	proxy.Stop()
	later := time.AfterFunc(500*time.Millisecond, proxy.Start)
	defer func() { _ = later.Stop() }()
	address := database.Through(t, proxy.Address).Address(owner, database.Name())
	expect.NoError(t, postgres.Migrate(t.Context(), slog.New(slog.DiscardHandler), address, files()))
}

func TestTheGuardOpensAndCloses(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	proxy := postgrestest.NewProxy(t, database)
	through := database.Through(t, proxy.Address)
	_, sender := connect(t, through.Address(owner, database.Name()))
	guard := expect.Must(postgres.NewGuard(200*time.Millisecond, postgres.IsAway))
	ask := func() error {
		return guard.Ask(t.Context(), func(ctx context.Context) error { _, err := find(ctx, sender, "a"); return ignoreAbsent(err) })
	}
	proxy.Stop()
	for range 5 {
		if err := ask(); !postgres.IsAway(err) {
			t.Fatalf("PostgreSQL is away, but the answer is %v", err)
		}
	}
	if err := ask(); !postgres.IsStopped(err) {
		t.Errorf("the guard sent the question: %v", err)
	}
	proxy.Start()
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	if err := wait.Until(ctx, wait.Backoff{First: 20 * time.Millisecond, Max: 200 * time.Millisecond}, func(context.Context) error { return ask() }); err != nil {
		t.Fatalf("the guard stays open: %v", err)
	}
}

func ignoreAbsent(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// Other errors, and a caller that goes away, are no failure of PostgreSQL.
func TestOtherErrorsDoNotOpenTheGuard(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	silent := database.Through(t, postgrestest.SilentServer(t))
	guard := expect.Must(postgres.NewGuard(time.Hour, postgres.IsAway))
	for _, fault := range []error{pgx.ErrNoRows, errors.New("fault")} {
		for range 10 {
			if err := guard.Ask(t.Context(), func(context.Context) error { return fault }); !errors.Is(err, fault) {
				t.Errorf("got %v, want %v", err, fault)
			}
		}
	}
	for range 10 {
		caller, goAway := context.WithCancel(t.Context())
		later := time.AfterFunc(10*time.Millisecond, goAway)
		err := guard.Ask(caller, func(ctx context.Context) error { return silent.Connect(ctx, owner, database.Name()) })
		// During the connection, the driver gives the same type of error as for a PostgreSQL that is away.
		if !errors.Is(err, context.Canceled) || !postgres.IsAway(err) {
			t.Errorf("a caller that goes away got %v", err)
		}
		_ = later.Stop()
	}
	expect.NoError(t, guard.Ask(t.Context(), func(ctx context.Context) error { return database.Connect(ctx, owner, database.Name()) }))
}

// Without the time limit of the driver, a frozen PostgreSQL holds the request.
func TestASilentServerIsAway(t *testing.T) {
	t.Parallel()
	config := expect.Must(pgxpool.ParseConfig("postgres://nobody@" + postgrestest.SilentServer(t) + "/none?sslmode=disable"))
	config.ConnConfig.ConnectTimeout = 200 * time.Millisecond
	pool := expect.Must(pgxpool.NewWithConfig(t.Context(), config))
	defer pool.Close()
	if err := pool.Ping(t.Context()); !postgres.IsAway(err) {
		t.Errorf("got %v", err)
	}
	if !postgres.IsAway(&net.OpError{Op: "dial", Err: context.DeadlineExceeded}) || postgres.IsAway(nil) {
		t.Error("IsAway does not know a fault of the network")
	}
}

// A frozen node leaves its connections open.
func TestTheProxyCanSilenceOpenConnections(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	proxy := postgrestest.NewProxy(t, database)
	_, sender := connect(t, database.Through(t, proxy.Address).Address(owner, database.Name()))
	var asked sync.WaitGroup
	for range 3 {
		asked.Go(func() { _, err := find(t.Context(), sender, "a"); expect.Equal(t, "row", ignoreAbsent(err), nil) })
	}
	asked.Wait()
	proxy.Silence()
	limited, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := find(limited, sender, "a"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a silent connection gave %v", err)
	}
	// The driver waits for the end of a silent connection.
	proxy.Stop()
}

func TestADroppedDatabaseGivesNoAnswer(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	expect.NoError(t, database.Try(t.Context(), owner, "")) // An empty text changes nothing.
	expect.NoError(t, database.Connect(t.Context(), owner, database.Name()))
	expect.NoError(t, database.Drop(t.Context()))
	// A refused connection counts as away, also with an answer of the server.
	if err := database.Run(t.Context(), owner, ""); !postgres.IsAway(err) {
		t.Errorf("the database is still there: %v", err)
	}
	if err := database.Try(t.Context(), owner, ""); err == nil {
		t.Error("an attempt works without the database")
	}
}

// An attempt that hides a fault makes each test of the rights useless.
func TestAnAttemptGivesItsFaultAndKeepsNothing(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	_, sender := connect(t, database.Address(owner, database.Name()))
	expect.NoError(t, database.Try(t.Context(), owner, addA))
	if _, err := find(t.Context(), sender, "a"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("the row stays: %v", err)
	}
	expect.NoError(t, database.Run(t.Context(), owner, addA))
	if err := database.Try(t.Context(), owner, addA); err == nil {
		t.Error("a second row with the same key gave no fault")
	}
}

func TestWrongParametersAreRefused(t *testing.T) {
	t.Parallel()
	// The pool opens no connection before its first query. So an answer of the network shows a value that nobody refused.
	pool, sender := connect(t, "postgres://127.0.0.1:1/none")
	logger := slog.New(slog.DiscardHandler)
	guard := expect.Must(postgres.NewGuard(time.Second, postgres.IsAway))
	second := func(_ any, err error) error { return err }
	expect.RefuseAll(t, []expect.WrongCall{
		{Function: "NewSender", Parameter: "pool", Call: func() error { return second(postgres.NewSender(nil, rule())) }},
		{Function: "NewSender", Parameter: "IsValid", Call: func() error { return second(postgres.NewSender(pool, postgres.Rule{Text: "a"})) }},
		{Function: "NewSender", Parameter: "Text", Call: func() error { return second(postgres.NewSender(pool, postgres.Rule{IsValid: rule().IsValid})) }},
		{Function: "WithTx", Parameter: "tx", Call: func() error { _ = sender.WithTx(nil); return nil }},
		{Function: "Execute", Parameter: "name", Call: func() error { return second(sender.Execute(t.Context(), addThing, postgres.Values{"name": ""})) }},
		{Function: "One", Parameter: "name", Call: func() error { return second(find(t.Context(), sender, "")) }},
		{Function: "Many", Parameter: "name", Call: func() error {
			return second(postgres.Many(t.Context(), sender, findThings, postgres.Values{"name": 1}, pgx.RowTo[string]))
		}},
		{Function: "NewGuard", Parameter: "pause", Call: func() error { return second(postgres.NewGuard(0, postgres.IsAway)) }},
		{Function: "NewGuard", Parameter: "isAway", Call: func() error { return second(postgres.NewGuard(time.Second, nil)) }},
		{Function: "Ask", Parameter: "question", Call: func() error { return guard.Ask(t.Context(), nil) }},
		{Function: "Try", Parameter: "role", Call: func() error { return new(postgrestest.Database).Try(t.Context(), "", "") }},
		{Function: "Migrate", Parameter: "logger", Call: func() error { return postgres.Migrate(t.Context(), nil, "", files()) }},
		{Function: "Migrate", Parameter: "files", Call: func() error { return postgres.Migrate(t.Context(), logger, "", nil) }},
	})
	if err := postgres.Migrate(t.Context(), logger, "port=s3cret", files()); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("a wrong address gave %v", err)
	}
}

// The old version of the service still uses the tables, so a migration that fails must change nothing.
func TestAMigrationThatFailsChangesNothing(t *testing.T) {
	t.Parallel()
	database := newDatabase(t)
	logger, address := slog.New(slog.DiscardHandler), database.Address(owner, database.Name())
	for name, test := range map[string]struct {
		files fs.FS
		fault string
	}{
		"wrong statement": {expect.Must(fs.Sub(broken, "broken")), "migrate: "},
		"no file":         {embed.FS{}, "read the migrations: "},
	} {
		if err := postgres.Migrate(t.Context(), logger, address, test.files); err == nil || !strings.Contains(err.Error(), test.fault) {
			t.Errorf("%s: got the error %v, want %q", name, err, test.fault)
		}
	}
	expect.NoError(t, database.Run(t.Context(), owner, noHalf))
	expect.NoError(t, postgres.Migrate(t.Context(), logger, address, files()))
}
