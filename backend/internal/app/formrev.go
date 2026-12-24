package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// A published version keeps the forms it was published with: changing a form
// in the builder changes drafts at once, and running work only when a new
// version is published. The kept copies stand beside the forms as "key@rev".

const revMark = "@"

// FormOf is the form as a version uses it.
func (s *Service) FormOf(ctx context.Context, versionID, key string) (*store.Form, error) {
	if v, err := s.S.GetVersion(ctx, versionID); err == nil {
		if rev := v.FormRevs[key]; rev > 0 {
			if f, err := s.S.GetForm(ctx, fmt.Sprintf("%s%s%d", key, revMark, rev)); err == nil {
				f.ID, f.Key = s.ID(ctx, store.KindForm, key), key
				return f, nil
			}
		}
	}
	return s.S.GetForm(ctx, key)
}

// stepForms are the forms the drawing names for a step: its own, and the one
// the chair of a group fills in.
func stepForms(n *bpmn.Node) (out []string) {
	if n == nil {
		return nil
	}
	if k := n.Ext["form"]; k != "" {
		out = append(out, k)
	}
	if pn := panelForm(n); pn != "" {
		out = append(out, pn)
	}
	return out
}

func panelForm(n *bpmn.Node) string {
	if pn, err := engine.PanelOf(n); err == nil && pn != nil && pn.Kind == "score" && pn.Chair != "" {
		return pn.ChairForm
	}
	return ""
}

// keepForms copies the forms a version uses; it runs when the version is published.
func (s *Service) keepForms(ctx context.Context, v *store.Version, p *bpmn.Process) error {
	keys := map[string]bool{}
	bs, err := s.S.GetBindings(ctx, v.ID)
	if err != nil {
		return err
	}
	for _, b := range bs {
		keys[b.FormKey] = true
	}
	for _, n := range p.Nodes {
		for _, k := range stepForms(n) {
			keys[k] = true
		}
	}
	if v.Model != nil {
		for _, a := range v.Model.Actions {
			keys[a.FormKey] = true
		}
	}
	for _, k := range extraForms(v.Model) {
		keys[k] = true
	}
	delete(keys, "")
	v.FormRevs = map[string]int{}
	for k := range keys {
		f, err := s.S.GetForm(ctx, k)
		if err != nil { // checked before; a form named only in the drawing may be missing
			continue
		}
		c := *f
		c.Key = fmt.Sprintf("%s%s%d", k, revMark, f.Version)
		c.ID = "" // the store gives the copy one of its own
		if err := s.S.PutForm(ctx, &c); err != nil {
			return err
		}
		v.FormRevs[k] = f.Version
	}
	return nil
}

// Forms lists the forms people edit, without the kept copies.
func (s *Service) Forms(ctx context.Context) ([]*store.Form, error) {
	fs, err := s.S.ListForms(ctx)
	out := fs[:0:0]
	for _, f := range fs {
		if !strings.Contains(f.Key, revMark) {
			out = append(out, f)
		}
	}
	return out, err
}
