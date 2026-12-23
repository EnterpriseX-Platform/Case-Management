// Package kube looks at the part of a Kubernetes (or k3s) cluster this system
// runs in: its own namespace, and there only the workloads that carry its
// label. It speaks plain HTTPS to the API of the cluster with the account of
// the pod.
//
// What it hands out never holds the value of an environment variable, the
// text of an annotation other than the change cause, or anything of a Secret
// (which it never asks for). What Kubernetes writes as free text goes through
// a Mask.
package kube

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Label is what a deployment or stateful set must carry to be seen here.
	Label = "app.kubernetes.io/part-of"
	// DefaultSelector fits the manifests in deploy/.
	DefaultSelector = Label + "=case-management"
	// ActionsLabel with "off" keeps a workload (the database) to looking only.
	ActionsLabel = "case-management.io/actions"

	accountDir   = "/var/run/secrets/kubernetes.io/serviceaccount/"
	callTime     = 10 * time.Second
	answerLimit  = 16 << 20 // of one answer
	pageSize     = 500
	mostPages    = 20 // of one list
	errorLimit   = 64 << 10
	defaultScale = 10
)

var (
	ErrNotFound = errors.New("not found in the cluster")
	ErrRefused  = errors.New("the cluster does not allow this")
	ErrConflict = errors.New("changed in the cluster meanwhile")
	ErrInvalid  = errors.New("not possible")
)

// Config says where the cluster is and what may be done there.
type Config struct {
	API, TokenFile, CAFile string
	Namespace, Selector    string
	Pod                    string // the pod this program runs in, "" outside a cluster
	Watch, Actions         bool
	MaxReplicas            int
}

// FromEnv reads the settings; inside a cluster only KUBE_WATCH is needed.
func FromEnv() Config {
	on := func(k string) bool { return strings.EqualFold(strings.TrimSpace(os.Getenv(k)), "on") }
	c := Config{API: os.Getenv("KUBE_API"), TokenFile: os.Getenv("KUBE_TOKEN_FILE"), CAFile: os.Getenv("KUBE_CA_FILE"),
		Namespace: strings.TrimSpace(os.Getenv("KUBE_NAMESPACE")), Selector: strings.TrimSpace(os.Getenv("KUBE_SELECTOR")),
		Watch: on("KUBE_WATCH"), Actions: on("KUBE_WATCH") && on("KUBE_ACTIONS")}
	if host := os.Getenv("KUBERNETES_SERVICE_HOST"); host != "" {
		c.Pod, _ = os.Hostname()
		if c.API == "" { // the account of the pod belongs to this cluster only
			c.API = "https://" + net.JoinHostPort(host, or(os.Getenv("KUBERNETES_SERVICE_PORT"), "443"))
			c.TokenFile, c.CAFile = or(c.TokenFile, accountDir+"token"), or(c.CAFile, accountDir+"ca.crt")
			if c.Namespace == "" {
				b, _ := os.ReadFile(accountDir + "namespace")
				c.Namespace = strings.TrimSpace(string(b))
			}
		}
	}
	c.Selector = or(c.Selector, DefaultSelector)
	c.MaxReplicas, _ = strconv.Atoi(os.Getenv("KUBE_MAX_REPLICAS"))
	if c.MaxReplicas < 1 {
		c.MaxReplicas = defaultScale
	}
	return c
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Client reads and changes the workloads of one namespace.
type Client struct {
	Config
	Mask func(string) string
	Now  func() time.Time
	base *url.URL
	mu   sync.Mutex   // guards http and last
	http *http.Client // made at the first call
	last *look        // see Recent
}

func New(c Config) (*Client, error) {
	u, err := url.Parse(c.API)
	switch {
	case c.API == "":
		return nil, errors.New("there is no cluster: the program does not run in a pod and KUBE_API is not set")
	case err != nil || u.Host == "" || u.Scheme != "https": // the token must not travel in the clear
		return nil, errors.New("KUBE_API must be an https address")
	case !nameRe.MatchString(c.Namespace):
		return nil, errors.New("the namespace is not known: set KUBE_NAMESPACE")
	case c.TokenFile == "":
		return nil, errors.New("KUBE_TOKEN_FILE is not set")
	}
	c.Selector = or(c.Selector, DefaultSelector)
	if c.MaxReplicas < 1 {
		c.MaxReplicas = defaultScale
	}
	return &Client{Config: c, Mask: func(s string) string { return s }, Now: time.Now, base: u}, nil
}

func (c *Client) client() (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.http != nil {
		return c.http, nil
	}
	conf := &tls.Config{MinVersion: tls.VersionTLS12}
	if c.CAFile != "" {
		pem, err := os.ReadFile(c.CAFile)
		if err != nil {
			return nil, fmt.Errorf("the certificate of the cluster cannot be read: %w", err)
		}
		conf.RootCAs = x509.NewCertPool()
		if !conf.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("the certificate file of the cluster holds no certificate")
		}
	}
	// no proxy and no redirects: the token is for this address only
	c.http = &http.Client{
		Transport:     &http.Transport{TLSClientConfig: conf, ForceAttemptHTTP2: true, TLSHandshakeTimeout: callTime, IdleConnTimeout: time.Minute, MaxIdleConnsPerHost: 8},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c.http, nil
}

// open sends one request; the caller closes the body. The path is made of
// constants and of names that passed name().
func (c *Client) open(ctx context.Context, method, path string, q url.Values, body []byte, kind string) (*http.Response, error) {
	h, err := c.client()
	if err != nil {
		return nil, err
	}
	// read every time: the kubelet renews the token about every hour
	tok, err := os.ReadFile(c.TokenFile)
	if err != nil {
		return nil, fmt.Errorf("the token of the account cannot be read: %w", err)
	}
	u := *c.base
	u.Path, u.RawQuery = strings.TrimRight(u.Path, "/")+path, q.Encode()
	r, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	r.Header.Set("Accept", "application/json, */*")
	r.Header.Set("User-Agent", "case-management")
	if kind != "" {
		r.Header.Set("Content-Type", kind)
	}
	res, err := h.Do(r)
	if err != nil {
		return nil, fmt.Errorf("the cluster does not answer: %w", err)
	}
	if res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	return nil, c.failed(res)
}

// Failure is what the cluster said when it did not do as asked.
type Failure struct {
	Code    int
	Message string
	kind    error
}

func (f *Failure) Error() string {
	if f.kind != nil {
		return f.kind.Error() + ": " + f.Message
	}
	return fmt.Sprintf("the cluster answered %d: %s", f.Code, f.Message)
}
func (f *Failure) Unwrap() error { return f.kind }

func (c *Client) failed(res *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(res.Body, errorLimit))
	var st struct{ Message string }
	if json.Unmarshal(b, &st) != nil || st.Message == "" {
		st.Message = http.StatusText(res.StatusCode)
	}
	f := &Failure{Code: res.StatusCode, Message: c.Mask(st.Message)}
	switch res.StatusCode {
	case http.StatusNotFound:
		f.kind = ErrNotFound
	case http.StatusForbidden:
		f.kind = ErrRefused
	case http.StatusConflict:
		f.kind = ErrConflict
	}
	return f
}

