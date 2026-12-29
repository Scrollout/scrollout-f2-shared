// Package postgres sends the text of .sql files to PostgreSQL. It has no SQL text of its own.
// Each query is an embed.FS with one file. Only go:embed can fill it, so the compiler refuses a text as a query.
package postgres

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// Values are the parameters of a query by their names, without @. PostgreSQL gets them apart from the text.
// A missing or an unknown name is an error.
type Values = pgx.StrictNamedArgs

// Rule says which values the queries of a service accept.
type Rule struct {
	// IsValid has a condition for each type that a query uses. A new type needs its own one.
	IsValid func(value any) bool
	// Text says to a person which values are valid.
	Text string
}

// database is a connection pool or a transaction.
type database interface {
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
}

// Sender is the only way of a service to send a query.
type Sender struct {
	database database
	rule     Rule
}

// NewSender sends each query through a connection of the pool.
func NewSender(pool *pgxpool.Pool, rule Rule) (*Sender, error) {
	if err := errors.Join(assert.Present("pool", pool), assert.Present("IsValid", rule.IsValid), assert.Text("Text", rule.Text)); err != nil {
		return nil, err
	}
	return &Sender{database: pool, rule: rule}, nil
}

// WithTx sends each query in the transaction.
func (s *Sender) WithTx(tx pgx.Tx) *Sender {
	assert.Require(assert.Present("tx", tx))
	return &Sender{database: tx, rule: s.rule}
}

// send is the only place that gives a text to PostgreSQL. It refuses each wrong value first.
func (s *Sender) send(ctx context.Context, file embed.FS, values Values) (pgx.Rows, error) {
	var faults error
	for name, value := range values {
		isValid := s.rule.IsValid(value)
		faults = errors.Join(faults, assert.Parameter(name, isValid, s.rule.Text))
	}
	if faults != nil {
		return nil, faults
	}
	entries, err := file.ReadDir(".")
	if err != nil {
		return nil, err
	}
	if len(entries) != 1 {
		return nil, fmt.Errorf("%d files for one query", len(entries))
	}
	text, err := file.ReadFile(entries[0].Name())
	if err != nil {
		return nil, err
	}
	return s.database.Query(ctx, string(text), values)
}

// Execute gives the number of changed rows.
func (s *Sender) Execute(ctx context.Context, file embed.FS, values Values) (int64, error) {
	rows, err := s.send(ctx, file, values)
	if err != nil {
		return 0, err
	}
	rows.Close()
	return rows.CommandTag().RowsAffected(), rows.Err()
}

// One gives the first row, or pgx.ErrNoRows.
func One[T any](ctx context.Context, s *Sender, file embed.FS, values Values, read pgx.RowToFunc[T]) (T, error) {
	rows, err := s.send(ctx, file, values)
	if err != nil {
		var none T
		return none, err
	}
	return pgx.CollectOneRow(rows, read)
}

// Many gives all rows.
func Many[T any](ctx context.Context, s *Sender, file embed.FS, values Values, read pgx.RowToFunc[T]) ([]T, error) {
	rows, err := s.send(ctx, file, values)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, read)
}
