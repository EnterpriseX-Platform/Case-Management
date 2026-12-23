package kube

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	usualLines  = 200
	MostLines   = 2000
	scanLines   = 20000    // looked through when a text is searched
	lineLimit   = 4 << 10  // shown of one line
	lineBuffer  = 16 << 10 // read of one line; the kubelet writes no longer pieces
	lineEnd     = 1 << 10  // of a line that was cut: may hold half a secret
	logLimit    = 16 << 20 // read from the cluster for one page
	FollowLines = 5000
	FollowTime  = 5 * time.Minute
)

// LogQuery asks for the end of the log of one container.
type LogQuery struct {
	Pod, Container string        // no container = the first
	Lines          int           // 0 = 200, at most 2000
	Since          time.Duration // 0 = as far back as the lines go
	After          time.Time     // only what came later: for asking again
	Previous       bool          // of the container before the last restart
	Search         string        // a text, large and small letters alike
}

type LogLine struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

type LogPage struct {
	Pod        string     `json:"pod"`
	Workload   string     `json:"workload"`
	Container  string     `json:"container"`
	Containers []string   `json:"containers"`
	Lines      []LogLine  `json:"lines"`
	Next       *time.Time `json:"next,omitempty"` // ask with after= this for what comes later
	Cut        bool       `json:"cut,omitempty"`  // there was more than is shown
	Note       string     `json:"note,omitempty"` // why there is nothing
}

func (c *Client) logOf(ctx context.Context, q LogQuery) (*LogPage, error) {
	p, err := c.podBy(ctx, q.Pod)
	if err != nil {
		return nil, err
	}
	page := &LogPage{Pod: p.Metadata.Name, Workload: p.workload, Container: q.Container, Lines: []LogLine{}}
	found := false
	for _, k := range p.Spec.Containers {
		page.Containers = append(page.Containers, k.Name)
		found = found || k.Name == q.Container
	}
	if q.Container == "" && len(page.Containers) > 0 {
		page.Container, found = page.Containers[0], true
	}
	if !found {
		return nil, fmt.Errorf("%w: no such container", ErrNotFound)
	}
	return page, nil
}

func (c *Client) readLog(ctx context.Context, page *LogPage, q LogQuery, tail int, follow bool) (io.ReadCloser, error) {
	v := url.Values{"container": {page.Container}, "timestamps": {"true"}, "tailLines": {strconv.Itoa(tail)}}
	if q.Previous {
		v.Set("previous", "true")
	}
	if follow {
		v.Set("follow", "true")
	}
	if !q.After.IsZero() {
		v.Set("sinceTime", q.After.UTC().Truncate(time.Second).Format(time.RFC3339))
	} else if q.Since > 0 {
		v.Set("sinceSeconds", strconv.Itoa(max(int(q.Since.Seconds()), 1)))
	}
	res, err := c.open(ctx, http.MethodGet, c.ns("", "pods")+"/"+page.Pod+"/log", v, nil, "")
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// lines calls fn for every line that was asked for, masked, until fn says no.
// It says how many lines there were with those that were not asked for.
func (c *Client) lines(r io.Reader, q LogQuery, fn func(LogLine) bool) (seen int, err error) {
	find := strings.ToLower(q.Search)
	b := bufio.NewReaderSize(r, lineBuffer)
	for {
		raw, more, err := b.ReadLine()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return seen, nil
			}
			return seen, err
		}
		seen++
		line, long := string(raw), more
		for more && err == nil { // the rest of a very long line
			_, more, err = b.ReadLine()
		}
		x := LogLine{Text: line}
		if stamp, text, ok := strings.Cut(line, " "); ok {
			if at, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
				x.At, x.Text = at, text
			}
		}
		if !q.After.IsZero() && !x.At.After(q.After) {
			continue
		}
		// masked first: searching must not tell what is hidden
		if x.Text = c.Mask(strings.ToValidUTF8(x.Text, "\uFFFD")); find != "" && !strings.Contains(strings.ToLower(x.Text), find) {
			continue
		}
		// cut after the masking, which has to see whole words
		show := lineLimit
		if long {
			show = min(show, max(len(x.Text)-lineEnd, 0))
		}
		if len(x.Text) > show {
			x.Text = strings.ToValidUTF8(x.Text[:show], "") + "…"
		}
		if !fn(x) {
			return seen, nil
		}
	}
}

// Logs reads the end of a log.
func (c *Client) Logs(ctx context.Context, q LogQuery) (*LogPage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*callTime)
	defer cancel()
	page, err := c.logOf(ctx, q)
	if err != nil {
		return nil, err
	}
	if q.Lines <= 0 {
		q.Lines = usualLines
	}
	q.Lines = min(q.Lines, MostLines)
	tail := q.Lines + 1 // one more tells whether there is more
	if q.Search != "" || !q.After.IsZero() {
		tail = scanLines
	}
	for {
		r, err := c.readLog(ctx, page, q, tail, false)
		var f *Failure
		if errors.As(err, &f) && f.Code == http.StatusBadRequest { // no earlier container, or it has not started
			page.Note = "The container has not written anything yet"
			if q.Previous {
				page.Note = "There is no earlier container: it has not restarted on this pod"
			}
			return page, nil
		}
		if err != nil {
			return nil, err
		}
		in := &io.LimitedReader{R: r, N: logLimit}
		seen, err := c.lines(in, q, func(x LogLine) bool {
			if len(page.Lines) >= 2*q.Lines { // keep the newest without holding everything
				page.Lines, page.Cut = append(page.Lines[:0], page.Lines[len(page.Lines)-q.Lines:]...), true
			}
			page.Lines = append(page.Lines, x)
			return true
		})
		_ = r.Close()
		if err != nil {
			return nil, fmt.Errorf("the log cannot be read: %w", err)
		}
		if in.N <= 0 && seen > 1 { // too much, and the newest lines come last: fewer of them
			page.Lines, tail = page.Lines[:0], seen/2
			page.Cut = true
			continue
		}
		page.Cut = page.Cut || seen >= tail && tail == scanLines // what is older was not looked through
		break
	}
	if n := len(page.Lines) - q.Lines; n > 0 {
		page.Lines, page.Cut = page.Lines[n:], true
	}
	if n := len(page.Lines); n > 0 {
		page.Next = &page.Lines[n-1].At
	} else if !q.After.IsZero() {
		page.Next = &q.After
	}
	return page, nil
}

// Follow sends the end of a log and then what is written, for a few minutes.
// It says why it ended: time | lines | end.
func (c *Client) Follow(ctx context.Context, q LogQuery, fn func(LogLine) error) (string, error) {
	page, err := c.logOf(ctx, q)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, FollowTime)
	defer cancel()
	q.Previous = false
	tail := min(max(q.Lines, 0), MostLines)
	if !q.After.IsZero() {
		tail = MostLines
	}
	r, err := c.readLog(ctx, page, q, tail, true)
	if err != nil {
		return "", err
	}
	defer r.Close()
	n, why, bad := 0, "end", error(nil)
	_, err = c.lines(r, q, func(x LogLine) bool {
		if bad = fn(x); bad != nil {
			return false
		}
		if n++; n >= FollowLines {
			why = "lines"
			return false
		}
		return true
	})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "time", nil
	}
	return why, errors.Join(err, bad)
}
