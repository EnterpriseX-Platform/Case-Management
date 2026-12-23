package app

// Signing in to another system. A token is asked for with the client's id and
// secret and kept in the memory of this program until it runs out; it is never
// stored, written to a log or shown.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// secretsSeen are the secrets one call used, so that nothing told about the
// call has them in it, and those it missed.
type secretsSeen struct {
	mu      sync.Mutex
	values  []string
	missing []string
}

type secretsKey struct{}

func withSecrets(ctx context.Context) (context.Context, *secretsSeen) {
	if x, ok := ctx.Value(secretsKey{}).(*secretsSeen); ok {
		return ctx, x
	}
	x := &secretsSeen{}
	return context.WithValue(ctx, secretsKey{}, x), x
}

func noteSecret(ctx context.Context, v string) {
	if x, ok := ctx.Value(secretsKey{}).(*secretsSeen); ok && len(v) >= 4 { // shorter ones are found in every text
		x.mu.Lock()
		x.values = append(x.values, v)
		x.mu.Unlock()
	}
}

// secretFor is SecretValue for a call: it is remembered what was used.
func (s *Service) secretFor(ctx context.Context, name string) string {
	v := s.SecretValue(ctx, name)
	if x, ok := ctx.Value(secretsKey{}).(*secretsSeen); ok && v == "" {
		x.mu.Lock()
		x.missing = append(x.missing, firstNonEmpty(s.secretEnv(ctx, name), name))
		x.mu.Unlock()
	}
	noteSecret(ctx, v)
	return v
}

const hiddenText = "•••"

func (x *secretsSeen) hide(t string) string {
	for _, v := range x.values {
		t = strings.NewReplacer(v, hiddenText, url.QueryEscape(v), hiddenText, url.PathEscape(v), hiddenText).Replace(t)
	}
	return t
}

func (x *secretsSeen) hidden(v any) any {
	switch y := v.(type) {
	case string:
		return x.hide(y)
	case []any:
		out := make([]any, len(y))
		for i := range y {
			out[i] = x.hidden(y[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(y))
		for k, z := range y {
			out[k] = x.hidden(z)
		}
		return out
	}
	return v
}

// connectorSignIn adds what the settings of the connector say; fresh asks for a new
// token although one is kept.
func (s *Service) connectorSignIn(ctx context.Context, c *store.Connector, req *http.Request, vars map[string]any, fresh bool) error {
	a := c.Auth
	if a == nil {
		return nil
	}
	user, secret := s.expand(ctx, a.User, vars), s.secretFor(ctx, a.Secret)
	if secret == "" {
		return fmt.Errorf("the secret %s is not set (%s)", a.Secret, s.secretEnv(ctx, a.Secret))
	}
	if a.Kind == "basic" {
		h := basicOf(user, secret)
		noteSecret(ctx, strings.TrimPrefix(h, "Basic "))
		req.Header.Set("Authorization", h)
		return nil
	}
	t, err := s.token(ctx, a, s.expand(ctx, a.TokenURL, vars), user, secret, fresh)
	if err != nil {
		return err
	}
	noteSecret(ctx, t)
	req.Header.Set("Authorization", "Bearer "+t)
	return nil
}

type keptToken struct {
	value string
	until time.Time
}

var tokens = struct {
	sync.Mutex
	m map[[32]byte]keptToken
}{m: map[[32]byte]keptToken{}}

func (s *Service) token(ctx context.Context, a *store.ConnectorAuth, address, user, secret string, fresh bool) (string, error) {
	// organisations never share a token, and a changed secret does not use the old one
	who, _ := json.Marshal([]string{s.tenantOf(ctx), address, user, secret, a.Scope})
	key, now := sha256.Sum256(who), time.Now()
	tokens.Lock()
	k, ok := tokens.m[key]
	tokens.Unlock()
	if ok && !fresh && now.Before(k.until) {
		return k.value, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	if a.Scope != "" {
		form.Set("scope", a.Scope)
	}
	if a.InBody {
		form.Set("client_id", user)
		form.Set("client_secret", secret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	if err := allowedHost(req.URL.Hostname()); err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if !a.InBody {
		req.Header.Set("Authorization", basicOf(url.QueryEscape(user), url.QueryEscape(secret)))
	}
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("signing in was refused: HTTP %d", resp.StatusCode)
	}
	var got struct {
		Token string `json:"access_token"`
		For   any    `json:"expires_in"`
	}
	if json.Unmarshal(raw, &got) != nil || got.Token == "" {
		return "", errors.New("signing in gave no token")
	}
	secs, ok := numberOf(got.For)
	if !ok {
		secs = 300 // it does not say how long: ask again soon
	}
	secs = min(secs, 24*3600) - 30 // not used in its last moments
	tokens.Lock()
	defer tokens.Unlock()
	delete(tokens.m, key)
	if secs > 0 {
		for x, t := range tokens.m {
			if now.After(t.until) {
				delete(tokens.m, x)
			}
		}
		if len(tokens.m) >= 1000 {
			clear(tokens.m)
		}
		tokens.m[key] = keptToken{got.Token, now.Add(time.Duration(secs) * time.Second)}
	}
	return got.Token, nil
}
