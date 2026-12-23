// Package idp is the identity service: an OpenID Connect provider for this
// system and the other applications of the organisation. People sign in on
// its own page with their accounts here (password, lock-out, password
// policy and second factor of the built-in sign-in), and every application
// gets the authorization code flow with PKCE, signed ID tokens, back-channel
// sign-out and single sign-on across applications.
package idp

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Client is an application that signs people in through the provider.
type Client struct {
	ID             string   `json:"client_id"`
	Name           string   `json:"client_name"`
	RedirectURIs   []string `json:"redirect_uris"`
	PostLogoutURIs []string `json:"post_logout_redirect_uris,omitempty"`
	BackchannelURI string   `json:"backchannel_logout_uri,omitempty"`
	Scopes         []string `json:"scopes,omitempty"` // allowed scopes (default openid profile email)
	Secret         string   `json:"-"`
}

// Config of the provider.
type Config struct {
	Issuer  string // public address, e.g. https://cases.example.org/idp
	Clients []Client
	// Docs keeps codes, sessions and the signing key.
	Docs store.IdPDocs
	// Svc checks accounts (password, lock-out, second factor) and keeps the sign-in log.
	Svc *app.Service
	// FormKey signs the sign-in form tokens.
	FormKey []byte
	// Product is the name on the sign-in page.
	Product string
	// TrustedProxies decides which forwarded client address counts.
	TrustedProxies func(ctx context.Context) []string
	Now            func() time.Time
	HTTP           *http.Client // back-channel calls
	// TenantOf, when set, makes this one provider for every organisation:
	// the organisation is found from the e-mail at sign-in, kept in the
	// session and sent as the "tenant" claim. Client addresses may then hold
	// {tenant}; a sign-in is only given to that organisation's address.
	// It lists every organisation the e-mail has an account in; with several,
	// the person chooses among those the password fits.
	TenantOf func(ctx context.Context, email string) []Org
	// Home is where a sign-in started at the provider itself goes (root mode).
	Home func(tenant string) string
}

// Org is an organisation a person can sign in to (root mode).
type Org struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Provider serves the protocol and the sign-in pages under the issuer's path.
type Provider struct {
	cfg     Config
	base    string // the issuer's path, e.g. /idp
	clients map[string]Client
	mu      sync.Mutex
	key     *rsa.PrivateKey
	kid     string
}

var clientID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)

// ParseClients reads the clients file (JSON list, or {"clients": [...]})
// and their secrets ({"<client_id>": "<secret>"}). Unknown fields, missing
// secrets and unsafe addresses are refused.
func ParseClients(file, secrets []byte) ([]Client, error) {
	var list []Client
	dec := json.NewDecoder(strings.NewReader(string(file)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&list); err != nil {
		var doc struct {
			Clients []Client `json:"clients"`
		}
		dec = json.NewDecoder(strings.NewReader(string(file)))
		dec.DisallowUnknownFields()
		if err2 := dec.Decode(&doc); err2 != nil {
			return nil, fmt.Errorf("clients: %w", err)
		}
		list = doc.Clients
	}
	sec := map[string]string{}
	if len(secrets) > 0 {
		if err := json.Unmarshal(secrets, &sec); err != nil {
			return nil, fmt.Errorf("client secrets: %w", err)
		}
	}
	seen := map[string]bool{}
	for i := range list {
		c := &list[i]
		if !clientID.MatchString(c.ID) || seen[c.ID] {
			return nil, fmt.Errorf("client %q: bad or repeated id", c.ID)
		}
		seen[c.ID] = true
		if c.Secret = sec[c.ID]; len(c.Secret) < 32 {
			return nil, fmt.Errorf("client %s: needs a secret of at least 32 characters", c.ID)
		}
		if len(c.RedirectURIs) == 0 {
			return nil, fmt.Errorf("client %s: needs a redirect address", c.ID)
		}
		for _, u := range append(append([]string{}, c.RedirectURIs...), c.PostLogoutURIs...) {
			if !safeBrowserURL(strings.ReplaceAll(u, "{tenant}", "t")) {
				return nil, fmt.Errorf("client %s: %q must be https (or http://localhost)", c.ID, u)
			}
		}
		if c.BackchannelURI != "" {
			if p, err := url.Parse(strings.ReplaceAll(c.BackchannelURI, "{tenant}", "t")); err != nil || (p.Scheme != "https" && p.Scheme != "http") || p.Host == "" {
				return nil, fmt.Errorf("client %s: bad back-channel address", c.ID)
			}
		}
		if len(c.Scopes) == 0 {
			c.Scopes = []string{"openid", "profile", "email"}
		}
		if c.Name == "" {
			c.Name = c.ID
		}
	}
	return list, nil
}

func safeBrowserURL(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || p.Fragment != "" || p.String() != u {
		return false
	}
	return p.Scheme == "https" || (p.Scheme == "http" && (p.Hostname() == "localhost" || p.Hostname() == "127.0.0.1"))
}

// New makes a provider; the signing key is loaded from the store or made once.
func New(ctx context.Context, cfg Config) (*Provider, error) {
	iss, err := url.Parse(strings.TrimRight(cfg.Issuer, "/"))
	if err != nil || iss.Host == "" || (iss.Scheme != "https" && iss.Scheme != "http") {
		return nil, errors.New("IDP_ISSUER must be an absolute http(s) address")
	}
	cfg.Issuer = iss.String()
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 3 * time.Second}
	}
	if cfg.Product == "" {
		cfg.Product = "Case Management"
	}
	if cfg.TrustedProxies == nil {
		cfg.TrustedProxies = func(context.Context) []string { return nil }
	}
	p := &Provider{cfg: cfg, base: strings.TrimRight(iss.Path, "/"), clients: map[string]Client{}}
	for _, c := range cfg.Clients {
		p.clients[c.ID] = c
	}
	if err := p.loadKey(ctx); err != nil {
		return nil, err
	}
	return p, nil
}

