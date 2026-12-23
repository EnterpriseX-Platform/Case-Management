package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// Files a form shows: the picture and the files of a text between the
// questions, and the example of a file question. They belong to the form;
// kept copies of it name the same files, which are therefore never deleted.

const maxNote = 20_000 // letters of one text

// eachFormFile gives every file of a schema to do and puts back what it
// returns; nil takes the file out.
func eachFormFile(schema map[string]any, do func(m map[string]any) (map[string]any, error)) error {
	one := func(fd map[string]any, k string) error {
		m, ok := fd[k].(map[string]any)
		if !ok {
			return nil
		}
		n, err := do(m)
		if n == nil {
			delete(fd, k)
		} else {
			fd[k] = n
		}
		return err
	}
	var walk func(fs []map[string]any) error
	walk = func(fs []map[string]any) error {
		for _, fd := range fs {
			if err := one(fd, "image"); err != nil {
				return err
			}
			if err := one(fd, "example"); err != nil {
				return err
			}
			if list, ok := fd["files"].([]any); ok {
				var keep []any
				for _, x := range list {
					if m, ok := x.(map[string]any); ok {
						n, err := do(m)
						if err != nil {
							return err
						}
						if n != nil {
							keep = append(keep, n)
						}
					}
				}
				fd["files"] = keep
			}
			if err := walk(subFields(fd, "columns")); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(subFields(schema, "fields"))
}

// ownSchema is a copy that can be changed.
func ownSchema(schema map[string]any) map[string]any {
	out := map[string]any{}
	b, _ := json.Marshal(schema)
	_ = json.Unmarshal(b, &out)
	return out
}

// formFiles makes the files of a schema files of the owner ("form:key"): what
// comes from a pack is stored, and what is shown in another form (a copied
// form, an inserted section) is copied, so that each has its own.
func (s *Service) formFiles(ctx context.Context, by Actor, owner string, schema map[string]any) ([]store.FileRef, error) {
	var refs []store.FileRef
	err := eachFormFile(schema, func(m map[string]any) (map[string]any, error) {
		fid, name := strOf(m["id"]), strOf(m["name"])
		var data []byte
		if b64, ok := m["data"].(string); ok {
			var err error
			if data, err = base64.StdEncoding.DecodeString(b64); err != nil {
				return nil, invalid("the file %q cannot be read", name)
			}
		} else {
			fs, err := s.files()
			if err != nil {
				return nil, err
			}
			f, err := fs.GetFile(ctx, fid)
			if err != nil || f.Deleted {
				return nil, invalid("the file %q is not there any more", name)
			}
			if kind, _, _ := strings.Cut(f.Owner, ":"); (kind == "form" || kind == "formpart") && f.Owner != owner {
				if data, err = s.getBlob(ctx, fs, f); err != nil {
					return nil, err
				}
				name = f.Name
			}
		}
		if data != nil {
			f, err := s.UploadFile(ctx, by, "", name, data)
			if err != nil {
				return nil, err
			}
			m = map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
		}
		refs = append(refs, store.FileRef{ID: strOf(m["id"]), Name: strOf(m["name"])})
		return m, nil
	})
	return refs, err
}

// formPack puts the files of a form into its schema, for the pack it travels in.
func (p *packer) formPack(ctx context.Context, schema map[string]any) (map[string]any, error) {
	out := ownSchema(schema)
	return out, eachFormFile(out, func(m map[string]any) (map[string]any, error) {
		fs, err := p.s.files()
		if err != nil {
			return nil, err
		}
		f, err := fs.GetFile(ctx, strOf(m["id"]))
		if err != nil || f.Deleted {
			return nil, nil
		}
		data, err := p.s.getBlob(ctx, fs, f)
		if err != nil {
			return nil, err
		}
		return map[string]any{"name": f.Name, "data": base64.StdEncoding.EncodeToString(data)}, nil
	})
}

// checkNote checks a text between the questions.
func checkNote(fd map[string]any, depth int) error {
	if depth > 0 {
		return invalid("%v: a text stands outside tables", fd["label"])
	}
	if len([]rune(strOf(fd["text"]))) > maxNote {
		return invalid("%v: the text is too long", fd["label"])
	}
	return nil
}

// publicFormFile says whether a file stands in a form people without an
// account fill in: that of a service of the public pages.
func (s *Service) publicFormFile(ctx context.Context, fileID string) bool {
	has := func(f *store.Form) (found bool) {
		_ = eachFormFile(ownSchema(f.Schema), func(m map[string]any) (map[string]any, error) {
			found = found || m["id"] == fileID
			return m, nil
		})
		return
	}
	for _, la := range s.liveApps(ctx) {
		if la.app.Status != "live" {
			continue
		}
		in := engine.WithApp(ctx, la.app.Key)
		for _, part := range la.content.Parts {
			if part.Public == nil {
				continue
			}
			for _, x := range part.Each() { // the year of the round may choose another version
				p, _, err := s.Process(in, x.VersionID)
				if err != nil {
					continue
				}
				for _, n := range p.Nodes {
					if n.Type != bpmn.UserTask || n.Ext["form"] == "" || !strings.Contains(n.Ext["assignee"], "initiator") {
						continue
					}
					if f, err := s.FormOf(in, x.VersionID, n.Ext["form"]); err == nil && has(f) {
						return true
					}
				}
			}
		}
	}
	return false
}
