package app

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Personal values in the audit trail are encrypted with a key of their own
// for each case. Throwing that key away makes them unreadable for good, while
// the trail and its chain stay as they were written.

// dataKey is a key of the installation. CM_DATA_KEY names one or several,
// separated by commas: the first is used for new data, the others still open
// old data. Without it the signing secret serves.
type dataKey struct {
	id  string
	key []byte
}

// use derives the key for one purpose.
func (k dataKey) use(purpose string) []byte {
	m := hmac.New(sha256.New, k.key)
	m.Write([]byte("cm " + purpose))
	return m.Sum(nil)
}

func (s *Service) dataKeys() []dataKey {
	var out []dataKey
	add := func(b []byte) {
		h := sha256.Sum256(append([]byte("key id "), b...))
		out = append(out, dataKey{hex.EncodeToString(h[:4]), b})
	}
	for _, k := range strings.Split(os.Getenv("CM_DATA_KEY"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			add([]byte(k))
		}
	}
	add(s.Secret)
	return out
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func lock(key, plain, about []byte) ([]byte, error) {
	g, err := gcm(key)
	if err != nil {
		return nil, err
	}
	n := make([]byte, g.NonceSize(), g.NonceSize()+len(plain)+g.Overhead())
	if _, err := rand.Read(n); err != nil {
		return nil, err
	}
	return g.Seal(n, n, plain, about), nil
}

func unlock(key, box, about []byte) ([]byte, error) {
	g, err := gcm(key)
	if err != nil {
		return nil, err
	}
	if len(box) < g.NonceSize() {
		return nil, errors.New("the encrypted data is cut off")
	}
	return g.Open(nil, box[:g.NonceSize()], box[g.NonceSize():], about)
}

// wrap encrypts a small secret with the installation's key: "<key id>.<base64>".
func (s *Service) wrap(purpose string, plain []byte, about string) (string, error) {
	k := s.dataKeys()[0]
	b, err := lock(k.use(purpose), plain, []byte(about))
	return k.id + "." + base64.RawStdEncoding.EncodeToString(b), err
}

func (s *Service) unwrap(purpose, text, about string) ([]byte, error) {
	kid, x, ok := strings.Cut(text, ".")
	box, err := base64.RawStdEncoding.DecodeString(x)
	if !ok || err != nil {
		return nil, errors.New("not an encrypted value")
	}
	for _, k := range s.dataKeys() {
		if k.id == kid {
			return unlock(k.use(purpose), box, []byte(about))
		}
	}
	return nil, fmt.Errorf("the key %s this was encrypted with is not set (CM_DATA_KEY)", kid)
}

type caseKeyDoc struct {
	Case string `json:"case"`
	Key  string `json:"key"`
}

// caseKey is the key of the personal values of a case; make = create it when
// there is none.
func (s *Service) caseKey(ctx context.Context, caseID string, make_ bool) ([]byte, error) {
	var d caseKeyDoc
	err := s.S.GetDoc(ctx, "casekey", caseID, &d)
	if err == nil {
		return s.unwrap("case keys", d.Key, caseID)
	}
	if !errors.Is(err, store.ErrNotFound) || !make_ {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	w, err := s.wrap("case keys", key, caseID)
	if err != nil {
		return nil, err
	}
	return key, s.S.PutDoc(ctx, "casekey", caseID, caseKeyDoc{caseID, w})
}

// sealedKey is where an entry keeps its encrypted personal values.
const sealedKey = "sealed"

// personalFields are the fields of a case type labelled as personal data.
func (s *Service) personalFields(ctx context.Context, versionID string) map[string]string {
	out := map[string]string{}
	v, err := s.S.GetVersion(ctx, versionID)
	if err != nil || v.Model == nil {
		return out
	}
	for _, f := range v.Model.Data {
		if f.Personal != "" {
			out[f.Key] = f.Personal
		}
		for _, c := range f.Columns { // a table with a personal column is closed as a whole
			if c.Personal != "" && f.Personal == "" {
				out[f.Key] = c.Personal
			}
		}
	}
	return out
}

// withoutFileNames copies a value and leaves of a file in it only its id: the
// name often is that of a person, and stands, encrypted, with the upload.
func withoutFileNames(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if x["id"] != nil && x["name"] != nil && x["size"] != nil {
			return map[string]any{"id": x["id"]}
		}
		out := make(map[string]any, len(x))
		for k, y := range x {
			out[k] = withoutFileNames(y)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = withoutFileNames(y)
		}
		return out
	}
	return v
}

// sealPersonal moves the personal values among an entry's data into one
// encrypted value. always are plain keys to close as well, such as the name of
// a file, which often is the name of a person.
func (s *Service) sealPersonal(ctx context.Context, c *store.Case, data map[string]any, always ...string) (map[string]any, error) {
	if len(data) == 0 {
		return data, nil
	}
	data = withoutFileNames(data).(map[string]any)
	personal := s.personalFields(ctx, c.VersionID)
	if len(personal) == 0 && len(always) == 0 {
		return data, nil
	}
	out, closed := map[string]any{}, map[string]map[string]any{}
	for k, v := range data {
		m, ok := v.(map[string]any)
		if !ok && contains(always, k) {
			if closed[""] == nil {
				closed[""] = map[string]any{}
			}
			closed[""][k] = v
			continue
		}
		if !ok {
			out[k] = v
			continue
		}
		open := map[string]any{}
		for f, x := range m {
			if personal[f] == "" {
				open[f] = x
				continue
			}
			if closed[k] == nil {
				closed[k] = map[string]any{}
			}
			closed[k][f] = x
		}
		out[k] = open
	}
	if len(closed) == 0 {
		return data, nil
	}
	key, err := s.caseKey(ctx, c.ID, true)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(closed)
	if err != nil {
		return nil, err
	}
	box, err := lock(key, b, []byte("audit "+c.ID))
	if err != nil {
		return nil, err
	}
	out[sealedKey] = base64.RawStdEncoding.EncodeToString(box)
	return out, nil
}

// openPersonal puts the personal values of a case's entry back in place.
// When the key is gone (the data was erased) the entry only says so.
func (s *Service) openPersonal(ctx context.Context, a *store.Audit) *store.Audit {
	x, ok := a.Data[sealedKey].(string)
	if !ok {
		return a
	}
	c := *a
	c.Data = map[string]any{}
	for k, v := range a.Data {
		if k != sealedKey {
			c.Data[k] = v
		}
	}
	key, err := s.caseKey(ctx, a.Ref, false)
	if err == nil {
		var box, b []byte
		if box, err = base64.RawStdEncoding.DecodeString(x); err == nil {
			if b, err = unlock(key, box, []byte("audit "+a.Ref)); err == nil {
				var closed map[string]map[string]any
				if err = json.Unmarshal(b, &closed); err == nil {
					for k, v := range closed[""] {
						c.Data[k] = v
					}
					delete(closed, "")
					for k, m := range closed {
						all := map[string]any{}
						if o, ok := c.Data[k].(map[string]any); ok {
							for f, v := range o {
								all[f] = v
							}
						}
						for f, v := range m {
							all[f] = v
						}
						c.Data[k] = all
					}
					return &c
				}
			}
		}
	}
	c.Data["erased"] = true
	return &c
}
