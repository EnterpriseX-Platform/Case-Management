package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
)

// The files of a request stay as they were handed in while others decide; the
// person may change them again once it was sent back.
func TestFilesOfARequestUnderDecision(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}, "bob": {"officer"}})
	bob := app.Actor{ID: "bob", Roles: []string{"officer"}}
	k.form("ask", `[{"key":"goal","label":"Goal","type":"text"}]`)
	k.form("say", `[{"key":"comment","label":"Comment","type":"text"}]`)
	k.publish("ask", flow(`<userTask id="t" name="Ask" cm:assignee="${initiator}" cm:form="ask"/>`, `<userTask id="o" name="Officer" cm:role="officer" cm:form="say" cm:outcome="o_ok" cm:sendBack="t"/>`), nil)
	c := k.start(annClerk, "ask", nil)
	f, err := k.s.UploadFile(k.ctx, annClerk, c.ID, "plan.txt", []byte("one"))
	k.ok(err)
	other, err := k.s.UploadFile(k.ctx, annClerk, c.ID, "spare.txt", []byte("two"))
	k.ok(err)
	may := func(by app.Actor) app.FileRight {
		t.Helper()
		fs, err := k.s.CaseFiles(k.ctx, by, c.ID, false)
		k.ok(err)
		m, err := k.s.FileRights(k.ctx, by, c.ID, fs)
		k.ok(err)
		return m[f.ID]
	}
	if x := may(annClerk); !x.Version || !x.Delete {
		t.Fatalf("while she fills it in: %+v", x)
	}
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"goal": "A road"}))
	if x := may(annClerk); x.Version || x.Delete {
		t.Fatalf("offered while the officer decides: %+v", x)
	}
	if err := k.s.DeleteFile(k.ctx, annClerk, f.ID, "wrong"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("deleted under the eyes of the officer: %v", err)
	}
	if _, err := k.s.UploadVersion(k.ctx, annClerk, f.ID, "plan.txt", []byte("three")); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("replaced under the eyes of the officer: %v", err)
	}
	if _, err := k.s.UploadFile(k.ctx, annClerk, c.ID, "more.txt", []byte("more")); err != nil {
		t.Fatalf("a further file is still welcome: %v", err)
	}
	if x := may(bob); !x.Version || x.Delete {
		t.Fatalf("the officer: %+v", x)
	}
	w := k.work(c.ID, "o")[0]
	_, err = k.s.SendBack(k.ctx, bob, w.ID, "t", "wrong plan")
	k.ok(err)
	if x := may(annClerk); !x.Version || !x.Delete {
		t.Fatalf("after it was sent back: %+v", x)
	}
	k.ok(k.s.DeleteFile(k.ctx, annClerk, other.ID, "wrong"))
	_, err = k.s.UploadVersion(k.ctx, annClerk, f.ID, "plan.txt", []byte("three"))
	k.ok(err)
}
