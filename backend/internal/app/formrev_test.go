package app

import (
	"context"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestFormOfKeepsRevision(t *testing.T) {
	ctx := context.Background()
	s := &Service{S: store.NewMemory()}
	put := func(key, name string, v int) {
		if err := s.S.PutForm(ctx, &store.Form{ID: key, Key: key, Name: name, Version: v, Schema: map[string]any{}}); err != nil {
			t.Fatal(err)
		}
	}
	put("f", "new", 2)
	put("f@1", "old", 1)
	if err := s.S.PutVersion(ctx, &store.Version{ID: "v1", ProcessKey: "p", No: 1, Status: store.Published, FormRevs: map[string]int{"f": 1}}); err != nil {
		t.Fatal(err)
	}
	living, err := s.S.GetForm(ctx, "f")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // reading must not change what is stored
		f, err := s.FormOf(ctx, "v1", "f")
		if err != nil || f.Name != "old" || f.Key != "f" || f.ID != living.ID {
			t.Fatalf("%+v %v", f, err)
		}
	}
	if f, err := s.FormOf(ctx, "v2", "f"); err != nil || f.Name != "new" {
		t.Fatalf("%+v %v", f, err)
	}
	fs, err := s.Forms(ctx)
	if err != nil || len(fs) != 1 || fs[0].Key != "f" {
		t.Fatalf("%v %v", fs, err)
	}
}
