package app

// The documents of every case a person may see, in folders made of the data
// of the cases, and the cases that lack one. Nothing is stored: a folder is a
// way to look at the files, so a file stands where its case says.

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const (
	docCases   = 3000      // cases looked at, newest first
	docRows    = 500       // files or cases in one answer
	ZipFiles   = 500       // files in one download
	ZipBytes   = 300 << 20 // and their size together
	docFolders = 3         // folders inside each other
)

// DocView is how documents are arranged: of which case types, in folders by
// which fields of the case.
type DocView struct {
	Types []string `json:"types,omitempty"`
	By    []string `json:"by,omitempty"`
}

// DocQuery asks for one folder; with words, for the files under it that fit.
type DocQuery struct {
	DocView
	Path []string `json:"path"` // the value of each folder down to this one
	Q    string   `json:"q"`
	IDs  []string `json:"ids"` // a download of only these
}

type DocFolder struct {
	Key   string    `json:"key"`
	Name  string    `json:"name"`
	Files int       `json:"files"`
	Size  int64     `json:"size"`
	Last  time.Time `json:"last"`
}

type DocFile struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Class   string    `json:"class,omitempty"`
	No      int       `json:"no,omitempty"`   // the version, when there are earlier ones
	Wait    bool      `json:"wait,omitempty"` // the virus check has not ended
	At      time.Time `json:"at"`
	By      string    `json:"by"`
	CaseID  string    `json:"caseId"`
	Number  string    `json:"number"`
	Title   string    `json:"title"`
	Type    string    `json:"type"`
	path    []string
	names   []string
	caseOf  *store.Case
	content *store.FileMeta
}

type DocList struct {
	Names   []string    `json:"names"`   // of the folders down to this one
	Level   string      `json:"level"`   // what the folders here are, in words; "" at the end
	Folders []DocFolder `json:"folders"` // empty where the files are
	Files   []DocFile   `json:"files"`
	Total   int         `json:"total"`
	Size    int64       `json:"size"`
	More    bool        `json:"more,omitempty"`   // not every file fits in the answer
	Oldest  *time.Time  `json:"oldest,omitempty"` // cases opened before are not looked at
}

// DocType is a case type whose documents can be listed.
type DocType struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"`
	Fields []store.DataField `json:"fields"` // folders can be made of them
	Files  []store.DataField `json:"files"`  // its questions for a file
}

// folderTypes are the kinds of field with few enough values for folders.
var folderTypes = map[string]bool{"org": true, "enum": true, "select": true, "radio": true, "lookup": true, "text": true, "number": true, "date": true, "bool": true, "boolean": true, "user": true}

// DocTypes lists what documents can be arranged by, and which questions ask
// for a file, as far as the person may see them.
func (s *Service) DocTypes(ctx context.Context, by Actor) ([]DocType, error) {
	ds, err := s.subjects(ctx, by, func(_ *store.Version, f store.DataField) bool { return folderTypes[f.Type] || f.Type == "file" })
	if err != nil {
		return nil, err
	}
	out := []DocType{}
	for _, d := range ds {
		t := DocType{Key: d.Key, Name: d.Name, Fields: []store.DataField{}, Files: []store.DataField{}}
		for _, f := range d.Fields {
			switch {
			case f.Type == "file":
				t.Files = append(t.Files, store.DataField{Key: f.Key, Label: f.Label, Type: "file"})
			case !strings.Contains(f.Key, "."):
				t.Fields = append(t.Fields, store.DataField{Key: f.Key, Label: f.Label, Type: f.Type})
			}
		}
		out = append(out, t)
	}
	return out, nil
}

func checkView(v DocView) error {
	if len(v.By) > docFolders {
		return invalid("documents have at most %d folders inside each other", docFolders)
	}
	if len(v.Types) > 100 {
		return invalid("too many case types")
	}
	return nil
}

// seenCases are the newest cases a person may see of some case types.
func (s *Service) seenCases(ctx context.Context, by Actor, types []string, running bool, do func(c *store.Case)) (*time.Time, error) {
	cs, err := s.reader().CasesSince(ctx, types, time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), nil, docCases+1)
	if err != nil {
		return nil, err
	}
	var oldest *time.Time
	if len(cs) > docCases {
		cs = cs[:docCases]
		oldest = &cs[docCases-1].CreatedAt
	}
	user, _ := s.S.GetUser(ctx, by.ID)
	rights := map[string]CaseAccess{}
	for _, c := range cs {
		if !c.Test && c.Erased == nil && (!running || c.Status == "running") && s.reportSees(ctx, by, user, c, rights) {
			do(c)
		}
	}
	return oldest, nil
}

