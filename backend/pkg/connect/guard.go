package connect

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Never is a database of this platform. No source may lead there.
type Never struct {
	Host     string
	Port     int
	Database string // "" = every one at this address
}

// Guard decides which addresses may be called. It is kept for as long as the
// server runs, one for each list: it remembers where the names of Never led.
type Guard struct {
	allow  []allowed
	never  []Never
	kube   string
	lookup func(ctx context.Context, host string) ([]netip.Addr, error)

	mu   sync.Mutex
	last map[string][]netip.Addr // where an own name led when it was found last
}

// allowed is one entry of the list of the operator.
type allowed struct {
	name  string       // "db.example.org", or ".example.org" for everything below
	net   netip.Prefix // or a range
	port  int          // 0 = the usual two
	plain bool
}

// NewGuard reads a list of the operator, "db.example.org:5432,10.20.0.0/16:5432;plain".
// An empty one lets nothing out; one that cannot be read is an error. Besides
// never, it keeps the address of the Kubernetes API (KUBERNETES_SERVICE_HOST)
// closed by itself.
func NewGuard(allow string, never []Never) (*Guard, error) {
	g := &Guard{
		never: slices.Clone(never),
		kube:  hostName(os.Getenv("KUBERNETES_SERVICE_HOST")),
		last:  map[string][]netip.Addr{},
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
	}
	for i, n := range g.never {
		// a socket or no name at all is this machine
		if g.never[i].Host = hostName(n.Host); n.Host == "" || strings.HasPrefix(n.Host, "/") {
			g.never[i].Host = "localhost"
		}
	}
	for _, s := range strings.Split(allow, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		e, err := readAllowed(s)
		if err != nil {
			return nil, err
		}
		g.allow = append(g.allow, e)
	}
	return g, nil
}

func readAllowed(s string) (allowed, error) {
	e := allowed{}
	bad := fmt.Errorf("this entry cannot be read: %q", s)
	rest := strings.ToLower(s)
	if at, ok := strings.CutSuffix(rest, ";plain"); ok {
		rest, e.plain = strings.TrimSpace(at), true
	}
	if a, err := netip.ParseAddr(rest); err == nil { // an address alone, IPv6 without brackets too
		e.net = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		return e, nil
	}
	// a range of IPv6 has colons of its own, before the slash
	if i := strings.LastIndexByte(rest, ':'); i >= 0 && i > strings.LastIndexByte(rest, '/') && i > strings.LastIndexByte(rest, ']') {
		p, err := strconv.Atoi(rest[i+1:])
		if err != nil || p < 1 || p > 65535 {
			return e, bad
		}
		rest, e.port = rest[:i], p
	}
	if in, ok := strings.CutPrefix(rest, "["); ok {
		if rest, ok = strings.CutSuffix(in, "]"); !ok {
			return e, bad
		}
	}
	if a, err := netip.ParseAddr(rest); err == nil {
		e.net = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		return e, nil
	}
	if strings.Contains(rest, "/") {
		p, err := netip.ParsePrefix(rest)
		if err != nil || p.Addr().Is4In6() {
			return e, bad
		}
		e.net = p.Masked()
		return e, nil
	}
	if rest = strings.TrimSuffix(rest, "."); strings.Trim(rest, ".") == "" || strings.Contains(rest, "..") {
		return e, bad
	}
	for _, r := range rest {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '.' && r != '-' && r != '_' {
			return e, bad
		}
	}
	e.name = rest
	return e, nil
}

func hostName(s string) string { return strings.TrimSuffix(strings.ToLower(s), ".") }

func (e allowed) on(port int, plain bool) bool {
	return (e.port == port || e.port == 0 && (port == 5432 || port == 443)) && (e.plain || !plain)
}

func (e allowed) names(host string) bool {
	return e.name != "" && (e.name == host || e.name[0] == '.' && strings.HasSuffix(host, e.name))
}

// May is asked before a source is saved, without asking DNS. plain: without TLS.
// A name that only an entry with a range could let through passes here; Dial
// then decides by the address. The error is a *Fault, Closed.
func (g *Guard) May(host string, port int, plain bool) error {
	host = hostName(host)
	if g == nil {
		return refuse("allow", host, port, plain)
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return g.address(a, host, port, plain)
	}
	for _, e := range g.allow {
		if e.on(port, plain) && (e.names(host) || e.net.IsValid()) {
			return nil
		}
	}
	return refuse("allow", host, port, plain)
}

// address decides about one address, all but the own databases.
func (g *Guard) address(a netip.Addr, host string, port int, plain bool) error {
	a, ok := inner(a)
	if !ok || closedAlways(a) {
		return refuse("never", host, port, plain)
	}
	private := inside(a)
	named := false
	for _, e := range g.allow {
		if !e.on(port, plain) {
			continue
		}
		if e.net.IsValid() {
			// this machine itself only by a range that names nothing else
			if e.net.Contains(a) && (!a.IsLoopback() || e.net.Addr().IsLoopback() && (e.net.Bits() >= 8 && a.Is4() || e.net.Bits() == 128)) {
				return nil
			}
		} else if e.names(host) {
			named = true
		}
	}
	switch {
	case named && !private:
		return nil
	case named:
		return refuse("private", host, port, plain)
	}
	return refuse("allow", host, port, plain)
}

var (
	nat64  = netip.MustParsePrefix("64:ff9b::/96")
	sixTo4 = netip.MustParsePrefix("2002::/16")
	old4   = netip.MustParsePrefix("::/96")

	never = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("255.255.255.255/32"),
		netip.MustParsePrefix("fd00:ec2::254/128"),
	}
	special = []netip.Prefix{ // besides those netip knows as private
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("64:ff9b:1::/48"),
		netip.MustParsePrefix("fec0::/10"),
	}
)

