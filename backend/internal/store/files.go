package store

import (
	"context"
	"sort"
	"strings"
	"time"
)

// FileMeta describes an uploaded file. The content is kept by a blob driver
// (the database or a directory); Text is the extracted text used by search.
type FileMeta struct {
	ID           string     `json:"id"`
	CaseID       string     `json:"caseId,omitempty"` // empty until the file is attached to a case
	Owner        string     `json:"owner,omitempty"`  // of a file outside cases: "news:<id>" or "page:<key>"
	Name         string     `json:"name"`
	ContentType  string     `json:"contentType"`
	Size         int64      `json:"size"`
	SHA256       string     `json:"sha256"`
	Storage      string     `json:"storage"` // db | dir | s3
	UploadedBy   string     `json:"uploadedBy"`
	UploadedAt   time.Time  `json:"uploadedAt"`
	Deleted      bool       `json:"deleted,omitempty"`
	DeletedBy    string     `json:"deletedBy,omitempty"`
	DeletedAt    *time.Time `json:"deletedAt,omitempty"`
	DeleteReason string     `json:"deleteReason,omitempty"`
	Text         string     `json:"text,omitempty"`
	// Doc is the first version of the document this file is a version of, No
	// its number; both empty while there is only one.
	Doc string `json:"doc,omitempty"`
	No  int    `json:"no,omitempty"`
	// Class is who it is meant for: "" (internal) | public | confidential.
	Class string `json:"class,omitempty"`
	// Scan is the state of the virus check: "" (none set up) | pending | clean.
	Scan   string     `json:"scan,omitempty"`
	ScanAt *time.Time `json:"scanAt,omitempty"`
	Key    string     `json:"key,omitempty"` // the content's own key, encrypted; never leaves the server
}

// FileStore keeps file metadata and, for the database driver, the content.
// Implemented by Memory and Postgres; callers type-assert it.
type FileStore interface {
	PutFile(ctx context.Context, f *FileMeta) error
	GetFile(ctx context.Context, id string) (*FileMeta, error)
	ListFiles(ctx context.Context, caseID string) ([]*FileMeta, error)
	// FilesOfCases lists the files of many cases at once, without their text.
	FilesOfCases(ctx context.Context, caseIDs []string) ([]*FileMeta, error)
	// UnscannedFiles lists files waiting for the virus check, oldest first.
	UnscannedFiles(ctx context.Context, limit int) ([]*FileMeta, error)
	DeleteBlob(ctx context.Context, id string) error
	PutBlob(ctx context.Context, id string, data []byte) error
	GetBlob(ctx context.Context, id string) ([]byte, error)
}

