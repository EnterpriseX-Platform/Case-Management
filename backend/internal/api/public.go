package api

import (
	"encoding/xml"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Pages for people without an account: services, following a case by its
// code, and public news. Everything here is limited by address, and codes
// are only ever sent in a body, never in an address that ends up in a log.

var errSlow = errors.New("too many requests, try again later")

func perHour(n, burst float64) *limiter {
	return &limiter{rate: n / 3600, burst: burst, buckets: map[string]*bucket{}}
}

func (s *Server) publicRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	sends, uploads, misses, icons := perHour(60, 30), perHour(300, 100), perHour(60, 20), perHour(1200, 300)
	limited := func(l *limiter, w http.ResponseWriter, r *http.Request) bool {
		ok, wait := l.allow(s.tenantKey(r)+"|"+s.clientIP(r), time.Now())
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		}
		return !ok
	}
	in := func(r *http.Request) *http.Request {
		return r.WithContext(app.WithLang(app.WithOrigin(r.Context(), s.clientIP(r)), langCookie(r)))
	}
	p := func(pattern string, fn func(w http.ResponseWriter, r *http.Request) (any, error)) {
		h(pattern, func(w http.ResponseWriter, r *http.Request) (any, error) { return fn(w, in(r)) })
	}
	body := func(w http.ResponseWriter, r *http.Request) ([]byte, error) {
		if limited(uploads, w, r) {
			return nil, errSlow
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.S.FileLimits(r.Context()).MaxBytes+1))
		if err != nil {
			return nil, errors.Join(app.ErrInvalid, err)
		}
		return b, nil
	}

	p("GET /api/public", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.PublicHome(r.Context()) })
	p("GET /api/public/news/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.PublicNewsItem(r.Context(), r.PathValue("id"))
	})
	m.HandleFunc("GET /api/public/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		f, data, err := s.S.PublicFile(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=300")
		sendOutside(w, f, data, true)
	})
	p("GET /api/public/manifest", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Manifest(r.Context()), nil })
	m.HandleFunc("GET /api/public/icon", func(w http.ResponseWriter, r *http.Request) {
		if limited(icons, w, r) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": errSlow.Error()})
			return
		}
		size, _ := strconv.Atoi(r.URL.Query().Get("size"))
		b, err := s.S.Icon(r.Context(), size, r.URL.Query().Get("colour"))
		if err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(b)
	})
	m.HandleFunc("GET /api/public/news.rss", func(w http.ResponseWriter, r *http.Request) { s.rss(w, r) })
	p("GET /api/public/services/{app}/{process}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.PublicForm(r.Context(), r.PathValue("app"), r.PathValue("process"))
	})
	p("POST /api/public/lists/{key}/choices", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var q app.ChoiceAsk
		if err := decode(r, &q); err != nil {
			return nil, err
		}
		return s.S.PublicChoices(r.Context(), r.PathValue("key"), q)
	})
	// the ticket stands in a header, never in an address; the body is the file
	p("POST /api/public/services/{app}/{process}/files", func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := body(w, r)
		if err != nil {
			return nil, err
		}
		r = s.visitor(r)
		return s.S.PublicUpload(r.Context(), r.PathValue("app"), r.PathValue("process"), r.Header.Get("X-Ticket"), r.URL.Query().Get("name"), b)
	})
	p("POST /api/public/services/{app}/{process}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var x struct {
			Ticket string         `json:"ticket"`
			Notice string         `json:"notice"`
			Data   map[string]any `json:"data"`
		}
		if err := decode(r, &x); err != nil {
			return nil, err
		}
		if limited(sends, w, r) {
			return nil, errSlow
		}
		r = s.visitor(r)
		return s.S.PublicSend(r.Context(), r.PathValue("app"), r.PathValue("process"), x.Ticket, x.Notice, x.Data)
	})
	// a code: somebody who guesses is stopped, somebody who has one is not
	type coded = trackIn
	guarded := func(w http.ResponseWriter, r *http.Request, do func() error) error {
		key := s.tenantKey(r) + "|" + s.clientIP(r)
		if ok, wait := misses.has(key, time.Now()); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			return errSlow
		}
		err := do()
		if errors.Is(err, app.ErrCode) {
			misses.allow(key, time.Now())
		}
		return err
	}
	track := func(pattern string, fn func(r *http.Request, x coded) (any, error)) {
		p(pattern, func(w http.ResponseWriter, r *http.Request) (any, error) {
			var x coded
			if err := decode(r, &x); err != nil {
				return nil, err
			}
			var out any
			err := guarded(w, r, func() (err error) { out, err = fn(r, x); return err })
			if err != nil {
				return nil, err
			}
			return out, nil
		})
	}
	track("POST /api/public/track", func(r *http.Request, x coded) (any, error) { return s.S.Track(r.Context(), x.Code) })
	track("POST /api/public/track/send", func(r *http.Request, x coded) (any, error) {
		return s.S.TrackSend(r.Context(), x.Code, x.Work, x.Data)
	})
	track("POST /api/public/track/point", func(r *http.Request, x coded) (any, error) {
		return map[string]bool{"done": x.Done}, s.S.TrackPoint(r.Context(), x.Code, x.Work, x.Point, x.Done)
	})
	track("POST /api/public/track/talk", func(r *http.Request, x coded) (any, error) {
		if ok, _ := sends.allow(s.tenantKey(r)+"|"+s.clientIP(r), time.Now()); !ok {
			return nil, errSlow
		}
		if err := s.S.TrackSay(r.Context(), x.Code, x.Text, x.Files); err != nil {
			return nil, err
		}
		return s.S.Track(r.Context(), x.Code)
	})
	track("POST /api/public/track/consent", func(r *http.Request, x coded) (any, error) {
		if err := s.S.TrackConsent(r.Context(), x.Code, x.Purpose, x.Given); err != nil {
			return nil, err
		}
		return s.S.Track(r.Context(), x.Code)
	})
	track("POST /api/public/track/ask", func(r *http.Request, x coded) (any, error) {
		if ok, _ := sends.allow(s.tenantKey(r)+"|"+s.clientIP(r), time.Now()); !ok {
			return nil, errSlow
		}
		if err := s.S.TrackAsk(r.Context(), x.Code, x.Kind, x.Text); err != nil {
			return nil, err
		}
		return s.S.Track(r.Context(), x.Code)
	})
	track("POST /api/public/letter", func(r *http.Request, x coded) (any, error) { return s.S.CheckLetter(r.Context(), x.Code) })
	// the code stands in a header here: the body is the file
	p("POST /api/public/track/files", func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := body(w, r)
		if err != nil {
			return nil, err
		}
		var f *store.FileMeta
		err = guarded(w, r, func() (err error) {
			f, err = s.S.TrackUpload(r.Context(), r.Header.Get("X-Code"), r.URL.Query().Get("name"), b)
			return err
		})
		if err != nil {
			return nil, err
		}
		return f, nil
	})
	m.HandleFunc("POST /api/public/track/file", func(w http.ResponseWriter, r *http.Request) {
		r = in(r)
		var x coded
		if err := decode(r, &x); err != nil {
			writeErr(w, err)
			return
		}
		var f *store.FileMeta
		var data []byte
		if err := guarded(w, r, func() (err error) { f, data, err = s.S.TrackFile(r.Context(), x.Code, x.File); return err }); err != nil {
			writeErr(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		sendOutside(w, f, data, false)
	})
}

// sendOutside gives a file to somebody who may be anybody: it opens in no
// page of the system and runs nothing.
func sendOutside(w http.ResponseWriter, f *store.FileMeta, data []byte, inline bool) {
	disp := "attachment"
	if inline && app.Inline(f) {
		disp = "inline"
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": f.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
	_, _ = w.Write(data)
}

// has reports whether key may still try, without using a try up.
func (l *limiter) has(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[key]
	if b == nil {
		return true, 0
	}
	if n := b.tokens + now.Sub(b.last).Seconds()*l.rate; n < 1 {
		return false, time.Duration((1 - n) / l.rate * float64(time.Second))
	}
	return true, 0
}

func (s *Server) rss(w http.ResponseWriter, r *http.Request) {
	site := firstNonEmpty(r.URL.Query().Get("app"), r.Header.Get("X-App"))
	base, err := s.S.SiteAddress(r.Context(), site)
	link := base
	if err == nil {
		link, err = s.S.SiteLink(r.Context(), site)
	}
	if err != nil { // the organisation's own page, with the news of everybody
		site, base = "", strings.TrimRight(s.webBase(r), "/")+"/"+s.tenantKey(r)+"/public"
		link = base
	}
	news, err := s.S.SiteNews(r.Context(), site)
	if err != nil {
		writeErr(w, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	type item struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		GUID  string `xml:"guid"`
		Text  string `xml:"description,omitempty"`
		Kind  string `xml:"category,omitempty"`
		At    string `xml:"pubDate"`
	}
	type channel struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		Text  string `xml:"description"`
		Lang  string `xml:"language"`
		Items []item `xml:"item"`
	}
	name := s.S.TenantName(r.Context())
	c := channel{Title: name, Link: link, Lang: firstNonEmpty(lang, "th")}
	c.Text = c.Title
	for i, n := range news {
		if i == 50 {
			break
		}
		// a reader knows an entry by its guid: that one never changes
		at := "/news/" + url.PathEscape(n.ID)
		c.Items = append(c.Items, item{n.Title.In(c.Lang), link + at, base + at, n.Summary.In(c.Lang), n.Category, n.At.Format(time.RFC1123Z)})
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Channel channel  `xml:"channel"`
	}{Version: "2.0", Channel: c})
}
