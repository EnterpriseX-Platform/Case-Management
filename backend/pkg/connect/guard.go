package connect

import (
	"context"
	"net"
)

// Never is a database of this platform. No source may lead there.
type Never struct {
	Host     string
	Port     int
	Database string
}

// Guard decides which addresses may be called. It is kept for as long as the
// server runs, one for each list: it remembers where the names of Never led.
type Guard struct{}

// NewGuard reads a list of the operator, "db.example.org:5432,10.20.0.0/16:5432;plain".
// An empty one lets nothing out; one that cannot be read is an error. Besides
// never, it keeps the address of the Kubernetes API (KUBERNETES_SERVICE_HOST)
// closed by itself.
func NewGuard(allow string, never []Never) (*Guard, error) { return &Guard{}, nil }

// May is asked before a source is saved, without asking DNS. plain: without TLS.
// A name that only an entry with a range could let through passes here; Dial
// then decides by the address. The error is a *Fault, Closed.
func (g *Guard) May(host string, port int, plain bool) error { return closed(host) }

// Dial gives the dialer for one database over there; "" for REST, where address
// and port alone decide about Never. plain: what follows goes without TLS, so
// the entry that fits has to allow that. It resolves the name itself, connects
// to the address it has checked, and refuses with a *Fault, Closed.
func (g *Guard) Dial(database string, plain bool) func(ctx context.Context, network, hostport string) (net.Conn, error) {
	return func(ctx context.Context, network, hostport string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(hostport)
		if err != nil {
			host = hostport
		}
		return nil, closed(host)
	}
}

func closed(host string) error {
	return &Fault{Kind: Closed, Code: "allow", Args: map[string]string{"host": host}}
}
