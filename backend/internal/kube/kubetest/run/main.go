// Command run is a cluster to look at on a laptop: the platform page shows
// pods that come and go without k3s being there. For development only; it
// listens on this machine and knows no secrets.
//
//	go run ./internal/kube/kubetest/run -dir /tmp/fake &
//	KUBE_WATCH=on KUBE_ACTIONS=on KUBE_NAMESPACE=cm KUBE_API=https://127.0.0.1:16443 \
//	  KUBE_TOKEN_FILE=/tmp/fake/token KUBE_CA_FILE=/tmp/fake/ca.crt go run ./cmd/server
//
// The second address changes it: /set?image=cm-web=docker.io/base/case-web:x,
// /set?bad=x=pull (or oom, never), /set?delay=2s, /set?hang=1, /asked.
package main

import (
	"encoding/pem"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/kube/kubetest"
)

func main() {
	addr, control := flag.String("addr", "127.0.0.1:16443", "address of the API"), flag.String("control", "127.0.0.1:16444", "address to change it")
	dir, rights := flag.String("dir", "", "folder for the token and the certificate"), flag.String("rights", "", "manifest with the rights (runtime-access.yaml); empty: everything is allowed")
	parts, dead := flag.String("parts", "read,act,nodes", "parts of the manifest that were applied"), flag.Int("deadline", 600, "seconds until a new version counts as stuck")
	flag.Parse()
	l := kubetest.LiveSystem()
	if *rights != "" {
		b, err := os.ReadFile(*rights)
		fatal(err)
		l.Rules = kubetest.Rights(string(b), strings.Split(*parts, ",")...)
	}
	for _, d := range l.All(kubetest.Deployments) {
		d["spec"].(kubetest.M)["progressDeadlineSeconds"] = *dead
	}
	s := httptest.NewUnstartedServer(l)
	ln, err := net.Listen("tcp", *addr)
	fatal(err)
	s.Listener = ln
	s.EnableHTTP2 = true
	s.StartTLS()
	fatal(os.WriteFile(filepath.Join(*dir, "token"), []byte(l.Token), 0o600))
	fatal(os.WriteFile(filepath.Join(*dir, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0o600))
	go l.Run(nil, 200*time.Millisecond)
	http.HandleFunc("/asked", func(w http.ResponseWriter, r *http.Request) {
		l.Do(func() {
			fmt.Fprintf(w, "peak %d\n%s\n", l.Peak, strings.Join(l.Asked, "\n"))
			l.Asked, l.Peak = nil, 0
		})
	})
	http.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		l.Do(func() {
			if n, img, ok := strings.Cut(q.Get("image"), "="); ok && l.Get(kubetest.Deployments, n) != nil {
				l.SetImage(n, img)
			}
			if part, how, ok := strings.Cut(q.Get("bad"), "="); ok {
				l.Bad[part] = how
			}
			if q.Has("delay") {
				l.Delay, _ = time.ParseDuration(q.Get("delay"))
			}
			if q.Has("hang") {
				l.Hang = q.Get("hang") == "1"
			}
			if n, text, ok := strings.Cut(q.Get("say"), "="); ok { // cm-api/api=text
				d, c, _ := strings.Cut(n, "/")
				l.Say(l.PodOf(d), c, text)
			}
		})
	})
	log.Printf("API %s, control http://%s, files in %s", s.URL, *control, *dir)
	fatal(http.ListenAndServe(*control, nil))
}

func fatal(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
