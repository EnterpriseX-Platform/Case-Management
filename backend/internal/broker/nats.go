// Package broker publishes case events to a message broker so other
// systems can subscribe instead of being called one by one.
package broker

import (
	"context"
	"time"

	"github.com/nats-io/nats.go"
)

// NATS publishes events with JetStream when the server has it (stored,
// replayable), otherwise with core NATS. Subjects look like
// <prefix>.case.completed.
type NATS struct {
	nc     *nats.Conn
	js     nats.JetStreamContext
	prefix string
}

// NewNATS connects to url (e.g. nats://nats:4222). prefix is usually the
// tenant, so several organisations can share one broker.
func NewNATS(url, prefix, name string) (*NATS, error) {
	nc, err := nats.Connect(url, nats.Name(name), nats.MaxReconnects(-1), nats.ReconnectWait(2*time.Second))
	if err != nil {
		return nil, err
	}
	b := &NATS{nc: nc, prefix: prefix}
	if js, err := nc.JetStream(); err == nil {
		// a stream for this prefix, created once; ignore "already exists"
		_, _ = js.AddStream(&nats.StreamConfig{Name: streamName(prefix), Subjects: []string{prefix + ".>"}, MaxAge: 7 * 24 * time.Hour})
		if _, err := js.StreamInfo(streamName(prefix)); err == nil {
			b.js = js
		}
	}
	return b, nil
}

func streamName(prefix string) string {
	out := []rune{}
	for _, r := range "CM_" + prefix {
		if r == '.' || r == '*' || r == '>' || r == ' ' {
			r = '_'
		}
		out = append(out, r)
	}
	return string(out)
}

// Publish sends one event; subject comes from the outbox ("cm.case.completed").
func (b *NATS) Publish(ctx context.Context, subject string, payload []byte) error {
	subj := b.prefix + "." + subject
	if b.js != nil {
		_, err := b.js.Publish(subj, payload, nats.Context(ctx))
		return err
	}
	return b.nc.Publish(subj, payload)
}

func (b *NATS) Close() { b.nc.Drain() }
