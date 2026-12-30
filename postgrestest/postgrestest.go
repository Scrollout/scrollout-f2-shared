// Package postgrestest gives each test its own database on a real PostgreSQL, with the real roles and migrations.
package postgrestest

import (
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Scrollout/scrollout-f2-shared/assert"
	"github.com/Scrollout/scrollout-f2-shared/postgres"
)

//go:embed create.sql
var createDatabase string

//go:embed drop.sql
var dropDatabase string

//go:embed schema.sql
var prepareSchema string

const superuser = "postgres"

// owners are the logins that can own a test database: one for each service with a database, and the one of the example.
// A new service needs its login here.
var owners = []string{"admin-ui-migrate", "config-migrate", "example-owner"}

// Database is the database of one test.
type Database struct {
	server url.URL
	name   string
}

// New creates the tables of the migrations with the login of their owner, which must be in the list owners. After the test, it deletes the database.
// F2_TEST_POSTGRES is the address of the server.
func New(t testing.TB, owner string, migrations fs.FS) *Database {
	t.Helper()
	address := os.Getenv("F2_TEST_POSTGRES")
	server, err := url.Parse(address)
	if err = errors.Join(err,
		assert.Text("F2_TEST_POSTGRES", address),
		assert.Parameter("owner", slices.Contains(owners, owner), "set a login of the fixed list"),
		assert.Present("migrations", migrations),
	); err != nil {
		t.Fatal(err)
	}
	database := &Database{server: *server}
	if err := database.create(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The context of the test ends before this function.
		if err := database.Drop(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	if err := database.Run(t.Context(), superuser, prepareSchema); err != nil {
		t.Fatal(err)
	}
	if err := postgres.Migrate(t.Context(), slog.New(slog.DiscardHandler), database.Address(owner, database.name), migrations); err != nil {
		t.Fatal(err)
	}
	return database
}

// create takes the first free name of a fixed list, from a random place on. Tests of several packages run at the same time.
func (d *Database) create(ctx context.Context, owner string) error {
	const names = 1000
	first, err := rand.Int(rand.Reader, big.NewInt(names))
	if err != nil {
		return err
	}
	for i := range names {
		d.name = fmt.Sprintf("test_%03d", (int(first.Int64())+i)%names)
		err := run(ctx, d.Address(superuser, superuser), strings.ReplaceAll(withName(createDatabase, d.name), "test_owner", owner))
		if !isInUse(err) {
			return err
		}
	}
	return errors.New("no name for a test database is free")
}

// isInUse knows the code of a name that is in use, and the one if another test takes it at the same moment.
func isInUse(err error) bool {
	fault, found := errors.AsType[*pgconn.PgError](err)
	return found && slices.Contains([]string{"42P04", "23505"}, fault.Code)
}

// withName puts a name of the fixed list into the text. PostgreSQL accepts no parameter for the name of a database.
func withName(text, name string) string { return strings.ReplaceAll(text, "test_name", name) }

// Name is the name of the database.
func (d *Database) Name() string { return d.name }

// Server is the host and the port of PostgreSQL.
func (d *Database) Server() string { return d.server.Host }

// Through is the same database with another host and port, which must pass the connection on to the server.
func (d *Database) Through(t testing.TB, host string) *Database {
	t.Helper()
	if err := assert.Text("host", host); err != nil {
		t.Fatal(err)
	}
	through := *d
	through.server.Host = host
	return &through
}

// Address is a connection string for a role and a database.
func (d *Database) Address(role, database string) string {
	assert.Require(errors.Join(assert.Text("role", role), assert.Text("database", database)))
	address := d.server
	address.User = url.User(role)
	address.Path = "/" + database
	return address.String()
}

// Run sends the statements of a test file in one transaction, with the login of a role. An empty text only opens the database.
func (d *Database) Run(ctx context.Context, role, sql string, parameters ...any) error {
	if err := assert.Text("role", role); err != nil {
		return err
	}
	return run(ctx, d.Address(role, d.name), sql, parameters...)
}

// Try sends the statements in one transaction and then takes them back, so the state stays for other attempts.
func (d *Database) Try(ctx context.Context, role, sql string) (err error) {
	if err = assert.Text("role", role); err != nil {
		return err
	}
	connection, err := pgx.Connect(ctx, d.Address(role, d.name))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, connection.Close(ctx)) }()
	transaction, err := connection.Begin(ctx)
	if err != nil {
		return err
	}
	return errors.Join(send(ctx, connection, sql), transaction.Rollback(ctx))
}

// Drop deletes the database, so each later call of its stores fails.
func (d *Database) Drop(ctx context.Context) error {
	return run(ctx, d.Address(superuser, superuser), withName(dropDatabase, d.name))
}

// Connect only opens a database of the server and closes it again.
func (d *Database) Connect(ctx context.Context, role, database string) error {
	return run(ctx, d.Address(role, database), "")
}

func run(ctx context.Context, address, sql string, parameters ...any) (err error) {
	connection, err := pgx.Connect(ctx, address)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, connection.Close(ctx)) }()
	return send(ctx, connection, sql, parameters...)
}

func send(ctx context.Context, connection *pgx.Conn, sql string, parameters ...any) error {
	_, err := connection.Exec(ctx, sql, parameters...) //nolint:forbidigo // The text comes only from the .sql files of the tests.
	return err
}
