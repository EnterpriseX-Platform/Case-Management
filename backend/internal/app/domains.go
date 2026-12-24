package app

// Domains of its own for the site of an app. An administrator writes the
// name down and gets a token; whoever owns the domain puts it into DNS as
//   _case-site.{host}  TXT  {token}
// and only then the domain leads here. Nobody loses anything to a name that
// is only written down: the claim of the one who proves it counts. A daily
// look finds records that are gone; after a week without one the domain is
// switched off, as it may belong to somebody else by then.
//
// Two records: "sitedomain" with the organisation (what its administrators
// see), and "sitehost" with the platform (which organisation and app a proven
// name leads to), as a request to a domain does not say whose it is.

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type siteDomain struct {
	Host    string     `json:"host"`
	App     string     `json:"app"`
	Token   string     `json:"token"`
	By      string     `json:"by"`
	At      time.Time  `json:"at"`
	Checked *time.Time `json:"checked,omitempty"`
	Proven  *time.Time `json:"proven,omitempty"`
	Lost    *time.Time `json:"lost,omitempty"` // since when the record is gone
	Off     *time.Time `json:"off,omitempty"`  // since when the domain leads nowhere
}

type siteHost struct {
	Host   string `json:"host"`
	Tenant string `json:"tenant"` // "" = the home organisation
	App    string `json:"app"`
}

// SiteDomain is a domain as its administrators see it.
type SiteDomain struct {
	Host    string     `json:"host"`
	State   string     `json:"state"` // waiting | proven | lost
	Name    string     `json:"name"`  // of the TXT record
	Value   string     `json:"value"`
	Checked *time.Time `json:"checked,omitempty"`
	Proven  *time.Time `json:"proven,omitempty"`
	Lost    *time.Time `json:"lost,omitempty"`
	Off     *time.Time `json:"off,omitempty"` // when it is (or was) switched off
}

const (
	domainPrefix = "_case-site."
	domainOff    = 7 * 24 * time.Hour
	domainsMost  = 20
)

func (d *siteDomain) view() SiteDomain {
	v := SiteDomain{Host: d.Host, State: "waiting", Name: domainPrefix + d.Host, Value: d.Token, Checked: d.Checked, Proven: d.Proven, Lost: d.Lost, Off: d.Off}
	switch {
	case d.Lost != nil:
		v.State = "lost"
		if d.Off == nil {
			t := d.Lost.Add(domainOff)
			v.Off = &t
		}
	case d.Proven != nil:
		v.State = "proven"
	}
	return v
}

func (d *siteDomain) works() bool { return d.Proven != nil && d.Off == nil }

// ---- names

// domainName brings a name into the form a browser sends it in, and refuses
// what cannot be the domain of a site.
func domainName(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	if u, err := url.Parse(h); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		h = u.Host // somebody pasted the whole address
	}
	h = strings.TrimSuffix(strings.TrimSuffix(h, "/"), ".")
	bad := invalid("%q is not the name of a domain, such as service.example.go.th", raw)
	labels := strings.Split(h, ".")
	if len(labels) < 2 || net.ParseIP(h) != nil {
		return "", bad
	}
	for i, l := range labels {
		x, ok := punycode(l)
		if !ok || x == "" || len(x) > 63 || x[0] == '-' || x[len(x)-1] == '-' || strings.Trim(x, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return "", bad
		}
		labels[i] = x
	}
	h = strings.Join(labels, ".")
	last := labels[len(labels)-1]
	if len(h) > 230 || strings.Trim(last, "0123456789") == "" || contains([]string{"localhost", "local", "internal", "invalid", "arpa"}, last) {
		return "", bad
	}
	if platformHost(h) {
		return "", invalid("%s is the address of the system itself", h)
	}
	return h, nil
}

