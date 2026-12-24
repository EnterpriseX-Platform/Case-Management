package pg

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

func tooLarge() error { return &connect.Fault{Kind: connect.Refused, Code: "too-large"} }

func otherShape(detail string) error {
	return &connect.Fault{Kind: connect.Broken, Code: "other-shape", Detail: detail}
}

// connectFault says why there is no connection.
func connectFault(ctx context.Context, err error) error {
	var (
		f  *connect.Fault
		pe *pgconn.PgError
	)
	switch {
	case errors.As(err, &f):
		return f
	case errors.As(err, &pe):
		return stateFault(pe, nil, "")
	case errors.Is(ctx.Err(), context.Canceled):
		return ctx.Err()
	case ctx.Err() != nil:
		return &connect.Fault{Kind: connect.Slow}
	// pgx shakes hands only with the first message: a bad certificate comes up there
	case !pgconn.Timeout(err) && (strings.Contains(inside(err), "tls error") || strings.Contains(inside(err), "tls: ")):
		return &connect.Fault{Kind: connect.Down, Code: "tls"}
	}
	return &connect.Fault{Kind: connect.Down, Code: "connect"}
}

// inside is the text of the attempt without the names of account and database.
func inside(err error) string {
	var c *pgconn.ConnectError
	if errors.As(err, &c) && c.Unwrap() != nil {
		return c.Unwrap().Error()
	}
	return ""
}

// fault turns whatever a statement ended with into a *connect.Fault. does is
// add, change or remove, "" while reading; t may be nil.
func fault(ctx context.Context, err error, t *table, does string) error {
	var (
		f   *connect.Fault
		pe  *pgconn.PgError
		big *pgproto3.ExceededMaxBodyLenErr
	)
	switch {
	case errors.As(err, &f):
		return f
	case errors.As(err, &pe):
		return stateFault(pe, t, does)
	case errors.As(err, &big):
		return tooLarge()
	case errors.Is(ctx.Err(), context.Canceled):
		return ctx.Err()
	case ctx.Err() != nil, pgconn.Timeout(err):
		return &connect.Fault{Kind: connect.Slow}
	}
	var own *mistake
	if errors.As(err, &own) {
		return own
	}
	return &connect.Fault{Kind: connect.Down}
}

// mistake is one of the program, not of the other side.
type mistake struct{ text string }

func (m *mistake) Error() string { return "pg: " + m.text }

// stateFault reads the SQLSTATE. Only names go into the detail: the words of
// the other side can hold values of people.
func stateFault(pe *pgconn.PgError, t *table, does string) *connect.Fault {
	f := &connect.Fault{Detail: pe.Code}
	if pe.ConstraintName != "" {
		f.Detail += " " + pe.ConstraintName
	} else if pe.ColumnName != "" {
		f.Detail += " " + pe.ColumnName
	}
	say := func(k connect.Kind, code string) *connect.Fault {
		f.Kind, f.Code = k, code
		return f
	}
	switch pe.Code {
	case "55P03":
		return say(connect.Busy, "locked")
	case "40001", "40P01":
		return say(connect.Busy, "")
	case "57014":
		return say(connect.Slow, "")
	case "3D000":
		return say(connect.Broken, "database")
	case "42501":
		return say(connect.Broken, "rights")
	case "25006":
		return say(connect.Broken, "read-only")
	case "42P01", "42703", "42704", "42804", "42883", "3F000":
		return say(connect.Broken, "other-shape")
	case "25P03":
		return say(connect.Down, "")
	}
	switch {
	case strings.HasPrefix(pe.Code, "28"):
		return say(connect.Broken, "sign-in")
	case strings.HasPrefix(pe.Code, "53"), strings.HasPrefix(pe.Code, "08"), strings.HasPrefix(pe.Code, "57P"):
		return say(connect.Down, "")
	case does == "": // a view that fails, or a type that is another one now
		return say(connect.Broken, "other-shape")
	}
	code := "not-allowed"
	switch pe.Code {
	case "23505":
		code = "unique"
	case "23503":
		if code = "not-there"; does == "remove" {
			return say(connect.Refused, "still-used")
		}
	case "23502":
		code = "needed"
	case "22001":
		code = "too-long"
	case "22003":
		code = "too-large-number"
	case "22P02", "22007", "22008", "22021", "22P05":
		code = "wrong-form"
	}
	if t != nil {
		names := []string{pe.ColumnName}
		if pe.ColumnName == "" && pe.ConstraintName != "" {
			names = nil
			i := slices.IndexFunc(t.t.Shape.Rules, func(r connect.ShapeRule) bool { return r.Name == pe.ConstraintName })
			if i >= 0 && (len(t.t.Shape.Rules[i].Columns) == 1 || code != "not-allowed") {
				names = t.t.Shape.Rules[i].Columns
			}
		}
		for i := range t.t.Columns {
			if c := &t.t.Columns[i]; len(c.At) == 1 && slices.Contains(names, c.At[0]) {
				f.Fields = append(f.Fields, connect.FieldFault{Column: c.Key, Code: code})
			}
		}
	}
	return say(connect.Refused, code)
}