// documents finds the files under a folder, newest first.
func (s *Service) documents(ctx context.Context, by Actor, q DocQuery) ([]DocFile, *docWords, *time.Time, error) {
	if err := checkView(q.DocView); err != nil {
		return nil, nil, nil, err
	}
	fs, err := s.files()
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, _ = withGlance(ctx)
	words, view, now := s.docWords(ctx, ""), s.Viewer(by), s.Now()
	type place struct {
		c           *store.Case
		keys, names []string
	}
	places, ids := map[string]place{}, []string{}
	oldest, err := s.seenCases(ctx, by, q.Types, false, func(c *store.Case) {
		p := place{c: c}
		for i, f := range q.By {
			v := view.caseField(ctx, c, f, now)
			k := groupKey(v)
			if i < len(q.Path) && k != q.Path[i] {
				return
			}
			p.keys = append(p.keys, k)
			p.names = append(p.names, words.group(f, words.names.label(c.ProcessKey, f, v)))
		}
		places[c.ID] = p
		ids = append(ids, c.ID)
	})
	if err != nil {
		return nil, nil, nil, err
	}
	all, err := fs.FilesOfCases(ctx, ids)
	if err != nil {
		return nil, nil, nil, err
	}
	// a file given in a form belongs to nobody until its case is looked at
	have, late := map[string]bool{}, []string{}
	for _, f := range all {
		have[f.ID] = true
	}
	for _, id := range ids {
		if in := places[id].c.Instance; in != nil && slices.ContainsFunc(fileRefs(in.Vars), func(r string) bool { return !have[r] }) {
			s.claimFiles(ctx, fs, places[id].c)
			late = append(late, id)
		}
	}
	if len(late) > 0 {
		again, err := fs.FilesOfCases(ctx, late)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, f := range again {
			if !have[f.ID] {
				all = append(all, f)
			}
		}
	}
	newest, of := map[string]*store.FileMeta{}, map[string][]*store.FileMeta{}
	for _, f := range all {
		of[f.CaseID] = append(of[f.CaseID], f)
		if d := firstNonEmpty(f.Doc, f.ID); !f.Deleted && (newest[d] == nil || f.No >= newest[d].No) {
			newest[d] = f
		}
	}
	hidden, q0 := map[string]map[string]bool{}, strings.ToLower(strings.TrimSpace(q.Q))
	out := []DocFile{}
	for _, f := range newest {
		p := places[f.CaseID]
		if hidden[f.CaseID] == nil {
			hidden[f.CaseID] = s.hiddenAmong(ctx, by, p.c, of[f.CaseID])
		}
		if hidden[f.CaseID][f.ID] && f.UploadedBy != by.ID {
			continue
		}
		if q0 != "" && !strings.Contains(strings.ToLower(f.Name+"\n"+p.c.Number+"\n"+p.c.Title), q0) {
			continue
		}
		if len(q.IDs) > 0 && !contains(q.IDs, f.ID) {
			continue
		}
		out = append(out, DocFile{ID: f.ID, Name: f.Name, Size: f.Size, Class: f.Class, No: f.No, Wait: f.Scan == "pending", At: f.UploadedAt, By: f.UploadedBy, CaseID: f.CaseID,
			Number: p.c.Number, Title: p.c.Title, Type: firstNonEmpty(words.names[p.c.ProcessKey], p.c.ProcessKey), path: p.keys, names: p.names, caseOf: p.c, content: f})
	}
	slices.SortFunc(out, func(a, b DocFile) int { return cmp.Or(b.At.Compare(a.At), strings.Compare(a.ID, b.ID)) })
	return out, words, oldest, nil
}

