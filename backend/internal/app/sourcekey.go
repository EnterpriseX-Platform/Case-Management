package app

// Secrets of systems outside. One typed on a screen is locked together with
// the address it was typed for: whoever points the system somewhere else has
// to type it again, and cannot collect it on a machine of their own. It is
// never given back, not even locked.

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

type sourceKey struct {
	Box string    `json:"box"`
	By  string    `json:"by"`
	At  time.Time `json:"at"`
}

// KeyView says that there is a secret, and never which.
type KeyView struct {
	Set  bool       `json:"set"`
	By   string     `json:"by,omitempty"`
	At   *time.Time `json:"at,omitempty"`
	From string     `json:"from,omitempty"` // screen | server
}

const sourceKeyPurpose = "source secret"

// keyAbout is what a secret is locked to.
func (s *Service) keyAbout(ctx context.Context, x *Source) string {
	p := x.Place
	return strings.Join([]string{s.tenantOf(ctx), x.ID, p.Kind, p.Host, strconv.Itoa(p.Port), p.Database, p.User, p.Base, p.Auth, p.Header}, "|")
}

// sourceSecret is the secret as it is now, and since when.
func (s *Service) sourceSecret(ctx context.Context, x *Source) (secret, since string, err error) {
	if x.Place.Kind == "rest" && x.Place.Auth == "" {
		return "", "", nil
	}
	missing := &connect.Fault{Kind: connect.Broken, Code: "no-secret"}
	if x.Secret != "" {
		if secret = s.SecretValue(ctx, x.Secret); secret == "" {
			return "", "", missing
		}
		return secret, "", nil
	}
	var k sourceKey
	if err := s.S.GetDoc(ctx, "sourcekey", x.ID, &k); isNotFound(err) {
		return "", "", missing
	} else if err != nil {
		return "", "", err
	}
	b, err := s.unwrap(sourceKeyPurpose, k.Box, s.keyAbout(ctx, x))
	if err != nil {
		return "", "", missing
	}
	return string(b), strconv.FormatInt(k.At.UnixNano(), 36), nil
}

func (s *Service) keyView(ctx context.Context, x *Source) (KeyView, error) {
	if x.Secret != "" {
		return KeyView{Set: s.SecretValue(ctx, x.Secret) != "", From: "server"}, nil
	}
	var k sourceKey
	if err := s.S.GetDoc(ctx, "sourcekey", x.ID, &k); isNotFound(err) {
		return KeyView{}, nil
	} else if err != nil {
		return KeyView{}, err
	}
	if _, err := s.unwrap(sourceKeyPurpose, k.Box, s.keyAbout(ctx, x)); err != nil {
		return KeyView{}, nil // of another address: it has to be typed again
	}
	return KeyView{Set: true, By: s.nameOf(ctx, k.By), At: &k.At, From: "screen"}, nil
}

// SetSourceSecret keeps the password, token or value of the header.
func (s *Service) SetSourceSecret(ctx context.Context, by Actor, sourceID, value string) (*KeyView, error) {
	if !by.Has(RoleAdmin) {
		return nil, ErrForbidden
	}
	if value == "" {
		return nil, invalid("the password is empty")
	}
	if len([]rune(value)) > 4096 {
		return nil, invalid("%s can be at most %d", "password", 4096)
	}
	// without a key of its own it would be locked with the one that signs
	// sessions, and a new one of those would lose every password
	if strings.Trim(os.Getenv("CM_DATA_KEY"), ", ") == "" {
		return nil, conflict("the server has no key to lock passwords with: ask whoever runs it to set CM_DATA_KEY")
	}
	var x *Source
	err := s.tx(ctx, func(ctx context.Context) error {
		if err := s.S.Lock(ctx, "source "+sourceID); err != nil {
			return err
		}
		var err error
		if x, err = s.oneSource(ctx, sourceID); err != nil {
			return err
		}
		box, err := s.wrap(sourceKeyPurpose, []byte(value), s.keyAbout(ctx, x))
		if err != nil {
			return err
		}
		if err := s.audit(ctx, by, "source.secret", "source", x.ID, map[string]any{"name": x.Name.String()}); err != nil {
			return err
		}
		return s.S.PutDoc(ctx, "sourcekey", x.ID, sourceKey{Box: box, By: by.ID, At: s.Now().UTC()})
	})
	if err != nil {
		return nil, err
	}
	s.letGo(ctx, x)
	v, err := s.keyView(ctx, x)
	return &v, err
}
