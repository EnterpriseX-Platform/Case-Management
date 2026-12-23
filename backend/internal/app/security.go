package app

// Sign-in protection for the built-in sign-in: password policy (length,
// character classes, history, expiry), sessions with an idle timeout and an
// absolute lifetime, and the sign-in log.

import (
	"context"
	"log/slog"
	"net"
	"strings"
	"time"
	"unicode"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// ClientInfo describes where a sign-in attempt came from.
type ClientInfo struct {
	IP    string
	Agent string
}

func (s *Service) security(ctx context.Context) store.Security {
	if st, err := s.S.GetSettings(ctx); err == nil && st != nil && st.Security != nil {
		return *st.Security
	}
	return store.Security{}
}

// SecuritySettings returns the settings with defaults filled in.
func (s *Service) SecuritySettings(ctx context.Context) store.Security {
	x := s.security(ctx)
	if x.MFA == "" {
		x.MFA = "off"
	}
	if x.IdleMinutes <= 0 {
		x.IdleMinutes = 30
	}
	if x.LockAfter <= 0 {
		x.LockAfter = maxFailures
	}
	if x.LockMinutes <= 0 {
		x.LockMinutes = int(lockFor / time.Minute)
	}
	if x.SessionHours <= 0 {
		x.SessionHours = int(SessionTTL / time.Hour)
	}
	if x.Password.MinLength <= 0 {
		x.Password.MinLength = MinPasswordLen
	}
	return x
}

func (s *Service) AdminSecuritySettings(ctx context.Context, by Actor) (store.Security, error) {
	if !isAdmin(by) {
		return store.Security{}, ErrForbidden
	}
	return s.SecuritySettings(ctx), nil
}

func (s *Service) SaveSecuritySettings(ctx context.Context, by Actor, in store.Security) (store.Security, error) {
	if !isAdmin(by) {
		return in, ErrForbidden
	}
	switch in.MFA {
	case "", "off", "optional", "required":
	default:
		return in, invalid("second factor must be off, optional or required")
	}
	if in.IdleMinutes < 0 || in.IdleMinutes > 24*60 {
		return in, invalid("idle timeout must be between 1 and 1440 minutes")
	}
	if in.LockAfter != 0 && (in.LockAfter < 3 || in.LockAfter > 10) {
		return in, invalid("lock an account after 3 to 10 wrong tries")
	}
	if in.LockMinutes != 0 && (in.LockMinutes < 5 || in.LockMinutes > 24*60) {
		return in, invalid("an account stays locked for 5 to 1440 minutes")
	}
	if in.SignInDays != 0 && (in.SignInDays < 90 || in.SignInDays > 3650) {
		return in, invalid("keep the sign-in log for 90 days to 10 years")
	}
	if in.TrafficDays != 0 && (in.TrafficDays < trafficDays || in.TrafficDays > trafficMost) {
		return in, invalid("keep computer traffic data for 90 days to 2 years")
	}
	if in.SessionHours < 0 || in.SessionHours > 24*30 {
		return in, invalid("session lifetime must be between 1 and 720 hours")
	}
	p := in.Password
	if p.MinLength != 0 && (p.MinLength < 8 || p.MinLength > 128) {
		return in, invalid("minimum password length must be between 8 and 128")
	}
	if p.Classes < 0 || p.Classes > 4 || p.History < 0 || p.History > 24 || p.ExpiryDays < 0 || p.ExpiryDays > 3650 {
		return in, invalid("password policy values are out of range")
	}
	for _, c := range in.TrustedProxies {
		if _, _, err := net.ParseCIDR(c); err != nil && net.ParseIP(c) == nil {
			return in, invalid("%q is not an address or CIDR range", c)
		}
	}
	if err := s.record(ctx, by, "security.settings", "settings", "security", map[string]any{"mfa": in.MFA, "mfaRoles": in.MFARoles,
		"emailCode": in.EmailCode, "idleMinutes": in.IdleMinutes, "sessionHours": in.SessionHours, "lockAfter": in.LockAfter, "lockMinutes": in.LockMinutes, "trafficDays": in.TrafficDays, "password": in.Password}, func(ctx context.Context) error {
		return s.S.UpdateSettings(ctx, func(st *store.Settings) error {
			st.Security = &in
			return nil
		})
	}); err != nil {
		return in, err
	}
	return s.SecuritySettings(ctx), nil
}

// ClientIP returns the caller's address. X-Forwarded-For is believed only
// when the direct peer is a trusted proxy; the right-most untrusted hop wins.
func ClientIP(remoteAddr, xff string, trusted []string) string {
	peer, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		peer = remoteAddr
	}
	if xff == "" || !ipTrusted(peer, trusted) {
		return peer
	}
	hops := strings.Split(xff, ",")
	for i := len(hops) - 1; i >= 0; i-- {
		h := strings.TrimSpace(hops[i])
		if h == "" {
			continue
		}
		if !ipTrusted(h, trusted) || i == 0 {
			return h
		}
	}
	return peer
}

