package kube

import (
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const dots = "•••"

const (
	secretName = `(?:password|passwd|passphrase|passcode|pwd|secret|token|api[_-]?key|private[_-]?key)`
	digit      = `[0-9๐-๙]`
)

var (
	secretKey = regexp.MustCompile(`(?i)secret|passw|token|_key$|_url$|api_?key|private`)
	inURL     = regexp.MustCompile(`(://[^\s:/@]*:)[^\s/@]+@`)
	bearer    = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
	jwt       = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]*)?`)
	// what follows the name: in quotes up to the closing one, else one word
	pair     = regexp.MustCompile(`(?i)([A-Za-z0-9_-]*` + secretName + `[A-Za-z0-9_-]*\\?["']?\s*[:=]\s*)(?:(\\")[^"\\]+|(")(?:[^"\\]|\\.)+|(')[^']+|[^\s"',;&}\\]+)`)
	header   = regexp.MustCompile(`(?i)\b((?:set-)?cookie|authorization)(\\?"?\s*[:=]\s*\[?\\?"?(?:(?:bearer|basic) )?)[^"\\\]\r\n]+`)
	pem      = regexp.MustCompile(`(-----BEGIN [A-Z ]*PRIVATE KEY-----).*`)
	block    = regexp.MustCompile(`^[A-Za-z0-9+/]{60,}={0,2}$`) // a line of a key or a certificate
	settings = regexp.MustCompile(`\b([A-Z][A-Z0-9_]*=)\S+`)    // of a noted "kubectl set env NAME=value"
	email    = regexp.MustCompile(`([A-Za-z0-9._%+-])[A-Za-z0-9._%+-]*((?:@|%40)[A-Za-z0-9-]+\.[A-Za-z0-9.-]+)`)
	thaiID   = regexp.MustCompile(digit + `[- ]?` + digit + `{4}[- ]?` + digit + `{5}[- ]?` + digit + `{2}[- ]?` + digit)
)

// NewMask hides what must not be read in a log: the secrets this program was
// started with, wherever they stand, what looks like a secret, the numbers of
// identity cards and most of an e-mail address. Other personal data can still
// be in a log; that is why opening one is written down.
func NewMask(environ []string) func(string) string {
	var own []string
	add := func(v string) {
		if v = strings.TrimSpace(v); len(v) >= 8 {
			own = append(own, v)
		}
	}
	for _, e := range environ {
		k, v, _ := strings.Cut(e, "=")
		if !secretKey.MatchString(k) {
			continue
		}
		if u, err := url.Parse(v); err == nil && u.Host != "" { // an address is no secret, its password is
			if p, ok := u.User.Password(); ok {
				add(p)
				add(url.QueryEscape(p))
			}
			continue
		}
		var m map[string]string
		if json.Unmarshal([]byte(v), &m) == nil {
			for _, x := range m {
				add(x)
			}
			continue
		}
		add(v)
		for _, x := range strings.Split(v, ",") { // "new,old"
			add(x)
		}
	}
	slices.SortFunc(own, func(a, b string) int { return len(b) - len(a) })
	var ps []string
	for _, v := range slices.Compact(own) {
		ps = append(ps, v, dots)
	}
	known := strings.NewReplacer(ps...)
	has := func(s string, xs ...string) bool {
		return slices.ContainsFunc(xs, func(x string) bool { return strings.Contains(s, x) })
	}
	// thousands of lines at a time: the patterns run only where they can fit
	return func(s string) string {
		s = known.Replace(s)
		if block.MatchString(s) {
			return dots
		}
		low := strings.ToLower(s)
		if has(low, "://") {
			s = inURL.ReplaceAllString(s, "${1}"+dots+"@")
		}
		if has(low, "bearer", "basic") {
			s = bearer.ReplaceAllString(s, "${1} "+dots)
		}
		if has(low, "eyj") {
			s = jwt.ReplaceAllString(s, dots)
		}
		if has(low, "cookie", "authorization") {
			s = header.ReplaceAllString(s, "${1}${2}"+dots)
		}
		if has(low, "private key") {
			s = pem.ReplaceAllString(s, "${1}"+dots)
		}
		if has(low, "pass", "pwd", "secret", "token", "key") {
			s = pair.ReplaceAllString(s, "${1}${2}${3}${4}"+dots)
		}
		if has(low, "kubectl") {
			s = settings.ReplaceAllString(s, "${1}"+dots)
		}
		if has(low, "@", "%40") {
			s = email.ReplaceAllString(s, "${1}"+dots+"${2}")
		}
		return hideIDs(s)
	}
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' || r >= '๐' && r <= '๙' }

// hideIDs leaves the last four signs of the number of an identity card. Go's
// \b takes "id_1…" for one word and does not know Thai digits, so the signs
// beside the number are looked at here.
func hideIDs(s string) string {
	var out strings.Builder
	from, done := 0, 0
	for {
		at := thaiID.FindStringIndex(s[from:])
		if at == nil {
			return out.String() + s[done:]
		}
		a, b := from+at[0], from+at[1]
		before, _ := utf8.DecodeLastRuneInString(s[:a])
		_, size := utf8.DecodeRuneInString(s[a:])
		after, _ := utf8.DecodeRuneInString(s[b:])
		if isDigit(before) || isDigit(after) || !idCard(s[a:b]) { // a part of a longer number, or another one
			from = a + size
			continue
		}
		x := []rune(s[a:b])
		out.WriteString(s[done:a] + strings.Repeat("•", 9) + string(x[len(x)-4:]))
		from, done = b, b
	}
}

// idCard checks the last digit, so that other long numbers stay readable.
func idCard(x string) bool {
	sum, n, last := 0, 13, 0
	for _, r := range x {
		if !isDigit(r) {
			continue
		}
		if last = int(r - '0'); r >= '๐' {
			last = int(r - '๐')
		}
		if n > 1 {
			sum += last * n
		}
		n--
	}
	return n == 0 && (11-sum%11)%10 == last
}

// MaskEnv is the mask of this program.
func MaskEnv() func(string) string { return NewMask(os.Environ()) }
