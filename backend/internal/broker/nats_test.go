package broker_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/broker"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/nats-io/nats.go"
)

const flow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p"><startEvent id="s"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="e"/></process></definitions>`

// Case events reach NATS subscribers through the outbox.
func TestEventsToNATS(t *testing.T) {
	url := os.Getenv("CM_TEST_NATS_URL")
	if url == "" {
		t.Skip("CM_TEST_NATS_URL not set")
	}
	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	got := make(chan string, 10)
	sub, _ := nc.Subscribe("acme.cm.>", func(m *nats.Msg) { got <- m.Subject })
	defer sub.Unsubscribe()

	b, err := broker.NewNATS(url, "acme", "test")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ctx := context.Background()
	s := app.New(store.NewMemory(), nil, []byte("x"))
	s.Broker = b
	des := app.Actor{ID: "d", Roles: []string{app.RoleDesigner, app.RoleApprover, app.RoleAdmin}}
	if _, err := s.CreateProcess(ctx, des, store.ProcessDef{Key: "p", Name: "P"}); err != nil {
		t.Fatal(err)
	}
	v, _, _ := s.CreateDraft(ctx, des, "p", flow, "", 0)
	s.Transition(ctx, des, v.ID, "submit")
	s.Transition(ctx, app.Actor{ID: "a", Roles: []string{app.RoleApprover}}, v.ID, "approve")
	if _, err := s.Transition(ctx, app.Actor{ID: "a", Roles: []string{app.RoleApprover}}, v.ID, "publish"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartCase(ctx, app.Actor{ID: "u"}, app.StartInput{ProcessKey: "p"}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RunOutbox(ctx, 10); err != nil || n < 2 {
		t.Fatalf("outbox: %d %v", n, err)
	}
	want := map[string]bool{"acme.cm.case.started": false, "acme.cm.case.completed": false}
	deadline := time.After(3 * time.Second)
	for !want["acme.cm.case.started"] || !want["acme.cm.case.completed"] {
		select {
		case s := <-got:
			want[s] = true
		case <-deadline:
			t.Fatalf("events received: %v", want)
		}
	}
}
