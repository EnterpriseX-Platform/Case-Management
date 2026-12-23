package app

import (
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// checkMessages looks at what a version says to people: the reasons for
// sending work back, and who is told what.
func checkMessages(m *CaseModel, p *bpmn.Process) error {
	if len(m.Reasons) > 30 {
		return invalid("at most 30 reasons for sending back")
	}
	for _, r := range m.Reasons {
		if strings.TrimSpace(r) == "" || len([]rune(r)) > 300 {
			return invalid("a reason for sending back needs 1 to 300 letters")
		}
	}
	if len(m.Notices) > 60 {
		return invalid("at most 60 messages")
	}
	fields, seen := map[string]store.DataField{}, map[string]bool{}
	for _, f := range m.Data {
		fields[f.Key] = f
	}
	for i, n := range m.Notices {
		name := firstNonEmpty(n.Subject.String(), n.Key)
		bad := func(format string, a ...any) error {
			return invalid("message %d (%s): "+format, append([]any{i + 1, name}, a...)...)
		}
		if !keyPattern.MatchString(n.Key) || seen[n.Key] {
			return bad("needs a key of its own")
		}
		seen[n.Key] = true
		if strings.TrimSpace(n.Subject.String()) == "" {
			return bad("say what it is about")
		}
		if len(n.Subject.Th)+len(n.Subject.En) > 2_000 || len(n.Body.Th)+len(n.Body.En) > 24_000 {
			return bad("the text is too long")
		}
		switch n.When {
		case "done", "yes", "no", "back":
			if p != nil && p.Nodes[n.Step] == nil {
				return bad("its step is not in the flow any more: choose another one")
			}
			if p != nil && (n.When == "yes" || n.When == "no") && decisionField(p, n.Step) == "" {
				return bad("nothing is decided in this step")
			}
		case "stage":
			if !slices.ContainsFunc(m.Stages, func(x store.Stage) bool { return x.Key == n.Stage }) {
				return bad("its stage is not there any more: choose another one")
			}
		case "closed":
		default:
			return bad("choose when it is sent")
		}
		if len(n.To) == 0 || len(n.To) > 20 {
			return bad("choose who is told")
		}
		for _, t := range n.To {
			f, known := fields[t.Value]
			switch {
			case t.Kind == "requester":
			case t.Value == "":
				return bad("choose who is told")
			case t.Kind == "role", t.Kind == "org":
			case t.Kind == "step" && (p == nil || p.Nodes[t.Value] != nil):
			case t.Kind == "field" && (len(m.Data) == 0 || known && (f.Type == "user" || f.Type == "org")):
			default:
				return bad("%q names nobody", t.Value)
			}
		}
		if len(m.Data) == 0 {
			continue // the fields are those of the forms
		}
		for _, k := range letterKeys(strings.Join([]string{n.Subject.Th, n.Subject.En, n.Body.Th, n.Body.En}, "\n")) {
			if _, ok := fields[k]; !ok && !contains(noticeOwn, k) {
				return bad("the case has no field %q", k)
			}
		}
	}
	return nil
}
