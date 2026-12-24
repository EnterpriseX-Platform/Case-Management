package app

import (
	"context"
	"slices"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// Whose file an answer names. A file is proof of something for the case it was
// put into. An answer is only words, and anybody can write the id of a file
// into it: one of another case would pass for the proof of this one, and one
// that somebody else has uploaded and not sent yet would become a file of this
// case, open to everyone who sees it. So a file that is new to the case is one
// that was put into it, or one the person uploaded who sends the answers.
//
// What the case holds already (held) is not looked at again: it may be a file
// of the case it was opened from. Files of a case that is chosen in the form
// come with it, as far as the person may see them there (fromCase). c is nil
// for a case that is just being opened; asked are the forms the answers are to.
func (s *Service) theirFiles(ctx context.Context, by Actor, c *store.Case, asked []*store.Form, data, held map[string]any) error {
	if isSystem(by) {
		return nil
	}
	refs, had := fileRefs(data), fileRefs(held)
	refs = slices.DeleteFunc(refs, func(id string) bool { return slices.Contains(had, id) })
	if len(refs) == 0 {
		return nil
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	var chosen []string
	looked := false
	for _, id := range refs {
		m, err := fs.GetFile(ctx, id)
		if err != nil || m.Deleted { // a row may have an id, a name and a size and be no file; where a file is asked for, checkFiles refuses this
			continue
		}
		if m.Owner == "" && m.CaseID == "" && m.UploadedBy == by.ID {
			continue
		}
		if m.Owner == "" && c != nil && m.CaseID == c.ID && (m.UploadedBy == by.ID || !s.hiddenFiles(ctx, by, c)[id]) { // naming it does not open a file that is hidden
			continue
		}
		if !looked {
			chosen, looked = s.chosenFiles(ctx, by, asked, data), true
		}
		if !slices.Contains(chosen, id) {
			return invalid("the file %q belongs to something else: upload it here", sentName(data, id)) // never the name it has there
		}
	}
	return nil
}

// openedWith looks at the files a case is opened with: they are the ones of who
// opens it, and what the questions they answer take.
func (s *Service) openedWith(ctx context.Context, by Actor, p *bpmn.Process, v *store.Version, vars map[string]any) error {
	if len(fileRefs(vars)) == 0 {
		return nil
	}
	var asked []*store.Form
	for _, key := range s.formKeys(ctx, p, v) {
		if f, err := s.FormOf(ctx, v.ID, key); err == nil {
			asked = append(asked, f)
		}
	}
	if err := s.theirFiles(ctx, by, nil, asked, vars, nil); err != nil {
		return err
	}
	for _, f := range asked {
		if err := s.checkFiles(ctx, f, vars, nil); err != nil {
			return err
		}
	}
	return nil
}

// chosenFiles are the files of the cases chosen in the forms that their
// questions take over from there.
func (s *Service) chosenFiles(ctx context.Context, by Actor, asked []*store.Form, data map[string]any) (out []string) {
	var fs []map[string]any
	for _, f := range asked {
		if f != nil {
			fs = append(fs, fields(f)...)
		}
	}
	for _, fd := range fs {
		copies, _ := fd["copy"].(map[string]any)
		n, _ := data[strOf(fd["key"])].(string)
		if fd["type"] != "case" || len(copies) == 0 || n == "" {
			continue
		}
		c, err := s.chosenCase(ctx, by, fd, n)
		if err != nil || c.Instance == nil {
			continue
		}
		vars, _ := s.redactVars(ctx, by, c, c.Instance.Vars, "", true)
		for from := range copies {
			out = append(out, fileRefs(vars[from])...)
		}
	}
	return out
}

// sentName is what the answers call a file.
func sentName(v any, id string) string {
	switch x := v.(type) {
	case map[string]any:
		if x["id"] == id {
			return strOf(x["name"])
		}
		for _, e := range x {
			if n := sentName(e, id); n != "" {
				return n
			}
		}
	case []any:
		for _, e := range x {
			if n := sentName(e, id); n != "" {
				return n
			}
		}
	}
	return ""
}

// placeFiles puts the files a person uploaded and names in a draft into the
// case, each open to who may see its question, like one that is uploaded there
// (UploadFor): a colleague who goes on with the draft sends them as well.
func (s *Service) placeFiles(ctx context.Context, by Actor, w *store.Work, data map[string]any) error {
	had := fileRefs(w.Draft)
	for k, v := range data {
		if k == beganKey {
			continue
		}
		for _, id := range fileRefs(v) {
			if slices.Contains(had, id) {
				continue
			}
			fs, err := s.files()
			if err != nil {
				return err
			}
			f, err := fs.GetFile(ctx, id)
			if err != nil || f.Deleted || f.Owner != "" || f.CaseID != "" || f.UploadedBy != by.ID {
				continue // it is looked at when the answers are sent
			}
			f.CaseID = w.CaseID
			if err := s.S.PutDoc(ctx, "fileplace", w.CaseID+"|"+id+"|"+k, filePlace{File: id, Field: k}); err != nil {
				return err
			}
			if err := fs.PutFile(ctx, f); err != nil {
				return err
			}
		}
	}
	return nil
}
