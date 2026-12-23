package kube_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube/kubetest"
)

func TestMaskMore(t *testing.T) {
	m := kube.NewMask([]string{"SMTP_PASSWORD=" + kubetest.Secret})
	for in, want := range map[string]string{
		`{"password":"two words","user":"x"}`:                  `{"password":"•••","user":"x"}`,
		`{"password":"a\"b c","user":"x"}`:                     `{"password":"•••","user":"x"}`,
		`{\"client_secret\":\"abc 123\",\"x\":1}`:              `{\"client_secret\":\"•••\",\"x\":1}`,
		`password='two words' next=1`:                          `password='•••' next=1`,
		`pwd=hunter22 passphrase: hunter22`:                    `pwd=••• passphrase: •••`,
		`Cookie: cm_session=abcdef1234; other=1`:               `Cookie: •••`,
		`"Set-Cookie":["sid=abcdef123456; Path=/"],"status":2`: `"Set-Cookie":["•••"],"status":2`,
		`Authorization: Digest username=x, response=abcdef`:    `Authorization: •••`,
		`Authorization: Bearer abcdefghijkl`:                   `Authorization: Bearer •••`,
		`GET /x?email=somchai%40agency.example`:                `GET /x?email=s•••%40agency.example`,
		`card_1101700230708 x`:                                 `card_•••••••••0708 x`,
		`status 200 1101700230708`:                             `status 200 •••••••••0708`,
		`เลข ๑๑๐๑๗๐๐๒๓๐๗๐๘ ครับ`:                               `เลข •••••••••๐๗๐๘ ครับ`,
		`order 11017002307081 of 91101700230708`:               `order 11017002307081 of 91101700230708`, // longer numbers are something else
		`-----BEGIN RSA PRIVATE KEY----- MIIEabc`:              `-----BEGIN RSA PRIVATE KEY-----•••`,
		strings.Repeat("MIIEpAIBAAKCAQEA", 4):                  `•••`,
		`path=/api/cases/123 status=200 ms=12 key 7 of 9`:      `path=/api/cases/123 status=200 ms=12 key 7 of 9`,
	} {
		if got := m(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

// A long line is cut; half a secret at the cut is not shown.
func TestLongLine(t *testing.T) {
	s := kubetest.System(t)
	at := "2026-12-23T01:00:00Z "
	// so many hidden words that what stands at the end of the piece moves into sight
	full := strings.Repeat("password="+kubetest.Secret+" ", 900)
	for shift := range 40 {
		s.Do(func() { s.Logs["cm-api-7f6b5c9d48-x2x4z/api"] = at + strings.Repeat("x", shift) + " " + full + "\n" })
		p, err := client(t, s).Logs(t.Context(), kube.LogQuery{Pod: "cm-api-7f6b5c9d48-x2x4z"})
		ok(t, err)
		if x := p.Lines[0].Text; strings.Contains(x, kubetest.Secret[:4]) || !strings.HasSuffix(x, "…") {
			t.Fatalf("%d: …%s", shift, x[len(x)-60:])
		}
	}
}

// More than is read at once: the newest lines are the ones that count.
func TestHugeLog(t *testing.T) {
	s := kubetest.System(t)
	var b strings.Builder
	for i := range 2500 {
		fmt.Fprintf(&b, "2026-12-23T01:%02d:%02dZ %d %s\n", i/60, i%60, i, strings.Repeat("y", 14_000))
	}
	s.Do(func() { s.Logs["cm-api-7f6b5c9d48-x2x4z/api"] = b.String() })
	p, err := client(t, s).Logs(t.Context(), kube.LogQuery{Pod: "cm-api-7f6b5c9d48-x2x4z", Lines: 2000})
	ok(t, err)
	if n := len(p.Lines); n < 200 || !strings.HasPrefix(p.Lines[n-1].Text, "2499 ") || !p.Cut {
		t.Fatalf("%d lines, the last %.20s, cut %t", n, p.Lines[n-1].Text, p.Cut)
	}
}

// What was not looked through is told.
func TestSearchedInPart(t *testing.T) {
	s := kubetest.System(t)
	set := func(n int) {
		s.Do(func() {
			s.Logs["cm-api-7f6b5c9d48-x2x4z/api"] = "2026-12-23T01:00:00Z needle\n" + strings.Repeat("2026-12-23T01:00:01Z hay\n", n)
		})
	}
	for n, cut := range map[int]bool{100: false, 25_000: true} {
		set(n)
		p, err := client(t, s).Logs(t.Context(), kube.LogQuery{Pod: "cm-api-7f6b5c9d48-x2x4z", Search: "needle"})
		ok(t, err)
		if p.Cut != cut || len(p.Lines) == 1 == cut {
			t.Fatalf("%d lines: cut %t, found %d", n, p.Cut, len(p.Lines))
		}
	}
}

// The cluster hands a cause on to every later version; it counts once.
func TestCauses(t *testing.T) {
	l := kubetest.LiveSystem()
	s := kubetest.New(t)
	s.Lists = map[string][]kubetest.M{}
	c := client(t, s)
	sync := func() { // what the live cluster has now, for the client of these tests
		l.Step()
		s.Do(func() {
			for _, p := range []string{kubetest.Deployments, kubetest.ReplicaSets, kubetest.Pods, kubetest.Stateful, kubetest.Scalers} {
				b, _ := json.Marshal(l.All(p))
				var xs []kubetest.M
				_ = json.Unmarshal(b, &xs)
				s.Lists[p] = xs
			}
		})
	}
	note := func(cause string) {
		l.Get(kubetest.Deployments, "cm-web")["metadata"].(kubetest.M)["annotations"].(kubetest.M)["kubernetes.io/change-cause"] = cause
	}
	told := func() (out []string) {
		sync()
		rs, err := c.Revisions(t.Context(), "cm-web")
		ok(t, err)
		for _, r := range rs {
			out = append(out, fmt.Sprintf("%d %s %s", r.No, r.Images[0].Tag[:5], r.Cause))
		}
		w, _, err := c.Workload(t.Context(), kube.Deployment, "cm-web")
		ok(t, err)
		if !strings.HasSuffix(out[0], " "+w.Cause) {
			t.Fatalf("the workload says %q, its version %q", w.Cause, out[0])
		}
		return out
	}
	sync()
	l.SetImage("cm-web", kubetest.WebImages[0])
	note("Back to revision 1 by Ann: it is slow")
	sync()
	l.SetImage("cm-web", "docker.io/base/case-web:next1")
	if got := told(); !slices.Equal(got, []string{"4 next1 ", "3 v1.20 Back to revision 1 by Ann: it is slow", "2 v1.20 "}) {
		t.Fatalf("%q", got)
	}
	// also when the version it was about has another cause by now
	l.SetImage("cm-web", kubetest.WebImages[0])
	note("Back to revision 3 by Bob: again")
	if got := told(); !slices.Equal(got, []string{"5 v1.20 Back to revision 3 by Bob: again", "4 next1 ", "2 v1.20 "}) {
		t.Fatalf("%q", got)
	}
	// the manifest applied by the pipeline makes a version that never ran
	l.SetImage("cm-web", "cm-web:placeholder")
	sync()
	l.SetImage("cm-web", "docker.io/base/case-web:next2")
	if got := told(); len(got) != 4 || got[0] != "7 next2 " || got[1] != "5 v1.20 Back to revision 3 by Bob: again" {
		t.Fatalf("%q", got)
	}
}

// A copy that is ending is no trouble any more.
func TestEndingIsNoProblem(t *testing.T) {
	s := kubetest.System(t)
	c, p := client(t, s), s.Get(kubetest.Pods, "cm-api-7f6b5c9d48-x2x4z")
	kubetest.Fell(p, 9, now.Add(-time.Minute))
	n := func() int {
		w, _, err := c.Workload(t.Context(), kube.Deployment, "cm-api")
		ok(t, err)
		return len(w.Problems)
	}
	if n() != 1 {
		t.Fatal("not seen")
	}
	p["metadata"].(kubetest.M)["deletionTimestamp"] = "2026-12-23T02:00:00Z"
	if n() != 0 {
		t.Fatal("still told")
	}
}
