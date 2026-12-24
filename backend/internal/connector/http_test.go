package connector

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// A step that names an address itself keeps to the hosts that are allowed,
// also when the other side sends the call on.
func TestOnlyAllowedHosts(t *testing.T) {
	reached := 0
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached++; w.Write([]byte(`{"ok":true}`)) }))
	defer inside.Close()
	at, _ := url.Parse(inside.URL)
	other := "http://localhost:" + at.Port() // the same server under a name nobody allowed
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other, http.StatusTemporaryRedirect) }))
	defer outside.Close()
	h := New("", "")
	h.Allow = func(host string) error {
		if host == "127.0.0.1" {
			return nil
		}
		return errors.New("not allowed")
	}
	call := func(to string) error {
		_, err := h.Service(context.Background(), &bpmn.Node{Ext: map[string]string{"url": to}}, map[string]any{"a": 1})
		return err
	}
	if err := call(inside.URL); err != nil || reached != 1 {
		t.Fatal(err, reached)
	}
	if call(other) == nil || call(outside.URL) == nil || reached != 1 {
		t.Fatal("called a host nobody allowed")
	}
}