// Documents lists one folder: the folders in it, or its files.
func (s *Service) Documents(ctx context.Context, by Actor, q DocQuery) (*DocList, error) {
	q.IDs, q.Path = nil, q.Path[:min(len(q.Path), len(q.By))]
	fs, words, oldest, err := s.documents(ctx, by, q)
	if err != nil {
		return nil, err
	}
	out := &DocList{Names: append([]string{}, q.Path...), Folders: []DocFolder{}, Files: []DocFile{}, Total: len(fs), Oldest: oldest}
	at := len(q.Path)
	if len(fs) > 0 {
		out.Names = fs[0].names[:at]
	}
	in := map[string]*DocFolder{}
	for _, f := range fs {
		out.Size += f.Size
		if at < len(q.By) && q.Q == "" {
			d := in[f.path[at]]
			if d == nil {
				d = &DocFolder{Key: f.path[at], Name: f.names[at]}
				in[f.path[at]] = d
			}
			d.Files++
			d.Size += f.Size
			if f.At.After(d.Last) {
				d.Last = f.At
			}
		} else if len(out.Files) < docRows {
			f.By = s.nameOf(ctx, f.By)
			out.Files = append(out.Files, f)
		} else {
			out.More = true
		}
	}
	for _, d := range in {
		out.Folders = append(out.Folders, *d)
	}
	if at < len(q.By) {
		out.Level = words.heading(q.By[at])
		_, unit := timeField(q.By[at])
		slices.SortFunc(out.Folders, func(a, b DocFolder) int {
			if unit != "" { // the newest first
				return strings.Compare(b.Key, a.Key)
			}
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Key, b.Key))
		})
	}
	return out, nil
}

// cleanName is a name that is safe in a ZIP on every system.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, s)
	if s = strings.Trim(strings.TrimSpace(s), "."); s == "" {
		return "-"
	}
	if r := []rune(s); len(r) > 100 {
		return string(r[:100])
	}
	return s
}

