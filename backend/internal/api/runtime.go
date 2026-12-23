package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
)

const readTime = 25 * time.Second // for one answer about the cluster

var writeTime = 15 * time.Second // for one line to a reader; shorter in a test

// Unwrap lets http.ResponseController set the time for writing.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// runtimeRoutes: the cluster the system runs in, for platform administrators.
// Off by default, see docs/SERVICES.md.
func (s *Server) runtimeRoutes(m *http.ServeMux, h func(string, func(http.ResponseWriter, *http.Request) (any, error))) {
	// every address is written in full: the tests that check who may call what find them in the text
	rt := func(route string, fn func(w http.ResponseWriter, r *http.Request) (any, error)) {
		h(route, func(w http.ResponseWriter, r *http.Request) (any, error) {
			if strings.HasPrefix(route, "GET ") && !strings.HasSuffix(route, "/follow") { // each question to the cluster may take its time, all of them together may not
				ctx, cancel := context.WithTimeout(r.Context(), readTime)
				defer cancel()
				r = r.WithContext(ctx)
			}
			v, err := fn(w, r)
			if errors.Is(err, app.ErrCluster) { // no fault of ours, and the page can say so
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": strings.TrimPrefix(err.Error(), app.ErrCluster.Error()+": "), "code": "cluster"})
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			return v, nil
		})
	}
	act := func(r *http.Request) (in app.RuntimeAct, err error) { return in, decode(r, &in) }

	rt("GET /api/platform/runtime", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.Runtime(r.Context(), actor(r)) })
	rt("GET /api/platform/runtime/workloads", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RuntimeWorkloads(r.Context(), actor(r))
	})
	rt("GET /api/platform/runtime/workloads/{kind}/{name}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RuntimeWorkload(r.Context(), actor(r), r.PathValue("kind"), r.PathValue("name"))
	})
	rt("GET /api/platform/runtime/events", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RuntimeEvents(r.Context(), actor(r))
	})
	rt("GET /api/platform/runtime/nodes", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RuntimeNodes(r.Context(), actor(r))
	})
	rt("GET /api/platform/runtime/apps", func(w http.ResponseWriter, r *http.Request) (any, error) { return s.S.LiveApps(r.Context(), actor(r)) })
	rt("GET /api/platform/runtime/alerts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RuntimeAlerts(r.Context(), actor(r))
	})
	rt("POST /api/platform/runtime/alerts", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.AddRuntimeAlerts(r.Context(), actor(r))
	})

	// versions of the program
	rt("GET /api/platform/runtime/deployments/{name}/revisions", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.S.RuntimeReleases(r.Context(), actor(r), r.PathValue("name"))
	})
	rt("GET /api/platform/runtime/deployments/{name}/compare", func(w http.ResponseWriter, r *http.Request) (any, error) {
		a, err := number(r, "a")
		if err != nil {
			return nil, err
		}
		b, err := number(r, "b")
		if err != nil {
			return nil, err
		}
		return s.S.RuntimeCompare(r.Context(), actor(r), r.PathValue("name"), a, b)
	})
	rt("GET /api/platform/runtime/deployments/{name}/rollback", func(w http.ResponseWriter, r *http.Request) (any, error) {
		to, err := number(r, "to")
		if err != nil {
			return nil, err
		}
		return s.S.RollbackPlan(r.Context(), actor(r), r.PathValue("name"), to, r.URL.Query().Get("together") == "1")
	})
	rt("POST /api/platform/runtime/deployments/{name}/rollback", func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := act(r)
		if err != nil {
			return nil, err
		}
		return s.S.Rollback(app.WithConfirm(r.Context(), r.Header.Get("X-Confirm")), actor(r), r.PathValue("name"), in)
	})
	rt("POST /api/platform/runtime/deployments/{name}/scale", func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := act(r)
		if err != nil {
			return nil, err
		}
		return s.S.ScaleRuntime(app.WithConfirm(r.Context(), r.Header.Get("X-Confirm")), actor(r), r.PathValue("name"), in)
	})
	rt("POST /api/platform/runtime/workloads/{kind}/{name}/restart", func(w http.ResponseWriter, r *http.Request) (any, error) {
		in, err := act(r)
		if err != nil {
			return nil, err
		}
		return s.S.RestartRuntime(app.WithConfirm(r.Context(), r.Header.Get("X-Confirm")), actor(r), r.PathValue("kind"), r.PathValue("name"), in)
	})

	// logs
	rt("GET /api/platform/runtime/pods/{pod}/log", func(w http.ResponseWriter, r *http.Request) (any, error) {
		q, err := logQuery(r)
		if err != nil {
			return nil, err
		}
		return s.S.RuntimeLog(r.Context(), actor(r), q)
	})
	rt("GET /api/platform/runtime/pods/{pod}/log/follow", s.followLog)
}

