package store

import (
	"reflect"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// While a release is rolled out two versions of the server work on the same
// cases, work, timers and calls. The older one reads a record into what it
// knows of it, and wrote that back: what the newer one had noted was gone. So a
// record is not replaced: the fields this server knows are, and the others stay
// as they are in the database. No page shows them, for they are never read.
//
// What a token of a flow or an entry of a list holds is saved as a whole.
var (
	caseFields     = fieldsOf(reflect.TypeFor[Case]())
	instanceFields = fieldsOf(reflect.TypeFor[engine.Instance]())
	workFields     = fieldsOf(reflect.TypeFor[Work]())
	timerFields    = fieldsOf(reflect.TypeFor[engine.Timer]())
	jobFields      = fieldsOf(reflect.TypeFor[JobRec]())

	// what is left of a piece of work when its case is destroyed
	workRemains = slices.DeleteFunc(slices.Clone(workFields), func(k string) bool {
		return k == "draft" || k == "draftAt" || k == "input" || k == "caseTitle"
	})
)

// fieldsOf are the names the fields of a record have in JSON.
func fieldsOf(t reflect.Type) []string {
	var out []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case name == "-" || !f.IsExported():
		case f.Anonymous && name == "":
			out = append(out, fieldsOf(f.Type)...)
		case name == "":
			out = append(out, f.Name)
		default:
			out = append(out, name)
		}
	}
	return out
}
