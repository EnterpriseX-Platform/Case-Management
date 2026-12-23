package store

import (
	"context"
	"sort"
	"time"
)

// FileRef points to an uploaded file.
type FileRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// NewsContent is what an editor writes and readers get once it is approved.
type NewsContent struct {
	Title    Text      `json:"title"`
	Summary  Text      `json:"summary"`
	Body     Text      `json:"body"`
	Category string    `json:"category,omitempty"`
	Image    *FileRef  `json:"image,omitempty"`
	ImageAlt string    `json:"imageAlt,omitempty"` // what the picture shows; empty = only decoration
	Files    []FileRef `json:"files,omitempty"`
	Pinned   bool      `json:"pinned,omitempty"`
	Urgent   bool      `json:"urgent,omitempty"`   // at the top of every page until it is read
	MustRead bool      `json:"mustRead,omitempty"` // readers confirm that they have read it
	AskAgain bool      `json:"askAgain,omitempty"` // those who confirmed before are asked again
	Public   bool      `json:"public,omitempty"`   // also without signing in
	Roles    []string  `json:"roles,omitempty"`    // who it is for (roles of the app, or of the organisation); empty = everyone
	Orgs     []string  `json:"orgs,omitempty"`     // codes of organisations; empty = all
	// shown from and until; afterwards it stays in the list of older news
	From *time.Time `json:"from,omitempty"`
	To   *time.Time `json:"to,omitempty"`
}

// News is an announcement of the organisation or of one app. Readers see
// Live; a change is made in Draft and approved again.
type News struct {
	ID        string       `json:"id"`
	App       string       `json:"app,omitempty"`
	State     string       `json:"state"` // draft | review | done (nothing waits)
	Draft     NewsContent  `json:"draft"`
	Live      *NewsContent `json:"live,omitempty"`
	LiveAt    *time.Time   `json:"liveAt,omitempty"` // first approved
	AckNo     int          `json:"ackNo,omitempty"`  // confirmations before this one do not count any more
	Rev       int          `json:"rev"`
	Author    string       `json:"author"` // who changed it last
	Approver  string       `json:"approver,omitempty"`
	Reason    string       `json:"reason,omitempty"` // why it came back
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

// NewsRead says that a person opened an announcement and confirmed it.
type NewsRead struct {
	News  string     `json:"news"`
	User  string     `json:"user"`
	At    time.Time  `json:"at"`
	AckAt *time.Time `json:"ackAt,omitempty"`
	AckNo int        `json:"ackNo,omitempty"`
}

// NewsStore keeps announcements and who read them.
type NewsStore interface {
	PutNews(ctx context.Context, n *News) error
	GetNews(ctx context.Context, id string) (*News, error)
	ListNews(ctx context.Context) ([]*News, error) // newest first
	DeleteNews(ctx context.Context, id string) error
	PutNewsRead(ctx context.Context, r *NewsRead) error
	// NewsReads lists what one person read, or who read one announcement.
	NewsReads(ctx context.Context, news, user string) ([]*NewsRead, error)
}

func (m *Memory) PutNews(ctx context.Context, n *News) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.news == nil {
		m.news = map[string]*News{}
	}
	m.news[n.ID] = cp(n)
	return nil
}

func (m *Memory) GetNews(ctx context.Context, id string) (*News, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if n, ok := m.news[id]; ok {
		return cp(n), nil
	}
	return nil, ErrNotFound
}

func (m *Memory) ListNews(ctx context.Context) ([]*News, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*News
	for _, n := range m.news {
		out = append(out, cp(n))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *Memory) DeleteNews(ctx context.Context, id string) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.news, id)
	for k, r := range m.newsReads {
		if r.News == id {
			delete(m.newsReads, k)
		}
	}
	return nil
}

func (m *Memory) PutNewsRead(ctx context.Context, r *NewsRead) error {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.newsReads == nil {
		m.newsReads = map[string]*NewsRead{}
	}
	m.newsReads[r.News+"#"+r.User] = cp(r)
	return nil
}

func (m *Memory) NewsReads(ctx context.Context, news, user string) ([]*NewsRead, error) {
	m = m.at(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*NewsRead
	for _, r := range m.newsReads {
		if (news == "" || r.News == news) && (user == "" || r.User == user) {
			out = append(out, cp(r))
		}
	}
	return out, nil
}

func (p *Postgres) PutNews(ctx context.Context, n *News) error { return p.putDoc(ctx, "news", n.ID, n) }
func (p *Postgres) GetNews(ctx context.Context, id string) (*News, error) {
	return one[News](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='news' AND key=$2`, p.tenant(ctx), id)
}
func (p *Postgres) ListNews(ctx context.Context) ([]*News, error) {
	return many[News](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='news' ORDER BY data->>'createdAt' DESC`, p.tenant(ctx))
}
func (p *Postgres) DeleteNews(ctx context.Context, id string) error {
	if err := p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='newsread' AND data->>'news'=$2`, p.tenant(ctx), id); err != nil {
		return err
	}
	return p.exec(ctx, `DELETE FROM cm_doc WHERE tenant_id=$1 AND kind='news' AND key=$2`, p.tenant(ctx), id)
}
func (p *Postgres) PutNewsRead(ctx context.Context, r *NewsRead) error {
	return p.putDoc(ctx, "newsread", r.News+"#"+r.User, r)
}
func (p *Postgres) NewsReads(ctx context.Context, news, user string) ([]*NewsRead, error) {
	return many[NewsRead](ctx, p.q(ctx), `SELECT data FROM cm_doc WHERE tenant_id=$1 AND kind='newsread' AND ($2='' OR data->>'news'=$2) AND ($3='' OR data->>'user'=$3)`, p.tenant(ctx), news, user)
}
