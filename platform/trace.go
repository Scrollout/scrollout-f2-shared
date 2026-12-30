package platform

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

const (
	parentHeader = "Traceparent"
	stateHeader  = "Tracestate"
	// Each vendor passes on at least 512 characters of tracestate (W3C Trace Context, section 3.3.1.5).
	maxState = 512

	parentIDLength = 16
)

// Trace is the trace context of one request, as in W3C Trace Context.
type Trace struct {
	traceID string
	spanID  string
	flags   string
	state   string
}

// TraceID is the same in all services that work on one request.
func (t Trace) TraceID() string { return t.traceID }

// NewTrace starts a trace with random IDs.
func NewTrace() Trace {
	const traceIDLength = 32
	return Trace{traceID: randomHex(traceIDLength), spanID: randomHex(parentIDLength), flags: "00"}
}

// TraceFromHeader continues the trace of the caller with an own span ID. Without a correct one, it starts a new trace.
func TraceFromHeader(header http.Header) Trace {
	values := header.Values(parentHeader)
	if len(values) != 1 {
		return NewTrace()
	}
	trace, valid := parseParent(values[0])
	if !valid {
		return NewTrace()
	}
	if state := strings.Join(header.Values(stateHeader), ","); len(state) <= maxState {
		trace.state = state
	}
	trace.spanID = randomHex(parentIDLength)
	return trace
}

// setHeader passes the trace on to the next service.
func (t Trace) setHeader(header http.Header) {
	header.Set(parentHeader, "00-"+t.traceID+"-"+t.spanID+"-"+t.flags)
	if t.state != "" {
		header.Set(stateHeader, t.state)
	}
}

// PassTrace gives a copy of a request to another service, with the trace of its context. Without one, it starts a new trace.
func PassTrace(r *http.Request) *http.Request {
	assert.Require(assert.Parameter("r", r != nil && r.Header != nil, "use a request of http.NewRequestWithContext"))
	trace, found := TraceFrom(r.Context())
	if !found {
		trace = NewTrace()
	}
	r = r.Clone(r.Context())
	trace.setHeader(r.Header)
	return r
}

// parseParent reads the header traceparent.
func parseParent(value string) (Trace, bool) {
	// Version, trace ID, parent ID and flags. A later version can add fields after the flags.
	parentFormat := regexp.MustCompile(`^([0-9a-f]{2})-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})(-.*)?$`)
	parts := parentFormat.FindStringSubmatch(value)
	if len(parts) == 0 || parts[1] == "ff" || (parts[1] == "00" && parts[5] != "") {
		return Trace{}, false
	}
	trace := Trace{traceID: parts[2], spanID: parts[3], flags: parts[4]}
	if strings.Trim(trace.traceID, "0") == "" || strings.Trim(trace.spanID, "0") == "" {
		return Trace{}, false
	}
	return trace, true
}

// randomHex never gives only zeros in practice: the chance is 1 to 2^64 for the shorter ID.
func randomHex(length int) string {
	value := make([]byte, length/2)
	// Read never returns an error. The program ends if the system has no random numbers.
	_, _ = rand.Read(value)
	return hex.EncodeToString(value)
}

type traceKey struct{}

// WithTrace puts the trace into the context, for the log and for calls to other services.
func WithTrace(ctx context.Context, trace Trace) context.Context {
	assert.Require(assert.Parameter("trace", trace != Trace{}, "use NewTrace or TraceFromHeader"))
	return context.WithValue(ctx, traceKey{}, trace)
}

// TraceFrom returns the trace of the context.
func TraceFrom(ctx context.Context) (Trace, bool) {
	trace, found := ctx.Value(traceKey{}).(Trace)
	return trace, found
}