// SearchDoc is the indexed text of one case.
type SearchDoc struct {
	CaseID     string    `json:"caseId"`
	ProcessKey string    `json:"processKey"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Revision   int       `json:"revision"`
	Body       string    `json:"body"`
}

// SearchQuery is a parsed full-text query. Every group must match (one of
// its alternatives); no Not term may match. Terms are matched as substrings
// (case-insensitive), so words in scripts without spaces match partially.
type SearchQuery struct {
	Groups     [][]string
	Not        []string
	Raw        string // the positive terms joined, used for ranking
	ProcessKey string
	Status     string
	From, To   *time.Time
	Limit      int
}

// Searcher is the full-text case index. Implemented by Memory and Postgres.
type Searcher interface {
	PutSearchDoc(ctx context.Context, d *SearchDoc) error
	MarkSearchStale(ctx context.Context, caseID string) error
	// StaleSearch lists cases whose index entry is missing or older than the case.
	StaleSearch(ctx context.Context, limit int) ([]string, error)
	SearchCases(ctx context.Context, q SearchQuery) ([]*SearchDoc, error)
}

type memFiles struct {
	files map[string]*FileMeta
	blobs map[string][]byte
	docs  map[string]*SearchDoc
}

func (m *Memory) fl() *memFiles {
	if m.f == nil {
		m.f = &memFiles{files: map[string]*FileMeta{}, blobs: map[string][]byte{}, docs: map[string]*SearchDoc{}}
	}
	return m.f
}

func (m *Memory) PutFile(ctx context.Context, f *FileMeta) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fl().files[f.ID] = cp(f)
	return nil
}
func (m *Memory) GetFile(ctx context.Context, id string) (*FileMeta, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.fl().files[id]; ok {
		return cp(f), nil
	}
	return nil, ErrNotFound
}
func (m *Memory) ListFiles(ctx context.Context, caseID string) ([]*FileMeta, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*FileMeta
	for _, f := range m.fl().files {
		if f.CaseID == caseID {
			out = append(out, cp(f))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.Before(out[j].UploadedAt) })
	return out, nil
}
func (m *Memory) FilesOfCases(ctx context.Context, caseIDs []string) ([]*FileMeta, error) {
	of := map[string]bool{}
	for _, c := range caseIDs {
		of[c] = c != ""
	}
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*FileMeta
	for _, f := range m.fl().files {
		if of[f.CaseID] {
			out = append(out, cp(f))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.Before(out[j].UploadedAt) })
	return out, nil
}
func (m *Memory) UnscannedFiles(ctx context.Context, limit int) ([]*FileMeta, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*FileMeta
	for _, f := range m.fl().files {
		if f.Scan == "pending" && !f.Deleted {
			out = append(out, cp(f))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.Before(out[j].UploadedAt) })
	return out[:min(limit, len(out))], nil
}
func (m *Memory) DeleteBlob(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fl().blobs, id)
	return nil
}
func (m *Memory) PutBlob(ctx context.Context, id string, data []byte) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fl().blobs[id] = append([]byte(nil), data...)
	return nil
}
func (m *Memory) GetBlob(ctx context.Context, id string) ([]byte, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if b, ok := m.fl().blobs[id]; ok {
		return append([]byte(nil), b...), nil
	}
	return nil, ErrNotFound
}

func (m *Memory) PutSearchDoc(ctx context.Context, d *SearchDoc) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	c := *d
	m.fl().docs[d.CaseID] = &c
	return nil
}
func (m *Memory) MarkSearchStale(ctx context.Context, caseID string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.fl().docs[caseID]; ok {
		d.Revision = -1
	}
	return nil
}
func (m *Memory) StaleSearch(ctx context.Context, limit int) ([]string, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for id, c := range m.cases {
		if d, ok := m.fl().docs[id]; !ok || d.Revision != c.Revision {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// SearchCases (memory): substring matching, ranked by matched terms then recency.
func (m *Memory) SearchCases(ctx context.Context, q SearchQuery) ([]*SearchDoc, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	type hit struct {
		d     *SearchDoc
		score int
	}
	var hits []hit
	for _, d := range m.fl().docs {
		if !q.Filter(d) {
			continue
		}
		ok, score := q.Match(d.Body)
		if ok {
			c := *d
			hits = append(hits, hit{&c, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].d.UpdatedAt.After(hits[j].d.UpdatedAt)
	})
	var out []*SearchDoc
	for _, h := range hits {
		if q.Limit > 0 && len(out) >= q.Limit {
			break
		}
		out = append(out, h.d)
	}
	return out, nil
}

// Filter applies the case type, status and date filters.
func (q SearchQuery) Filter(d *SearchDoc) bool {
	if q.ProcessKey != "" && d.ProcessKey != q.ProcessKey || q.Status != "" && d.Status != q.Status {
		return false
	}
	if q.From != nil && d.CreatedAt.Before(*q.From) || q.To != nil && !d.CreatedAt.Before(*q.To) {
		return false
	}
	return true
}

// Match reports whether text satisfies the query and how many terms occur.
func (q SearchQuery) Match(text string) (bool, int) {
	low := strings.ToLower(text)
	score := 0
	for _, g := range q.Groups {
		any := false
		for _, t := range g {
			if n := strings.Count(low, strings.ToLower(t)); n > 0 {
				any = true
				score += n
			}
		}
		if !any {
			return false, 0
		}
	}
	for _, t := range q.Not {
		if strings.Contains(low, strings.ToLower(t)) {
			return false, 0
		}
	}
	return true, score
}

var _ FileStore = (*Memory)(nil)
var _ Searcher = (*Memory)(nil)
