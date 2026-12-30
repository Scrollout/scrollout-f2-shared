package postgrestest

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Scrollout/scrollout-f2-shared/expect"
)

// Tests of several packages take names from one list at the same time.
func TestOnlyANameInUseLeadsToTheNextName(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		err  error
		want bool
	}{
		"no error":               {nil, false},
		"the database exists":    {&pgconn.PgError{Code: "42P04"}, true},
		"taken at this moment":   {fmt.Errorf("create: %w", &pgconn.PgError{Code: "23505"}), true},
		"no right to create one": {&pgconn.PgError{Code: "42501"}, false},
		"other error":            {errors.New("fault"), false},
	} {
		expect.Equal(t, name, isInUse(test.err), test.want)
	}
}

// refusal is a test that keeps the reason of its end.
type refusal struct {
	testing.TB
	reason string
}

func (r *refusal) Helper() {}

// Fatal ends the function, as the real one does.
func (r *refusal) Fatal(values ...any) { r.reason = fmt.Sprint(values...); panic(r) }

// PostgreSQL accepts no parameter for the owner, so a free name could change the statement.
func TestNewTakesTheOwnerOnlyFromTheFixedList(t *testing.T) {
	t.Parallel()
	for _, owner := range []string{"", "postgres", "Example-Owner", `example-owner"; x`} {
		refused := &refusal{TB: t}
		func() {
			defer func() {
				if fault := recover(); fault != any(refused) {
					t.Errorf("owner %q: New did not refuse it: %v", owner, fault)
				}
			}()
			_ = New(refused, owner, fstest.MapFS{})
		}()
		if !strings.Contains(refused.reason, "owner") || strings.Contains(refused.reason, "SQLSTATE") {
			t.Errorf("owner %q: %s", owner, refused.reason)
		}
	}
}

// An open connection would hold a client of a later test.
func TestTheSilentServerClosesItsConnectionsAfterTheTest(t *testing.T) {
	t.Parallel()
	var connections []net.Conn
	_ = t.Run("silent", func(t *testing.T) { //nolint:paralleltest // The connections are for the time after this part.
		address := SilentServer(t)
		for range 2 {
			connection := expect.Must(new(net.Dialer).DialContext(t.Context(), "tcp", address))
			connections = append(connections, connection)
			expect.Equal(t, "silent", isSilent(connection, 100*time.Millisecond), true)
		}
	})
	for _, connection := range connections {
		expect.Equal(t, "silent after the test", isSilent(connection, 5*time.Second), false)
		_ = connection.Close()
	}
}

// isSilent says that the connection stays open for this time, without an answer.
func isSilent(connection net.Conn, limit time.Duration) bool {
	if err := connection.SetReadDeadline(time.Now().Add(limit)); err != nil {
		return false
	}
	_, err := connection.Read(make([]byte, 1))
	return errors.Is(err, os.ErrDeadlineExceeded)
}
