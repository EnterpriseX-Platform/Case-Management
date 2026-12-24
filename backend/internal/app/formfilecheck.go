package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// What a file question takes: kinds of files, the largest size, how many. The
// page asks for the same (frontend/src/lib/filekinds.ts), but what counts is
// the file as it is stored here, not the name and size somebody sends.

var fileKinds = map[string][]string{
	"image":  {"png", "jpg", "jpeg", "gif", "webp", "bmp", "tif", "tiff"},
	"pdf":    {"pdf"},
	"word":   {"doc", "docx", "odt", "rtf"},
	"sheet":  {"xls", "xlsx", "ods", "csv"},
	"slides": {"ppt", "pptx", "odp"},
	"text":   {"txt"},
	"zip":    {"zip"},
}

func checkFileField(fd map[string]any) error {
	for _, k := range listIn(fd["accept"]) {
		if fileKinds[strOf(k)] == nil {
			return invalid("%v: unknown kind of file %v", fd["label"], k)
		}
	}
	if n, ok := fd["maxMB"]; ok && n != nil {
		if x, ok := n.(float64); !ok || x <= 0 {
			return invalid("%v: the largest size must be more than 0", fd["label"])
		}
	}
	if n, ok := fd["max"]; ok && n != nil {
		if x, ok := n.(float64); !ok || x < 1 || x != float64(int(x)) {
			return invalid("%v: the number of files must be 1 or more", fd["label"])
		}
	}
	return nil
}

// checkFiles checks the files of the answers. Those the case holds already are
// not looked at again: the form may have asked for something else then.
func (s *Service) checkFiles(ctx context.Context, f *store.Form, data, held map[string]any) error {
	had := map[string]bool{}
	for _, x := range fileRefs(held) {
		had[x] = true
	}
	var walk func(fs []map[string]any, row map[string]any, at string) error
	walk = func(fs []map[string]any, row map[string]any, at string) error {
		for _, fd := range fs {
			v, name := row[strOf(fd["key"])], at+fmt.Sprint(fd["label"])
			if emptyValue(v) {
				continue
			}
			switch fd["type"] {
			case "file":
				if err := s.fitsField(ctx, fd, name, v, had); err != nil {
					return err
				}
			case "table", "score":
				cols := subFields(fd, "columns")
				if fd["type"] == "score" {
					cols = []map[string]any{{"key": "files", "label": "files", "type": "file"}}
				}
				for i, r := range listIn(v) {
					if m, ok := r.(map[string]any); ok {
						if err := walk(cols, m, fmt.Sprintf("%s, row %d, ", name, i+1)); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil
	}
	return walk(fields(f), data, "")
}

// fitsField looks every new file up, also where any kind is taken: a file that
// is not here must not pass for the proof somebody was asked for.
func (s *Service) fitsField(ctx context.Context, fd map[string]any, name string, v any, had map[string]bool) error {
	refs := fileRefs(v)
	if n, _ := fd["max"].(float64); n > 0 && len(refs) > int(n) {
		return invalid("%s: at most %d files", name, int(n))
	}
	var types, words []string
	for _, k := range listIn(fd["accept"]) {
		types = append(types, fileKinds[strOf(k)]...)
		words = append(words, strOf(k))
	}
	most, _ := fd["maxMB"].(float64)
	refs = slices.DeleteFunc(refs, func(id string) bool { return had[id] })
	if len(refs) == 0 {
		return nil
	}
	fs, err := s.files()
	if err != nil {
		return err
	}
	for _, id := range refs {
		m, err := fs.GetFile(ctx, id)
		if err != nil || m.Deleted {
			return invalid("%s: send the file again", name)
		}
		if len(types) > 0 && !contains(types, strings.ToLower(ext(m.Name))) {
			return invalid("%s: %s is not of a kind that is accepted (%s)", name, m.Name, strings.Join(words, ", "))
		}
		if most > 0 && float64(m.Size) > most*(1<<20) {
			return invalid("%s: %s is larger than %v MB", name, m.Name, most)
		}
	}
	return nil
}
