package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// NewLogger writes one JSON object for each line. A line break in a value stays inside its string,
// so no value can add a false log entry.
func NewLogger(out io.Writer, service string, level slog.Level) *slog.Logger {
	assert.Require(errors.Join(assert.Present("out", out), assert.Text("service", service)))
	handler := slog.NewJSONHandler(out, &slog.HandlerOptions{Level: level})
	return slog.New(contextHandler{handler}).With(slog.String("service", service))
}

// contextHandler adds what the context knows: the trace ID to each log line, and the sender of the request to each fault.
type contextHandler struct {
	slog.Handler
}

func (h contextHandler) Handle(ctx context.Context, record slog.Record) error {
	addSender(ctx, &record)
	if trace, found := TraceFrom(ctx); found {
		record.AddAttrs(slog.String("traceId", trace.TraceID()))
	}
	return h.Handler.Handle(ctx, record)
}

func (h contextHandler) WithAttrs(attributes []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attributes)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}

// Observe takes over the trace context of a request, or starts a new trace. It notes the sender, and logs each answer.
// The log has no query and no header, because both can hold a secret. After an unexpected fault, the function fail answers.
// The function sender finds the address of the sender: ForwardedAddress or ConnectionAddress.
func Observe(logger *slog.Logger, sender func(*http.Request) string, next http.Handler, fail http.HandlerFunc) (http.Handler, error) {
	if err := errors.Join(assert.Present("logger", logger), assert.Present("sender", sender), assert.Present("next", next), assert.Present("fail", fail)); err != nil {
		return nil, err
	}
	//nolint:contextcheck // The handler can add the person to the request, so the log reads the context of the request again.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		r = r.WithContext(WithSender(WithTrace(r.Context(), TraceFromHeader(r.Header)), sender(r)))
		answer := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		answerSafely(logger, answer, r, next, fail)
		logger.LogAttrs(r.Context(), slog.LevelInfo, "request answered", append([]slog.Attr{
			slog.String("method", r.Method),
			slog.String("route", r.Pattern),
			slog.Int("status", answer.status),
			slog.Int64("durationMs", time.Since(start).Milliseconds()),
		}, knownPerson(r.Context())...)...)
	}), nil
}

// answerSafely is the one place for unexpected faults. The caller gets a general answer, and only the log has the cause.
func answerSafely(logger *slog.Logger, w *statusWriter, r *http.Request, next http.Handler, fail http.HandlerFunc) {
	defer func() {
		fault := recover()
		if fault == nil {
			return
		}
		logger.ErrorContext(r.Context(), "unexpected fault", slog.String("fault", fmt.Sprint(fault)), slog.String("stack", string(debug.Stack())))
		if w.hasStarted {
			// The caller must not take half an answer for a complete one.
			panic(http.ErrAbortHandler)
		}
		fail(w, r)
	}()
	next.ServeHTTP(w, r)
}

// statusWriter remembers the status code for the log, and if the answer has started.
type statusWriter struct {
	http.ResponseWriter
	status     int
	hasStarted bool
}

func (w *statusWriter) WriteHeader(status int) {
	w.status, w.hasStarted = status, true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(content []byte) (int, error) {
	w.hasStarted = true
	return w.ResponseWriter.Write(content)
}
