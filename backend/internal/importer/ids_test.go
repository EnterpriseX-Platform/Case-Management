package importer_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/migrations"
)

func newStore(t *testing.T) store.Store {
	t.Helper()
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		return store.NewMemory()
	}
	ctx := context.Background()
	pg, err := store.NewPostgres(ctx, url, "t-"+id.New())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx, migrations.All()...); err != nil {
		t.Fatal(err)
	}
	return pg
}

// A pack holds names. Ids in it, good ones and bad ones, count for nothing,
// and what is there keeps its id when the pack comes again.
func TestIdsOfPacks(t *testing.T) {
	ctx, st := context.Background(), newStore(t)
	s := app.New(st, nil, []byte("x"))
	by := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, app.RoleDesigner}}
	foreign, made := id.New(), id.New()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, text := range map[string]string{
		"manifest.json": `{"name":"Leave","app":"app.json","processes":[{"id":"FOREIGN","key":"leave","name":"Leave","bpmn":"flow.bpmn"}],
			"forms":["forms/*.json"],"screens":["screens/*.json"],"dashboards":["dashboards/*.json"],"reports":["reports/*.json"]}`,
		"flow.bpmn":               `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p"><startEvent id="s"/><userTask id="t" cm:role="clerk"/><endEvent id="e"/><sequenceFlow id="1" sourceRef="s" targetRef="t"/><sequenceFlow id="2" sourceRef="t" targetRef="e"/></process></definitions>`,
		"forms/request.json":      `{"id":"FOREIGN","key":"leave-request","name":"Request","schema":{"fields":[]}}`,
		"forms/note.json":         `{"id":"x@2","key":"leave-note","name":"Note","schema":{"fields":[]}}`,
		"screens/front.json":      `{"id":"FOREIGN","key":"leave-front","name":"Front","kind":"page","layout":{"rows":[]}}`,
		"dashboards/figures.json": `{"uid":"FOREIGN","name":"Figures","widgets":[]}`, // named by its file
		"dashboards/made.json":    `{"id":"MADE","uid":"FOREIGN","name":"Made here","widgets":[]}`,
		"reports/monthly.json":    `{"id":"leave-monthly","uid":"x@2","name":"Monthly","columns":["number"]}`,
		"app.json":                `{"id":"FOREIGN","key":"leave-app","content":{"id":"FOREIGN","name":{"en":"Leave"},"parts":[{"process":"leave"}]}}`,
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(strings.NewReplacer("FOREIGN", foreign, "MADE", made).Replace(text))); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	bring := func() map[string]map[string]string {
		t.Helper()
		b, err := importer.Parse("leave.cmpack", buf.Bytes(), importer.Options{})
		if err != nil {
			t.Fatal(err)
		}
		job, err := importer.Commit(ctx, s, by, b, "leave.cmpack")
		if err != nil {
			t.Fatal(err)
		}
		ids, _ := job.Summary["ids"].(map[string]map[string]string)
		return ids
	}
	first := bring()
	for word, keys := range map[string][]string{"process": {"leave"}, "form": {"leave-request", "leave-note"}, "screen": {"leave-front"},
		"dashboard": {"figures"}, "report": {"leave-monthly"}, "app": {"leave-app"}} {
		for _, k := range keys {
			if x := first[word][k]; !id.Valid(x) || x == foreign {
				t.Errorf("%s %s has the id %q", word, k, x)
			}
		}
	}
	if first["dashboard"][made] != made {
		t.Errorf("a dashboard named by an id has another one: %v", first["dashboard"])
	}
	for _, kind := range []string{store.KindProcess, store.KindForm, store.KindScreen, store.KindDashboard, store.KindReport, store.KindApp} {
		if x, err := st.Ident(ctx, kind, foreign); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s took the id of the pack: %+v %v", kind, x, err)
		}
	}
	if f, err := st.GetForm(ctx, "leave-request"); err != nil || f.ID != first["form"]["leave-request"] {
		t.Errorf("%+v %v", f, err)
	}
	if again := bring(); !reflect.DeepEqual(again, first) {
		t.Errorf("imported again:\n%v\nwas\n%v", again, first)
	}
}