func number(r *http.Request, k string) (int64, error) {
	n, err := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%w: %s is not the number of a revision", app.ErrInvalid, k)
	}
	return n, nil
}

func logQuery(r *http.Request) (kube.LogQuery, error) {
	v := r.URL.Query()
	q := kube.LogQuery{Pod: r.PathValue("pod"), Container: v.Get("container"), Previous: v.Get("previous") == "1", Search: strings.TrimSpace(v.Get("search"))}
	var err error
	if x := v.Get("lines"); x != "" {
		if q.Lines, err = strconv.Atoi(x); err != nil || q.Lines < 0 {
			return q, fmt.Errorf("%w: lines is not a number", app.ErrInvalid)
		}
	}
	if x := v.Get("since"); x != "" {
		if q.Since, err = time.ParseDuration(x); err != nil || q.Since <= 0 {
			return q, fmt.Errorf("%w: since is not a time such as 15m or 2h", app.ErrInvalid)
		}
	}
	if x := v.Get("after"); x != "" {
		if q.After, err = time.Parse(time.RFC3339Nano, x); err != nil {
			return q, fmt.Errorf("%w: after is not a time", app.ErrInvalid)
		}
	}
	if len(q.Search) > 200 {
		return q, fmt.Errorf("%w: the text to search is too long", app.ErrInvalid)
	}
	return q, nil
}

// followLog sends lines as server-sent events: "line" {at, text}, and "end"
// {why} when the time or the number of lines is used up. The page opens it
// again with after= the time of the last line.
func (s *Server) followLog(w http.ResponseWriter, r *http.Request) (any, error) {
	q, err := logQuery(r)
	if err != nil {
		return nil, err
	}
	// a reader that takes nothing any more must not keep the place of others
	ctx, cancel := context.WithTimeout(r.Context(), kube.FollowTime+writeTime)
	defer cancel()
	lines, begun, ended := make(chan kube.LogLine), make(chan struct{}), make(chan struct{})
	var why string
	go func() {
		defer close(ended)
		why, err = s.S.FollowRuntimeLog(ctx, actor(r), q, func() { close(begun) }, func(l kube.LogLine) error {
			select {
			case lines <- l:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	select {
	case <-begun:
	case <-ended:
		return nil, err // nothing was sent yet: an ordinary answer
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform") // the web server in front would compress, and wait for more
	w.Header().Set("X-Accel-Buffering", "no")                 // nginx holds answers back otherwise
	w.WriteHeader(http.StatusOK)
	send := func(event string, v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	}
	out := http.NewResponseController(w)
	defer out.SetWriteDeadline(time.Time{}) // of the connection, which may serve another request
	flush := func() {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	flush()
	beat := time.NewTicker(15 * time.Second) // proxies close what is silent
	defer beat.Stop()
	for {
		select {
		case l := <-lines:
			_ = out.SetWriteDeadline(time.Now().Add(writeTime))
			send("line", l)
		case <-beat.C:
			_ = out.SetWriteDeadline(time.Now().Add(writeTime))
			fmt.Fprint(w, ": \n\n")
		case <-ended:
			_ = out.SetWriteDeadline(time.Now().Add(writeTime))
			if err != nil {
				why = "broken"
			}
			send("end", map[string]string{"why": why})
			flush()
			return nil, nil
		}
		flush()
	}
}
