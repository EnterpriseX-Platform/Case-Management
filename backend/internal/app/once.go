package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// onceFor is how long the key of an opened case is remembered.
const onceFor = 7 * 24 * time.Hour

// openedOnce is what is kept of a case that was opened with a key.
type openedOnce struct {
	Case string    `json:"case"`
	Asks string    `json:"asks"` // the case type, or the version of it
	At   time.Time `json:"at"`
}

// onceKey is the name a key is kept under: each caller has keys of their own.
func onceKey(by Actor, key string) string {
	h := sha256.Sum256([]byte(by.ID + "\n" + key))
	return hex.EncodeToString(h[:])
}

// openedBefore is the case that was opened when this was asked the first time:
// the answer got lost on the way, and the caller asks again. nil when it is new.
func (s *Service) openedBefore(ctx context.Context, by Actor, in StartInput) (*store.Case, error) {
	if in.Once == "" {
		return nil, nil
	}
	if len(in.Once) > 200 {
		return nil, invalid("the key against sending twice is too long")
	}
	var x openedOnce
	if err := s.S.GetDoc(ctx, "opened", onceKey(by, in.Once), &x); isNotFound(err) || err == nil && s.Now().Sub(x.At) > onceFor {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if x.Asks != in.asks() {
		return nil, conflict("the key against sending twice was used for another case type")
	}
	c, err := s.S.GetCase(ctx, x.Case)
	if err != nil {
		return nil, err
	}
	if s.Access(ctx, by, c).Can("view") {
		return c, nil
	}
	// who sent it cannot open it any more: only that it is there
	return &store.Case{ID: c.ID, Number: c.Number, ProcessKey: c.ProcessKey, VersionID: c.VersionID, Title: c.Title, Status: c.Status, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt}, nil
}

func (in StartInput) asks() string { return firstNonEmpty(in.VersionID, in.ProcessKey) }

// noteOpened remembers the key, with the case in one transaction.
func (s *Service) noteOpened(ctx context.Context, by Actor, in StartInput, c *store.Case) error {
	if in.Once == "" {
		return nil
	}
	return s.S.PutDoc(ctx, "opened", onceKey(by, in.Once), openedOnce{Case: c.ID, Asks: in.asks(), At: s.Now()})
}
