package connect

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"net"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// guarded is a guard with names of its own; a name can lead elsewhere the
// second time.
func guarded(t *testing.T, allow string, never []Never, names map[string][]string) *Guard {
	t.Helper()
	g, err := NewGuard(allow, never)
	if err != nil {
		t.Fatal(err)
	}
	g.lookup = func(_ context.Context, host string) ([]netip.Addr, error) {
		if len(names[host]) == 0 {
			return nil, errors.New("no such host")
		}
		var out []netip.Addr
		for _, a := range strings.Split(names[host][0], " ") {
			out = append(out, netip.MustParseAddr(a))
		}
		if len(names[host]) > 1 {
			names[host] = names[host][1:]
		}
		return out, nil
	}
	return g
}

func codeOf(err error) string {
	var f *Fault
	if errors.As(err, &f) {
		return string(f.Kind) + " " + f.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func TestGuardList(t *testing.T) {
	for _, bad := range []string{"*.example.org", "db.example.org:0", "db.example.org:99999", "db:x", "10.0.0.0/40", "https://db", "a..b", ".", "db example", "[::1:5432", "::ffff:10.0.0.0/104"} {
		if _, err := NewGuard(bad, nil); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	for _, c := range []struct {
		allow, host string
		port        int
		plain       bool
		code        string
	}{
		{"", "db.example.org", 5432, false, "closed allow"},
		{" , ", "db.example.org", 5432, false, "closed allow"},
		{"db.example.org", "db.example.org", 5432, false, ""},
		{"db.example.org", "DB.example.org.", 443, false, ""},
		{"db.example.org", "db.example.org", 5433, false, "closed allow"},
		{"db.example.org:5433", "db.example.org", 5433, false, ""},
		{"db.example.org:5433", "db.example.org", 5432, false, "closed allow"},
		{"db.example.org", "db.example.org", 5432, true, "closed allow"},
		{"db.example.org;plain", "db.example.org", 5432, true, ""},
		{".example.org:443", "api.example.org", 443, false, ""},
		{".example.org:443", "example.org", 443, false, "closed allow"},
		{".example.org:443", "badexample.org", 443, false, "closed allow"},
		{"10.20.0.0/16:5432", "10.20.3.4", 5432, false, ""},
		{"10.20.0.0/16:5432", "10.21.3.4", 5432, false, "closed allow"},
		{"10.20.0.0/16:5432", "any.example.org", 5432, false, ""}, // the address decides later
		{"[fd12::7]:5432", "fd12::7", 5432, false, ""},
		{"fd12::/16:5432", "fd12::9", 5432, false, ""},
		{"0.0.0.0/0", "169.254.169.254", 443, false, "closed never"},
		{"0.0.0.0/0", "0.0.0.0", 443, false, "closed never"},
		{"0.0.0.0/0", "127.0.0.1", 443, false, "closed allow"},
		{"127.0.0.0/8", "127.0.0.1", 443, false, ""},
		{"::1/128", "::1", 443, false, ""},
		{"::/0", "::1", 443, false, "closed allow"},
		{"::/0,0.0.0.0/0", "::ffff:169.254.169.254", 443, false, "closed never"},
		{"::/0", "64:ff9b::a9fe:a9fe", 443, false, "closed never"},
		{"::/0", "fd00:ec2::254", 443, false, "closed never"},
		{"::/0", "fe80::1", 443, false, "closed never"},
		{"0.0.0.0/0", "224.0.0.1", 443, false, "closed never"},
		{"0.0.0.0/0", "255.255.255.255", 443, false, "closed never"},
	} {
		g, err := NewGuard(c.allow, nil)
		if err != nil {
			t.Fatalf("%q: %v", c.allow, err)
		}
		if got := codeOf(g.May(c.host, c.port, c.plain)); got != c.code {
			t.Errorf("%q, %s:%d plain %v: %q, not %q", c.allow, c.host, c.port, c.plain, got, c.code)
		}
	}
	var none *Guard
	if codeOf(none.May("db", 5432, false)) != "closed allow" {
		t.Error("no guard at all lets something out")
	}
	if _, err := none.Dial("", false)(context.Background(), "tcp", "127.0.0.1:1"); codeOf(err) != "closed allow" {
		t.Error("no guard at all dials")
	}
}

// what the names lead to decides, all of it, at the time of the call
func TestGuardAddresses(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "93.184.216.99")
	own := []Never{{Host: "own-db", Port: 5432, Database: "cm"}, {Host: "copy-db", Port: 5432, Database: "cm"}}
	at := map[string][]string{
		"localhost": {"127.0.0.1"},
		"own-db":    {"93.184.216.40"},
		"copy-db":   {"10.9.9.9"},
	}
	for _, c := range []struct {
		allow, leads, database, code string
	}{
		{"x.example.org", "93.184.216.34", "other", ""},
		{"x.example.org", "93.184.216.34 10.0.0.1", "other", "closed private"},
		{"x.example.org", "10.0.0.1", "other", "closed private"},
		{"x.example.org", "100.64.3.4", "other", "closed private"},
		{"x.example.org", "127.0.0.1", "other", "closed private"},
		{"x.example.org", "::1", "other", "closed private"},
		{"x.example.org", "169.254.169.254", "other", "closed never"},
		{"x.example.org", "::ffff:169.254.169.254", "other", "closed never"},
		{"x.example.org,10.0.0.0/8", "10.0.0.1", "other", ""},
		{"10.0.0.0/8", "10.0.0.1", "other", ""},
		{"10.0.0.0/8", "11.0.0.1", "other", "closed allow"},
		{"x.example.org", "93.184.216.40", "cm", "closed never"},
		{"x.example.org", "::ffff:93.184.216.40", "cm", "closed never"},
		{"x.example.org", "93.184.216.40", "other", ""},
		{"x.example.org", "93.184.216.40", "", "closed never"},
		{"10.0.0.0/8", "10.9.9.9", "cm", "closed never"},
		{"x.example.org", "93.184.216.99", "other", "closed never"},
	} {
		at["x.example.org"] = []string{c.leads}
		g := guarded(t, c.allow, own, at)
		if _, err := g.check(context.Background(), c.database, false, "x.example.org", 5432); codeOf(err) != c.code {
			t.Errorf("%q to %s, %q: %q, not %q", c.allow, c.leads, c.database, codeOf(err), c.code)
		}
	}

	// first outside, then inside
	at["x.example.org"] = []string{"93.184.216.34", "10.0.0.1"}
	g := guarded(t, "x.example.org", own, at)
	for i, want := range []string{"", "closed private"} {
		if _, err := g.check(context.Background(), "other", false, "x.example.org", 5432); codeOf(err) != want {
			t.Errorf("call %d: %q, not %q", i+1, codeOf(err), want)
		}
	}
	// an own name that is not found any more: where it led last
	at["x.example.org"] = []string{"93.184.216.40"}
	g = guarded(t, "x.example.org", own, at)
	_, _ = g.check(context.Background(), "cm", false, "x.example.org", 5432)
	delete(at, "own-db")
	if _, err := g.check(context.Background(), "cm", false, "x.example.org", 5432); codeOf(err) != "closed never" {
		t.Errorf("the own database without its name: %v", err)
	}
	delete(at, "x.example.org")
	if _, err := g.check(context.Background(), "cm", false, "x.example.org", 5432); codeOf(err) != "down name" {
		t.Errorf("a name nobody knows: %v", err)
	}
}

func TestGuardDials(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	near := "127.0.0.0/8:" + strconv.Itoa(port)
	at := map[string][]string{"here": {"127.0.0.1"}, "localhost": {"127.0.0.1"}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	to := net.JoinHostPort("here", strconv.Itoa(port))
	for _, c := range []struct {
		allow, database string
		never           []Never
		plain           bool
		code            string
	}{
		{near, "x", nil, false, ""},
		{near, "x", nil, true, "closed allow"},
		{near + ";plain", "x", nil, true, ""},
		{"", "x", nil, false, "closed allow"},
		{near, "x", []Never{{"localhost", port, "x"}}, false, "closed never"},
		{near, "x", []Never{{"/run/postgresql", port, "x"}}, false, "closed never"},
		{near, "x", []Never{{"localhost", port, "y"}}, false, ""},
		{near, "", []Never{{"localhost", port, "y"}}, false, "closed never"},
	} {
		conn, err := guarded(t, c.allow, c.never, at).Dial(c.database, c.plain)(ctx, "tcp", to)
		if codeOf(err) != c.code {
			t.Errorf("%q %v: %q, not %q", c.allow, c.never, codeOf(err), c.code)
		}
		if err == nil {
			conn.Close()
		}
	}
	g := guarded(t, near, nil, at)
	if _, err := g.Dial("x", false)(ctx, "unix", "/run/x.sock:1"); codeOf(err) != "closed allow" {
		t.Errorf("a socket: %v", err)
	}
	ln.Close()
	if _, err := g.Dial("x", false)(ctx, "tcp", to); codeOf(err) != "down connect" {
		t.Errorf("nobody there: %v", err)
	}
}

// what is under pkg can be used by itself
func TestNothingFromInside(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			if strings.Contains(i.Path.Value, "Case-Management/backend/internal") {
				t.Errorf("%s imports %s", path, i.Path.Value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
