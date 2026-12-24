package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// FormPart is a section kept to be used again: a heading with its questions.
// Inserted into a form it is a copy, so a change here changes no form.
type FormPart struct {
	ID     string    `json:"id,omitempty"`
	Key    string    `json:"key"`
	Name   string    `json:"name"`
	Fields []any     `json:"fields"`
	By     string    `json:"by,omitempty"`
	At     time.Time `json:"at"`
}

func (s *Service) FormParts(ctx context.Context, by Actor) ([]*FormPart, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	ps, err := docs[FormPart](ctx, s, "formpart", "")
	slices.SortFunc(ps, func(a, b *FormPart) int { return strings.Compare(a.Name, b.Name) })
	return ps, err
}

func (s *Service) SaveFormPart(ctx context.Context, by Actor, p FormPart) (*FormPart, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Key == "" || p.Name == "" || len(p.Fields) == 0 {
		return nil, invalid("give the section a name, and at least one field")
	}
	f := store.Form{Schema: ownSchema(map[string]any{"fields": p.Fields})}
	if err := CheckFormSchema(&f); err != nil {
		return nil, err
	}
	refs, err := s.formFiles(ctx, by, "formpart:"+p.Key, f.Schema)
	if err != nil {
		return nil, err
	}
	p.ID, p.Fields, p.By, p.At = "", listIn(f.Schema["fields"]), by.ID, s.Now()
	err = s.record(ctx, by, "formpart.save", "formpart", p.Key, map[string]any{"name": p.Name}, func(ctx context.Context) error {
		if err := s.ownFiles(ctx, by, "formpart:"+p.Key, refs); err != nil {
			return err
		}
		return s.S.PutDoc(ctx, "formpart", p.Key, p)
	})
	s.flushIDs(ctx, store.KindFormPart)
	p.ID = s.ID(ctx, store.KindFormPart, p.Key)
	return &p, err
}

func (s *Service) DeleteFormPart(ctx context.Context, by Actor, key string) error {
	if !by.Has(RoleDesigner) {
		return ErrForbidden
	}
	var p FormPart
	if err := s.S.GetDoc(ctx, "formpart", key, &p); err != nil {
		return err
	}
	defer s.flushIDs(ctx, store.KindFormPart)
	return s.record(ctx, by, "formpart.delete", "formpart", key, map[string]any{"name": p.Name}, func(ctx context.Context) error {
		return s.S.DeleteDoc(ctx, "formpart", key)
	})
}

// CopyForm makes a new form out of one, with files of its own.
func (s *Service) CopyForm(ctx context.Context, by Actor, from, key, name string) (*store.Form, error) {
	if !by.Has(RoleDesigner) {
		return nil, ErrForbidden
	}
	f, err := s.S.GetForm(ctx, from)
	if err != nil {
		return nil, err
	}
	if _, err := s.S.GetForm(ctx, key); err == nil {
		return nil, conflict("there is a form with the key %s already", key)
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	taken, shared, err := s.keysOfForms(ctx)
	if err != nil {
		return nil, err
	}
	schema := ownSchema(f.Schema)
	ownKeys(schema, taken, shared) // both forms may stand in one case
	return s.PutForm(ctx, by, store.Form{Key: key, Name: strings.TrimSpace(name), Schema: schema})
}