func ipTrusted(ip string, trusted []string) bool {
	a := net.ParseIP(ip)
	if a == nil {
		return false
	}
	for _, t := range trusted {
		if _, n, err := net.ParseCIDR(t); err == nil && n.Contains(a) {
			return true
		}
		if b := net.ParseIP(t); b != nil && b.Equal(a) {
			return true
		}
	}
	return false
}

// TrustedProxies is read by the API for every sign-in request.
func (s *Service) TrustedProxies(ctx context.Context) []string { return s.security(ctx).TrustedProxies }

// ---- password policy

func (s *Service) checkPassword(ctx context.Context, pw string, cr *store.Credential) error {
	p := s.SecuritySettings(ctx).Password
	if len([]rune(pw)) < p.MinLength {
		return invalid("the password needs at least %d characters", p.MinLength)
	}
	if p.Classes > 0 {
		var lo, up, dg, sy bool
		for _, r := range pw {
			switch {
			case unicode.IsLower(r):
				lo = true
			case unicode.IsUpper(r):
				up = true
			case unicode.IsDigit(r):
				dg = true
			default:
				sy = true
			}
		}
		n := 0
		for _, b := range []bool{lo, up, dg, sy} {
			if b {
				n++
			}
		}
		if n < p.Classes {
			return invalid("the password needs %d of: lower-case letters, upper-case letters, digits, symbols", p.Classes)
		}
	}
	if cr != nil && p.History > 0 {
		hs := append([]string{cr.Hash}, cr.History...)
		if len(hs) > p.History {
			hs = hs[:p.History]
		}
		for _, h := range hs {
			if bcrypt.CompareHashAndPassword([]byte(h), []byte(pw)) == nil {
				return invalid("choose a password you have not used for your last %d passwords", p.History)
			}
		}
	}
	return nil
}

func (s *Service) passwordExpired(ctx context.Context, cr *store.Credential) bool {
	d := s.security(ctx).Password.ExpiryDays
	return d > 0 && s.Now().Sub(cr.ChangedAt) > time.Duration(d)*24*time.Hour
}

// ---- sessions

func (s *Service) newSession(ctx context.Context, userID string) (*store.Session, error) {
	sec := s.SecuritySettings(ctx)
	now := s.Now()
	ss := &store.Session{ID: id.New(), User: userID, Created: now, LastActive: now, Expires: now.Add(time.Duration(sec.SessionHours) * time.Hour)}
	return ss, s.S.PutSession(ctx, ss)
}

// touchSession applies the idle timeout and absolute lifetime.
func (s *Service) touchSession(ctx context.Context, sid, user string, changed time.Time) error {
	ss, err := s.S.GetSession(ctx, sid)
	if err != nil || ss.User != user || changed.After(ss.Created) { // a new password ends every session
		return ErrForbidden
	}
	now := s.Now()
	idle := time.Duration(s.SecuritySettings(ctx).IdleMinutes) * time.Minute
	if now.After(ss.Expires) || now.Sub(ss.LastActive) > idle {
		_ = s.S.DeleteSession(ctx, sid)
		return ErrForbidden
	}
	if !idleCall(ctx) && now.Sub(ss.LastActive) > min(time.Minute, idle/4) {
		ss.LastActive = now
		_ = s.S.PutSession(ctx, ss)
	}
	return nil
}

// SignOut ends the session of a token.
func (s *Service) SignOut(ctx context.Context, tok string, ci ClientInfo) {
	if c, ok := s.parseToken(tok); ok && c.Sid != "" {
		ss, err := s.S.GetSession(ctx, c.Sid)
		_ = s.S.DeleteSession(ctx, c.Sid)
		if err == nil { // a session signs out once
			email := ""
			if u, err := s.S.GetUser(ctx, ss.User); err == nil {
				email = u.Email
			}
			s.logSignIn(ctx, email, ss.User, "signout", ci)
		}
	}
}

// ---- sign-in log

func (s *Service) logSignIn(ctx context.Context, email, user, result string, ci ClientInfo) {
	agent := ci.Agent
	if len(agent) > 400 {
		agent = agent[:400]
	}
	if err := s.S.AddSignIn(ctx, &store.SignInEvent{At: s.Now(), Email: email, User: user, Result: result, IP: ci.IP, Agent: agent}); err != nil {
		slog.Error("the sign-in log cannot be written", "error", err)
	}
}

func (s *Service) SignIns(ctx context.Context, by Actor, f store.SignInFilter) ([]*store.SignInEvent, error) {
	if !isAdmin(by) && !by.Has(RoleAuditor) {
		return nil, ErrForbidden
	}
	return s.S.ListSignIns(ctx, f)
}
