package platform

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// sender is who sent a request: a program or person.
type sender struct {
	address string
	account string
}

type senderKey struct{}

// WithSender says who sent the request. The log uses it for each warning and error,
// and leaves out an empty one.
func WithSender(ctx context.Context, address string) context.Context {
	return context.WithValue(ctx, senderKey{}, sender{address: address})
}

// WithAccount names the person whose request the context belongs to, by the subject of the identity provider.
// An empty account means that the person is not known.
func WithAccount(ctx context.Context, account string) context.Context {
	known, _ := ctx.Value(senderKey{}).(sender)
	known.account = account
	return context.WithValue(ctx, senderKey{}, known)
}

// knownPerson gives the account and the address of a request that has passed the login, or nothing.
func knownPerson(ctx context.Context) []slog.Attr {
	known, _ := ctx.Value(senderKey{}).(sender)
	if known.account == "" {
		return nil
	}
	return []slog.Attr{slog.String("account", known.account), slog.String("sourceAddress", known.address)}
}

// ForwardedAddress is the last entry of X-Forwarded-For. It is only for a service behind a proxy that sets this header itself.
// Without an IP address there, it is the address of the connection.
func ForwardedAddress(r *http.Request) string {
	forwarded := r.Header.Get("X-Forwarded-For")
	if last := strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:]); isAddress(last) {
		return last
	}
	return ConnectionAddress(r)
}

// ConnectionAddress is the other end of the connection. A header cannot change it.
func ConnectionAddress(r *http.Request) string { return HostOf(r.RemoteAddr) }

func isAddress(text string) bool {
	_, err := netip.ParseAddr(text)
	return err == nil
}

// HostOf leaves out the port of an address. It gives a text without a port as it is.
func HostOf(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	return host
}

// addSender says in a warning or an error who sent the request. It keeps a value that the entry has already.
func addSender(ctx context.Context, record *slog.Record) {
	known, found := ctx.Value(senderKey{}).(sender)
	if !found || record.Level < slog.LevelWarn {
		return
	}
	add := map[string]string{"sourceAddress": known.address, "account": known.account}
	record.Attrs(func(attribute slog.Attr) bool {
		delete(add, attribute.Key)
		return true
	})
	for _, key := range []string{"sourceAddress", "account"} {
		if add[key] != "" {
			record.AddAttrs(slog.String(key, add[key]))
		}
	}
}