// inner is the IPv4 address inside an IPv6 one, else the address itself; not
// ok with a zone, which only local ones have.
func inner(a netip.Addr) (netip.Addr, bool) {
	if a.Zone() != "" {
		return a, false
	}
	if a = a.Unmap(); a.Is4() {
		return a, true
	}
	b := a.As16()
	switch {
	case nat64.Contains(a), old4.Contains(a) && !a.IsLoopback() && !a.IsUnspecified():
		return netip.AddrFrom4([4]byte(b[12:16])), true
	case sixTo4.Contains(a):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	}
	return a, true
}

func closedAlways(a netip.Addr) bool {
	return a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() ||
		slices.ContainsFunc(never, func(p netip.Prefix) bool { return p.Contains(a) })
}

func inside(a netip.Addr) bool {
	return a.IsPrivate() || !a.IsGlobalUnicast() ||
		slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(a) })
}

// Dial gives the dialer for one database over there; "" for REST, where address
// and port alone decide about Never. plain: what follows goes without TLS, so
// the entry that fits has to allow that. It resolves the name itself, connects
// to the address it has checked, and refuses with a *Fault, Closed. No such
// name and no connection are a *Fault too: Down, "name" and "connect".
func (g *Guard) Dial(database string, plain bool) func(ctx context.Context, network, hostport string) (net.Conn, error) {
	return func(ctx context.Context, network, hostport string) (net.Conn, error) {
		h, p, err := net.SplitHostPort(hostport)
		port, perr := strconv.Atoi(p)
		if err != nil || perr != nil || !strings.HasPrefix(network, "tcp") {
			return nil, refuse("allow", hostport, 5432, false)
		}
		to, err := g.check(ctx, database, plain, hostName(h), port)
		if err != nil {
			return nil, err
		}
		for i, a := range to {
			var c net.Conn
			if c, err = dialOne(ctx, netip.AddrPortFrom(a.Unmap(), uint16(port)), len(to)-i); err == nil {
				return c, nil
			}
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, &Fault{Kind: Down, Code: "connect"}
	}
}

// check gives the addresses of a host, all of them good.
func (g *Guard) check(ctx context.Context, database string, plain bool, host string, port int) ([]netip.Addr, error) {
	if err := g.May(host, port, plain); err != nil {
		return nil, err
	}
	to, err := g.resolve(ctx, host)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, &Fault{Kind: Down, Code: "name"}
	}
	for _, a := range to {
		if err := g.address(a, host, port, plain); err != nil {
			return nil, err
		}
	}
	own := func(name string) bool {
		if name == host {
			return true
		}
		// nothing known of an own name: better none than the wrong one
		at := g.own(ctx, name)
		return len(at) == 0 || slices.ContainsFunc(to, func(a netip.Addr) bool {
			a, _ = inner(a)
			return slices.Contains(at, a)
		})
	}
	if g.kube != "" && own(g.kube) {
		return nil, refuse("never", host, port, plain)
	}
	for _, n := range g.never {
		if n.Port == port && (database == "" || n.Database == "" || n.Database == database) && own(n.Host) {
			return nil, refuse("never", host, port, plain)
		}
	}
	return to, nil
}

func (g *Guard) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{a}, nil
	}
	to, err := g.lookup(ctx, host)
	if err == nil && len(to) == 0 {
		err = errors.New("no address")
	}
	return to, err
}

// own is where a name of this platform leads now, else where it led last.
func (g *Guard) own(ctx context.Context, name string) []netip.Addr {
	to, err := g.resolve(ctx, name)
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil {
		return g.last[name]
	}
	at := make([]netip.Addr, len(to))
	for i, a := range to {
		at[i], _ = inner(a)
	}
	if name == "localhost" { // whatever the file of hosts says
		at = append(at, netip.MustParseAddr("127.0.0.1"), netip.IPv6Loopback())
	}
	g.last[name] = at
	return at
}

// dialOne connects to exactly this address, in its share of the time.
func dialOne(ctx context.Context, to netip.AddrPort, left int) (net.Conn, error) {
	if end, ok := ctx.Deadline(); ok && left > 1 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Until(end)/time.Duration(left))
		defer cancel()
	}
	d := net.Dialer{ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(address)
		if err != nil || a.Port() != to.Port() || a.Addr().Unmap() != to.Addr().Unmap() {
			return errors.New("not the address that was checked")
		}
		return nil
	}}
	return d.DialContext(ctx, "tcp", to.String())
}

// refuse names the host as the operator has to write it into the list.
func refuse(code, host string, port int, plain bool) error {
	f := &Fault{Kind: Closed, Code: code}
	if code == "never" {
		return f
	}
	if port != 5432 && port != 443 {
		host = net.JoinHostPort(host, strconv.Itoa(port))
	}
	if plain {
		host += ";plain"
	}
	f.Args = map[string]string{"host": host}
	return f
}

// Trust is how the certificate of a host is checked: against its name, by the
// usual authorities or the one of the Place alone.
func (p *Place) Trust(host string) (*tls.Config, error) {
	c := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if p.CA != "" {
		c.RootCAs = x509.NewCertPool()
		if !c.RootCAs.AppendCertsFromPEM([]byte(p.CA)) {
			return nil, &Fault{Kind: Down, Code: "tls"}
		}
	}
	return c, nil
}
