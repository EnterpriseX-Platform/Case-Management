// Package rest reads and writes records of a REST API that speaks JSON.
package rest

import (
	"context"
	"errors"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

var errNotBuilt = errors.New("rest: this is not there yet")

// Driver implements connect.Driver.
type Driver struct{}

var _ connect.Driver = (*Driver)(nil)
var _ connect.Sampler = (*Driver)(nil)

// New gives a driver without connections; one is enough for the whole server.
func New() *Driver { return &Driver{} }

func (d *Driver) Test(ctx context.Context, l *connect.Link) connect.Report {
	return connect.Report{Step: "connect", Code: "connect", Notes: []connect.Note{}}
}

func (d *Driver) Objects(ctx context.Context, l *connect.Link, q string) ([]connect.Object, error) {
	return nil, connect.ErrCannot
}

func (d *Driver) Shape(ctx context.Context, l *connect.Link, object string) (*connect.Shape, error) {
	return nil, connect.ErrCannot
}

func (d *Driver) List(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Page, error) {
	return nil, errNotBuilt
}

func (d *Driver) Open(ctx context.Context, l *connect.Link, t *connect.Table, a *connect.Ask) (*connect.Row, error) {
	return nil, errNotBuilt
}

func (d *Driver) Write(ctx context.Context, l *connect.Link, t *connect.Table, w *connect.Change, sent func(proof []byte) error) (*connect.Row, error) {
	return nil, errNotBuilt
}

func (d *Driver) Settle(ctx context.Context, l *connect.Link, proof []byte) (connect.Fate, error) {
	return connect.CannotSay, nil
}

func (d *Driver) Forget(prefix string) {}

func (d *Driver) Close() {}

func (d *Driver) Sample(ctx context.Context, l *connect.Link, t *connect.Try) (*connect.Sample, error) {
	return nil, errNotBuilt
}