// platformHost: names the system itself answers at. PLATFORM_HOSTS holds
// further ones; ".example.go.th" means every name below.
func platformHost(h string) bool {
	var names []string
	for _, k := range []string{"PUBLIC_WEB_URL", "CM_PUBLIC_URL", "PUBLIC_URL", "IDP_ISSUER"} {
		if u, err := url.Parse(os.Getenv(k)); err == nil && u.Hostname() != "" {
			names = append(names, u.Hostname())
		}
	}
	names = append(names, strings.FieldsFunc(os.Getenv("PLATFORM_HOSTS"), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' })...)
	return slices.ContainsFunc(names, func(n string) bool {
		n = strings.ToLower(n)
		return n == h || strings.HasPrefix(n, ".") && (strings.HasSuffix(h, n) || h == n[1:])
	})
}

// punycode writes a label with letters outside ASCII as DNS holds it
// (RFC 3492): ตัวอย่าง becomes xn--….
func punycode(label string) (string, bool) {
	// the vowel am is two signs in a domain name
	rs := []rune(strings.NewReplacer("ำ", "ํา", "ຳ", "ໍາ").Replace(label))
	var out []byte
	for _, r := range rs {
		if r < 0x80 {
			out = append(out, byte(r))
		}
	}
	if len(out) == len(rs) {
		return label, true
	}
	if len(rs) > 60 {
		return "", false
	}
	done := len(out)
	if done > 0 {
		out = append(out, '-')
	}
	n, delta, bias, first := rune(0x80), 0, 72, true
	for done < len(rs) {
		next := rune(0x10FFFF)
		for _, r := range rs {
			if r >= n && r < next {
				next = r
			}
		}
		delta += int(next-n) * (done + 1)
		n = next
		for _, r := range rs {
			if r < n {
				delta++
			}
			if r != n {
				continue
			}
			q := delta
			for k := 36; ; k += 36 {
				t := min(max(k-bias, 1), 26)
				if q < t {
					break
				}
				out = append(out, "abcdefghijklmnopqrstuvwxyz0123456789"[t+(q-t)%(36-t)])
				q = (q - t) / (36 - t)
			}
			out = append(out, "abcdefghijklmnopqrstuvwxyz0123456789"[q])
			// how the next numbers are written depends on the last one
			d := delta / 2
			if first {
				d, first = delta/700, false
			}
			d += d / (done + 1)
			k := 0
			for ; d > 35*26/2; k += 36 {
				d /= 35
			}
			bias = k + 36*d/(d+38)
			delta = 0
			done++
		}
		delta++
		n++
	}
	return "xn--" + string(out), true
}

// ---- what administrators do

func (s *Service) domainApp(ctx context.Context, by Actor, app string) error {
	if !by.Has(RoleAdmin) {
		return ErrForbidden
	}
	_, err := s.S.GetApp(ctx, app)
	return err
}

func (s *Service) SiteDomains(ctx context.Context, by Actor, app string) ([]SiteDomain, error) {
	if err := s.domainApp(ctx, by, app); err != nil {
		return nil, err
	}
	all, err := docs[siteDomain](ctx, s, "sitedomain", "")
	out := []SiteDomain{}
	for _, d := range all {
		if d.App == app {
			out = append(out, d.view())
		}
	}
	return out, err
}

func (s *Service) AddSiteDomain(ctx context.Context, by Actor, app, host string) (*SiteDomain, error) {
	if err := s.domainApp(ctx, by, app); err != nil {
		return nil, err
	}
	host, err := domainName(host)
	if err != nil {
		return nil, err
	}
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	d := &siteDomain{Host: host, App: app, By: by.ID, At: s.Now(), Token: "case-site-" + strings.ToLower(base32.StdEncoding.EncodeToString(b))}
	err = s.record(ctx, by, "app.domain.add", "app", app, map[string]any{"host": host}, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "sitedomain"); err != nil {
			return err
		}
		all, err := docs[siteDomain](ctx, s, "sitedomain", "")
		if err != nil {
			return err
		}
		n := 0
		for _, x := range all {
			if x.Host == host && x.App == app {
				return conflict("%s is there already", host)
			}
			if x.Host == host {
				return conflict("%s is with the app %q of your organisation: take it away there first", host, x.App)
			}
			if x.App == app {
				n++
			}
		}
		if n >= domainsMost {
			return invalid("an app has at most %d domains", domainsMost)
		}
		return s.S.PutDoc(ctx, "sitedomain", host, d)
	})
	if err != nil {
		return nil, err
	}
	v := d.view()
	return &v, nil
}

