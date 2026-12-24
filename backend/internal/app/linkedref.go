package app

// The name of a row in an address, and what somebody saw of it. Both are sealed:
// keys over there are often numbers of people, and addresses end up in logs and
// histories. Neither is a right: rules are asked again every time.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

const refPurpose, refNoncePurpose, seenPurpose = "row ref", "row ref nonce", "row seen"

func errForeign() error { return invalid("this link does not belong here") }

func macOf(key []byte, parts ...string) []byte {
	m := hmac.New(sha256.New, key)
	b, _ := json.Marshal(parts) // so that ("a","bc") is not ("ab","c")
	m.Write(b)
	return m.Sum(nil)
}

func (s *Service) rowAbout(ctx context.Context, app, table string) string {
	return s.tenantOf(ctx) + "|" + app + "|" + table
}

// rowRef gives the same text for the same row, so that a link can be kept.
func (s *Service) rowRef(ctx context.Context, app, table string, key []string) (string, error) {
	if len(key) == 0 {
		return "", nil
	}
	plain, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	k, about := s.dataKeys()[0], s.rowAbout(ctx, app, table)
	g, err := gcm(k.use(refPurpose))
	if err != nil {
		return "", err
	}
	n := macOf(k.use(refNoncePurpose), about, string(plain))[:g.NonceSize()]
	return "r1." + k.id + "." + base64.RawURLEncoding.EncodeToString(g.Seal(n, n, plain, []byte(about))), nil
}

func (s *Service) openRef(ctx context.Context, app string, t *store.Linked, ref string) ([]string, error) {
	p := strings.Split(ref, ".")
	if len(p) != 3 || p[0] != "r1" || len(ref) > 8192 {
		return nil, errForeign()
	}
	box, err := base64.RawURLEncoding.DecodeString(p[2])
	if err != nil {
		return nil, errForeign()
	}
	for _, k := range s.dataKeys() {
		if k.id != p[1] {
			continue
		}
		plain, err := unlock(k.use(refPurpose), box, []byte(s.rowAbout(ctx, app, t.Key)))
		var key []string
		if err == nil && json.Unmarshal(plain, &key) == nil && len(key) == len(t.ID) {
			return key, nil
		}
	}
	return nil, errForeign()
}

// rowMark tells rows apart in the trail and in the list of writes: whoever
// knows the key can find its entries, and nobody can read it there.
func (s *Service) rowMark(ctx context.Context, app, table string, key []string) string {
	if len(key) == 0 {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(macOf(s.dataKeys()[0].use("row mark"), append([]string{s.rowAbout(ctx, app, table)}, key...)...)[:12])
}

// seenRow is what somebody had on the screen, without its values. The server
// keeps nothing between opening and saving.
type seenRow struct {
	Key  string            `json:"k"` // of ours, with which it was made
	Cols map[string]string `json:"c"`
	Etag string            `json:"e,omitempty"`
}

// seenValue is the same for equal values, however they are written.
func seenValue(key []byte, c *store.LinkedColumn, v *string) string {
	parts := []string{c.Key}
	if v != nil {
		text, ok := connect.Canon(c.Type, c.Found.Zone, *v)
		if !ok {
			text = *v
		}
		parts = append(parts, text)
	}
	return base64.RawURLEncoding.EncodeToString(macOf(key, parts...)[:9])
}

func (s *Service) sealSeen(ctx context.Context, app string, t *store.Linked, row *connect.Row, columns []string) string {
	k := s.dataKeys()[0]
	x := seenRow{Key: k.id, Cols: map[string]string{}, Etag: row.Etag}
	for _, c := range columns {
		if lc := linkedColumn(t, c); lc != nil {
			x.Cols[c] = seenValue(k.use(seenPurpose), lc, row.Cells[c])
		}
	}
	raw, _ := json.Marshal(x)
	body := base64.RawURLEncoding.EncodeToString(raw)
	return "s1." + body + "." + s.seenMac(ctx, k, app, t.Key, row.Key, body)
}

func (s *Service) seenMac(ctx context.Context, k dataKey, app, table string, key []string, body string) string {
	return base64.RawURLEncoding.EncodeToString(macOf(k.use(seenPurpose), append([]string{s.rowAbout(ctx, app, table), body}, key...)...)[:18])
}

func (s *Service) openSeen(ctx context.Context, app string, t *store.Linked, key []string, seen string) (*seenRow, error) {
	p := strings.Split(seen, ".")
	if len(p) != 3 || p[0] != "s1" || len(seen) > 64<<10 {
		return nil, errForeign()
	}
	var x seenRow
	raw, err := base64.RawURLEncoding.DecodeString(p[1])
	if err != nil || json.Unmarshal(raw, &x) != nil {
		return nil, errForeign()
	}
	for _, k := range s.dataKeys() {
		if k.id == x.Key && hmac.Equal([]byte(p[2]), []byte(s.seenMac(ctx, k, app, t.Key, key, p[1]))) {
			return &x, nil
		}
	}
	return nil, errForeign()
}

// differs names the columns that are not as they were seen.
func (s *Service) differs(t *store.Linked, x *seenRow, now *connect.Row) []string {
	out := []string{}
	for _, k := range s.dataKeys() {
		if k.id != x.Key {
			continue
		}
		for i := range t.Columns {
			c := &t.Columns[i]
			if was, ok := x.Cols[c.Key]; ok && was != seenValue(k.use(seenPurpose), c, now.Cells[c.Key]) {
				out = append(out, c.Key)
			}
		}
	}
	return out
}