// DocumentsZip writes the files of a folder, or the chosen ones, with a list
// of them. Every file taken is written down in the audit of its case first. A
// confidential one is only named in the list: it is opened in its case. Files
// of cases the person may not export stay behind; the list says how many.
func (s *Service) DocumentsZip(ctx context.Context, by Actor, q DocQuery, ip string, w io.Writer) error {
	fs, words, _, err := s.documents(ctx, by, q)
	if err != nil {
		return err
	}
	list := report.Table{Title: "รายการเอกสาร", Columns: []string{"ลำดับ", "เลขที่เรื่อง", "ชื่อเรื่อง", "ประเภทเรื่อง", "ชื่อไฟล์", "ที่อยู่ในไฟล์ ZIP", "ขนาด (KB)", "วันที่แนบ", "ผู้แนบ", "หมายเหตุ"}}
	var take []DocFile
	var size int64
	paths, used := map[string]string{}, map[string]bool{}
	may, left := map[string]bool{}, 0
	fs = slices.DeleteFunc(fs, func(f DocFile) bool {
		ok, known := may[f.CaseID]
		if !known {
			ok = s.Access(ctx, by, f.caseOf).May(RightExport)
			may[f.CaseID] = ok
		}
		if !ok {
			left++
		}
		return !ok
	})
	if len(fs) == 0 && left > 0 {
		return needRight(CaseAccess{Without: []string{RightExport}}, RightExport)
	}
	for i, f := range fs {
		note := ""
		switch {
		case f.Class == "confidential":
			note = "ไฟล์ลับ ไม่ได้รวมมาด้วย เปิดดูได้ที่หน้าเรื่อง"
		case f.Wait:
			note = "ยังตรวจไวรัสไม่เสร็จ ไม่ได้รวมมาด้วย"
		default:
			size += f.Size
			dir := []string{}
			for _, n := range f.names {
				dir = append(dir, cleanName(n))
			}
			dir = append(dir, cleanName(firstNonEmpty(f.Number, f.CaseID)))
			name := cleanName(f.Name)
			at := strings.Join(append(dir, name), "/")
			for n := 2; used[strings.ToLower(at)]; n++ {
				base, e := name, ""
				if x := ext(name); x != "" {
					base, e = name[:len(name)-len(x)-1], "."+x
				}
				at = strings.Join(append(slices.Clone(dir), fmt.Sprintf("%s (%d)%s", base, n, e)), "/")
			}
			used[strings.ToLower(at)] = true
			paths[f.ID] = at
			take = append(take, f)
		}
		list.Rows = append(list.Rows, []any{float64(i + 1), f.Number, f.Title, f.Type, f.Name, paths[f.ID], float64((f.Size + 1023) / 1024), words.short(f.At.In(words.zone)), s.nameOf(ctx, f.By), note})
	}
	if left > 0 {
		list.Rows = append(list.Rows, []any{"", "", "", "", "", "", "", "", "", fmt.Sprintf("อีก %d ไฟล์ไม่ได้รวมมาด้วย เพราะบทบาทของคุณไม่มีสิทธิ์ส่งออกเรื่องเหล่านั้น", left)})
	}
	switch {
	case len(take) == 0:
		return invalid("there is no file here that can be downloaded together")
	case len(take) > ZipFiles:
		return invalid("%d files are too many for one download: at most %d. Open a folder or choose files", len(take), ZipFiles)
	case size > ZipBytes:
		return invalid("the files are %d MB together: at most %d MB in one download. Open a folder or choose files", size>>20, ZipBytes>>20)
	}
	if err := s.S.Tx(ctx, func(ctx context.Context) error {
		for _, f := range take {
			if err := s.auditCase(ctx, by, "file.download", f.caseOf, map[string]any{"file": f.ID, "name": f.Name, "ip": ip, "zip": true}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	kept, err := s.files()
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	put := func(name string, data []byte) error {
		e, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: s.Now()})
		if err == nil {
			_, err = e.Write(data)
		}
		return err
	}
	for _, f := range take {
		data, err := s.getBlob(ctx, kept, f.content)
		if err != nil {
			if errors.Is(err, errDamaged) {
				return conflict("the file %q of %s is damaged: leave it out", f.Name, f.Number)
			}
			return err
		}
		if err := put(paths[f.ID], data); err != nil {
			return err
		}
	}
	b, err := report.XLSX(list)
	if err != nil {
		return err
	}
	if err := put("รายการเอกสาร.xlsx", b); err != nil {
		return err
	}
	return z.Close()
}

// ---- cases without a document

type MissingRow struct {
	ID     string    `json:"id"`
	Number string    `json:"number"`
	Title  string    `json:"title"`
	Stage  string    `json:"stage"`
	Status string    `json:"status"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

type Missing struct {
	Rows   []MissingRow `json:"rows"`
	Total  int          `json:"total"` // without the file
	Of     int          `json:"of"`    // cases that ask for it
	Oldest *time.Time   `json:"oldest,omitempty"`
}

// MissingFiles lists the cases whose question for a file ("contract", or
// "lines.receipt" in a table) has no answer. A person who may not see the
// question is not told.
func (s *Service) MissingFiles(ctx context.Context, by Actor, process, field string, running bool) (*Missing, error) {
	ts, err := s.DocTypes(ctx, by)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(ts, func(t DocType) bool { return t.Key == process })
	if i < 0 || !slices.ContainsFunc(ts[i].Files, func(f store.DataField) bool { return f.Key == field }) {
		return nil, invalid("choose a question for a file")
	}
	names := s.processNames(ctx)
	top, inner, _ := strings.Cut(field, ".")
	asks, rules := map[string]bool{}, map[string]*fieldRule{}
	out := &Missing{Rows: []MissingRow{}}
	out.Oldest, err = s.seenCases(ctx, by, []string{process}, running, func(c *store.Case) {
		if _, ok := asks[c.VersionID]; !ok {
			v, _ := s.S.GetVersion(ctx, c.VersionID)
			asks[c.VersionID] = slices.ContainsFunc(s.CaseFields(ctx, v), func(f store.DataField) bool { return f.Key == top })
			rules[c.VersionID] = s.fieldRules(ctx, c.VersionID, "")[top]
		}
		if !asks[c.VersionID] || c.Instance == nil {
			return
		}
		if r := rules[c.VersionID]; r != nil && !superuser(by) {
			if in := s.inApp(ctx, by, c.App); anyOf(in, r.hidden) || r.mask && !anyOf(in, r.unmask) {
				return
			}
		}
		out.Of++
		if !noFile(c.Instance.Vars[top], inner) {
			return
		}
		out.Total++
		if len(out.Rows) < docRows {
			out.Rows = append(out.Rows, MissingRow{ID: c.ID, Number: c.Number, Title: c.Title, Stage: names.label(process, "stage", c.Stage), Status: c.Status, By: s.nameOf(ctx, c.CreatedBy), At: c.CreatedAt})
		}
	})
	return out, err
}

// noFile reports whether a value holds no file; of a table, whether a row does not.
func noFile(v any, inner string) bool {
	if inner == "" {
		return len(fileRefs(v)) == 0
	}
	col, rest, _ := strings.Cut(inner, ".")
	rows, _ := v.([]any)
	return slices.ContainsFunc(rows, func(r any) bool {
		m, _ := r.(map[string]any)
		return noFile(m[col], rest)
	})
}