// CheckSiteDomain asks DNS now.
func (s *Service) CheckSiteDomain(ctx context.Context, by Actor, app, host string) (*SiteDomain, error) {
	if err := s.domainApp(ctx, by, app); err != nil {
		return nil, err
	}
	d, err := s.checkDomain(ctx, by, app, strings.ToLower(host))
	if err != nil {
		return nil, err
	}
	v := d.view()
	return &v, nil
}

func (s *Service) DropSiteDomain(ctx context.Context, by Actor, app, host string) error {
	if err := s.domainApp(ctx, by, app); err != nil {
		return err
	}
	host = strings.ToLower(host)
	return s.record(ctx, by, "app.domain.remove", "app", app, map[string]any{"host": host}, func(ctx context.Context) error {
		return s.dropDomain(ctx, app, host)
	})
}

func (s *Service) dropDomain(ctx context.Context, app, host string) error {
	if err := s.S.Lock(store.WithTenant(ctx, store.PlatformTenant), "sitehost "+host); err != nil {
		return err
	}
	var d siteDomain
	if err := s.S.GetDoc(ctx, "sitedomain", host, &d); err != nil {
		return err
	}
	if d.App != app {
		return store.ErrNotFound
	}
	if err := s.freeHost(ctx, &d); err != nil {
		return err
	}
	s.domains.flush(s.tkey(ctx, app))
	return s.S.DeleteDoc(ctx, "sitedomain", host)
}

// dropDomains takes away every domain of an app that is deleted: another app
// may get its key one day.
func (s *Service) dropDomains(ctx context.Context, app string) error {
	all, err := docs[siteDomain](ctx, s, "sitedomain", "")
	if err != nil {
		return err
	}
	for _, d := range all {
		if d.App == app {
			if err := s.dropDomain(ctx, app, d.Host); err != nil {
				return err
			}
		}
	}
	return nil
}

// freeHost takes the name away from this claim, if it is the one that holds it.
func (s *Service) freeHost(ctx context.Context, d *siteDomain) error {
	pctx := store.WithTenant(ctx, store.PlatformTenant)
	var h siteHost
	err := s.S.GetDoc(pctx, "sitehost", d.Host, &h)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if h.Tenant != s.domainTenant(ctx) || h.App != d.App {
		return nil
	}
	return s.S.DeleteDoc(pctx, "sitehost", d.Host)
}

func (s *Service) domainTenant(ctx context.Context) string {
	return firstNonEmpty(store.TenantOf(ctx), s.HomeTenant())
}

// ---- the proof

func (s *Service) lookupTXT(ctx context.Context, name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	look := s.LookupTXT
	if look == nil {
		look = net.DefaultResolver.LookupTXT
	}
	return look(ctx, name)
}