type storedKey struct {
	Kid string `json:"kid"`
	PEM string `json:"pem"`
}

func (p *Provider) loadKey(ctx context.Context) error {
	var k storedKey
	err := p.cfg.Docs.GetIdP(ctx, "key", "signing", &k)
	if errors.Is(err, store.ErrNotFound) {
		priv, err := rsa.GenerateKey(rand.Reader, 3072)
		if err != nil {
			return err
		}
		der := x509.MarshalPKCS1PrivateKey(priv)
		k = storedKey{Kid: "rs" + p.cfg.Now().UTC().Format("20060102"), PEM: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: der}))}
		if err := p.cfg.Docs.PutIdP(ctx, "key", "signing", k); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	blk, _ := pem.Decode([]byte(k.PEM))
	if blk == nil {
		return errors.New("signing key: unreadable")
	}
	priv, err := x509.ParsePKCS1PrivateKey(blk.Bytes)
	if err != nil {
		return err
	}
	p.key, p.kid = priv, k.Kid
	return nil
}

// ---- tokens

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (p *Provider) sign(typ string, claims map[string]any) string {
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": p.kid, "typ": typ})
	body, _ := json.Marshal(claims)
	in := b64(head) + "." + b64(body)
	sum := sha256.Sum256([]byte(in))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, sum[:])
	return in + "." + b64(sig)
}

// verify checks a token this provider signed and returns its claims.
func (p *Provider) verify(tok, typ string) (map[string]any, error) {
	c, err := p.signed(tok, typ)
	if err != nil {
		return nil, err
	}
	if exp, ok := c["exp"].(float64); !ok || float64(p.cfg.Now().Unix()) > exp {
		return nil, errors.New("expired")
	}
	return c, nil
}

// signed checks the signature and the issuer, not the expiry.
func (p *Provider) signed(tok, typ string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed token")
	}
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var h struct{ Alg, Kid, Typ string }
	if json.Unmarshal(hb, &h) != nil || h.Alg != "RS256" || h.Kid != p.kid || (typ != "" && h.Typ != typ) {
		return nil, errors.New("not our token")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(&p.key.PublicKey, crypto.SHA256, sum[:], sig) != nil {
		return nil, errors.New("bad signature")
	}
	bb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var c map[string]any
	if err := json.Unmarshal(bb, &c); err != nil {
		return nil, err
	}
	if c["iss"] != p.cfg.Issuer {
		return nil, errors.New("wrong issuer")
	}
	return c, nil
}

func (p *Provider) jwks() map[string]any {
	pub := p.key.PublicKey
	return map[string]any{"keys": []map[string]string{{"kty": "RSA", "use": "sig", "alg": "RS256", "kid": p.kid,
		"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes())}}}
}

// ---- small helpers

func rnd() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b64(b)
}

func hash(s string) string { h := sha256.Sum256([]byte(s)); return b64(h[:]) }

func (p *Provider) mac(parts ...string) string {
	m := hmac.New(sha256.New, p.cfg.FormKey)
	m.Write([]byte(strings.Join(parts, "\x00")))
	return b64(m.Sum(nil))
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func oauthErr(w http.ResponseWriter, code int, e, desc string) {
	writeJSON(w, code, map[string]string{"error": e, "error_description": desc})
}

var tenantSeg = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// matchURI finds u in a client's address list. An entry with {tenant}
// matches any organisation key there; the key is returned.
func matchURI(list []string, u string) (string, bool) {
	for _, x := range list {
		if x == u {
			return "", true
		}
		pre, post, ok := strings.Cut(x, "{tenant}")
		if ok && len(u) > len(pre)+len(post) && strings.HasPrefix(u, pre) && strings.HasSuffix(u, post) {
			if t := u[len(pre) : len(u)-len(post)]; tenantSeg.MatchString(t) {
				return t, true
			}
		}
	}
	return "", false
}

// uctx is the context for the account checks of a person in an organisation.
func uctx(ctx context.Context, tenant string) context.Context {
	if tenant == "" {
		return ctx
	}
	return store.WithTenant(ctx, tenant)
}