func (c *Client) call(ctx context.Context, method, path string, q url.Values, body []byte, kind string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	res, err := c.open(ctx, method, path, q, body, kind)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, answerLimit+1))
	if err != nil {
		return fmt.Errorf("the cluster does not answer: %w", err)
	}
	if len(b) > answerLimit {
		return errors.New("the answer of the cluster is too large")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// list reads all pages of a list.
func list[T any](ctx context.Context, c *Client, path string, q url.Values) ([]T, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("limit", strconv.Itoa(pageSize))
	var out []T
	for range mostPages {
		var page struct {
			Metadata struct{ Continue string }
			Items    []T
		}
		if err := c.call(ctx, http.MethodGet, path, q, nil, "", &page); err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		if page.Metadata.Continue == "" {
			break
		}
		q.Set("continue", page.Metadata.Continue)
	}
	return out, nil
}

// ns is a path inside the one namespace.
func (c *Client) ns(group, kind string) string {
	if group == "" {
		return "/api/v1/namespaces/" + c.Namespace + "/" + kind
	}
	return "/apis/" + group + "/namespaces/" + c.Namespace + "/" + kind
}

// nameRe is a DNS name as Kubernetes wants it. A name from outside becomes
// part of an address and of a field selector: nothing else gets through.
var nameRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)

func name(x string) (string, error) {
	if len(x) > 253 || !nameRe.MatchString(x) {
		return "", fmt.Errorf("%w: no such name", ErrNotFound)
	}
	return x, nil
}

// Version is the version of the cluster, such as v1.31.4+k3s1.
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct{ GitVersion string }
	err := c.call(ctx, http.MethodGet, "/version", nil, nil, "", &v)
	return v.GitVersion, err
}