// checkDomain asks DNS and writes down what it said. A server that cannot be
// asked changes nothing.
func (s *Service) checkDomain(ctx context.Context, by Actor, app, host string) (*siteDomain, error) {
	var d siteDomain
	if err := s.S.GetDoc(ctx, "sitedomain", host, &d); err != nil {
		return nil, err
	}
	if d.App != app {
		return nil, store.ErrNotFound
	}
	found, err := s.lookupTXT(ctx, domainPrefix+host)
	var de *net.DNSError
	if err != nil && !(errors.As(err, &de) && de.IsNotFound) {
		return nil, conflict("the name servers could not be asked just now, try again later")
	}
	there, now, was := slices.Contains(trimmed(found), d.Token), s.Now(), ""
	err = s.S.Tx(ctx, func(ctx context.Context) error {
		pctx := store.WithTenant(ctx, store.PlatformTenant)
		if err := s.S.Lock(pctx, "sitehost "+host); err != nil {
			return err
		}
		token := d.Token
		d = siteDomain{}
		if err := s.S.GetDoc(ctx, "sitedomain", host, &d); err != nil {
			return err
		}
		if d.App != app || d.Token != token { // taken away and written down again meanwhile
			return conflict("the domain was changed meanwhile, try again")
		}
		d.Checked = &now
		switch {
		case there && platformHost(host):
			return invalid("%s is the address of the system itself", host)
		case there:
			if err := s.takeHost(ctx, &d, found); err != nil {
				return err
			}
			if d.Proven == nil || d.Lost != nil {
				was = "app.domain.proven"
			}
			if d.Proven == nil {
				d.Proven = &now
			}
			d.Lost, d.Off = nil, nil
		case d.Proven != nil && d.Lost == nil:
			d.Lost, was = &now, "app.domain.lost"
		case d.Lost != nil && d.Off == nil && now.Sub(*d.Lost) >= domainOff:
			d.Off, was = &now, "app.domain.off"
			if err := s.freeHost(ctx, &d); err != nil {
				return err
			}
		}
		if was != "" {
			if err := s.audit(ctx, by, was, "app", app, map[string]any{"host": host}); err != nil {
				return err
			}
		}
		return s.S.PutDoc(ctx, "sitedomain", host, d)
	})
	if err != nil {
		return nil, err
	}
	s.domains.flush(s.tkey(ctx, app))
	if was == "app.domain.lost" || was == "app.domain.off" {
		s.tellDomain(ctx, &d, was)
	}
	return &d, nil
}

func trimmed(in []string) []string {
	out := make([]string, len(in))
	for i, x := range in {
		out[i] = strings.TrimSpace(x)
	}
	return out
}

// takeHost gives a proven name to this claim. Whoever had it keeps it while
// the record of theirs stands as well: then two say it is theirs, and the
// first one is not pushed out.
func (s *Service) takeHost(ctx context.Context, d *siteDomain, found []string) error {
	pctx := store.WithTenant(ctx, store.PlatformTenant)
	mine := siteHost{Host: d.Host, Tenant: s.domainTenant(ctx), App: d.App}
	var h siteHost
	err := s.S.GetDoc(pctx, "sitehost", d.Host, &h)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err == nil && h != mine && h.Tenant != mine.Tenant {
		octx := store.WithTenant(ctx, h.Tenant)
		var o siteDomain
		err := s.S.GetDoc(octx, "sitedomain", d.Host, &o)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if err == nil && o.App == h.App {
			if slices.Contains(trimmed(found), o.Token) {
				return conflict("%s still leads to another site: take the older record %s out of DNS first", d.Host, domainPrefix+d.Host)
			}
			now := s.Now()
			o.Off = &now
			if o.Lost == nil {
				o.Lost = &now
			}
			if err := s.S.PutDoc(octx, "sitedomain", d.Host, o); err != nil {
				return err
			}
			s.domains.flush(s.tkey(octx, o.App))
		}
	}
	return s.S.PutDoc(pctx, "sitehost", d.Host, mine)
}

// tellDomain tells the administrators, each in the bell.
func (s *Service) tellDomain(ctx context.Context, d *siteDomain, what string) {
	text := "โดเมน " + d.Host + " ไม่มีระเบียน " + domainPrefix + d.Host + " ใน DNS แล้ว หากไม่ใส่กลับภายใน 7 วัน ระบบจะหยุดใช้โดเมนนี้"
	if what == "app.domain.off" {
		text = "ระบบหยุดใช้โดเมน " + d.Host + " แล้ว เพราะไม่พบระเบียน " + domainPrefix + d.Host + " ใน DNS มา 7 วัน"
	}
	us, err := s.S.ListUsers(ctx)
	if err != nil {
		return
	}
	for _, u := range us {
		if u.Works(s.Now()) && s.ExpandActor(ctx, Actor{ID: u.ID, Roles: u.Roles}).Has(RoleAdmin) {
			s.notify(ctx, u.ID, "domain", text, "/designer/apps/"+url.PathEscape(d.App)+"?tab=site")
		}
	}
}

// RunSiteDomains looks at the records again: once a day at those that work,
// every hour at those that are new (for a week) or lost.
func (s *Service) RunSiteDomains(ctx context.Context) (int, error) {
	all, err := docs[siteDomain](ctx, s, "sitedomain", "")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range all {
		every := time.Hour
		if d.works() && d.Lost == nil {
			every = 24 * time.Hour
		}
		if d.Off != nil || d.Proven == nil && s.Now().Sub(d.At) > domainOff || d.Checked != nil && s.Now().Sub(*d.Checked) < every-5*time.Minute {
			continue
		}
		if _, err := s.checkDomain(ctx, SystemActor("system"), d.App, d.Host); err == nil {
			n++
		}
	}
	return n, nil
}

// RunSites is the hourly work for the sites of an organisation.
func (s *Service) RunSites(ctx context.Context) (int, error) {
	err := s.sweepOutside(ctx)
	n, e := s.RunSiteDomains(ctx)
	return n, errors.Join(err, e)
}

// ---- who asks for a domain

// SiteAt is what a domain leads to; main is the address of the system.
type SiteAt struct {
	Tenant string `json:"tenant"`
	App    string `json:"app"`
	AppID  string `json:"appId,omitempty"`
	Main   string `json:"main"`
}

func (s *Service) SiteAt(ctx context.Context, host string) (*SiteAt, error) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	var h siteHost
	if host == "" || len(host) > 253 || platformHost(host) {
		return nil, store.ErrNotFound
	}
	if err := s.S.GetDoc(store.WithTenant(ctx, store.PlatformTenant), "sitehost", host, &h); err != nil {
		return nil, err
	}
	if !s.TenantActive(ctx, h.Tenant) {
		return nil, store.ErrNotFound
	}
	return &SiteAt{Tenant: h.Tenant, App: h.App, AppID: s.ID(store.WithTenant(ctx, h.Tenant), store.KindApp, h.App), Main: webBase()}, nil
}

// SiteOf is the same for an app by its id or name, when its site is open. It
// looks only into what is remembered: anybody may ask, with any name.
func (s *Service) SiteOf(ctx context.Context, app string) (*SiteAt, error) {
	if !appKeyRe.MatchString(app) {
		return nil, store.ErrNotFound
	}
	la, err := s.liveSite(ctx, s.RememberedKey(ctx, store.KindApp, app))
	if err != nil {
		return nil, err
	}
	return &SiteAt{Tenant: s.domainTenant(ctx), App: la.app.Key, AppID: la.app.ID, Main: webBase()}, nil
}

// siteDomain is the domain the site of an app is named by, "" = none: the
// one that was proven first of those that work. One whose record is gone goes
// on answering for some days, but no link leads there any more: it may be
// somebody else's by now, and letters carry the keys to accounts.
func (s *Service) siteDomain(ctx context.Context, app string) string {
	return s.domains.get(s.tkey(ctx, app), time.Minute, func() (string, error) {
		all, err := docs[siteDomain](ctx, s, "sitedomain", "")
		var best *siteDomain
		for _, d := range all {
			if d.App == app && d.works() && d.Lost == nil && (best == nil || d.Proven.Before(*best.Proven)) {
				best = d
			}
		}
		if err != nil || best == nil {
			return "", err
		}
		return best.Host, nil
	})
}
