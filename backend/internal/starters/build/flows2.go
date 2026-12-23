//go:build ignore

// Draws the flows of the modules build2.py wrote: the drawing, the stages and
// the steps' forms and roles come from the platform's own GenerateBPMN, so
// they are what the stage editor would have made.
package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func read(name string, v any) {
	raw, err := os.ReadFile(name)
	if err == nil {
		err = json.Unmarshal(raw, v)
	}
	if err != nil {
		log.Fatalf("%s: %v", name, err)
	}
}

func write(name string, raw []byte) {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(name, raw, 0o644); err != nil {
		log.Fatal(err)
	}
}

// over is x with what extra says in its place, kept as plain JSON so that only
// what is said is written.
func over(x, extra any) map[string]any {
	out := map[string]any{}
	for _, v := range []any{x, extra} {
		raw, err := json.Marshal(v)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			log.Fatal(err)
		}
	}
	delete(out, "versionId")
	return out
}

func pretty(v any) []byte {
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	return append(raw, '\n')
}

func main() {
	for _, mod := range os.Args[1:] {
		dir := filepath.Join("internal/starters", mod)
		var man struct {
			Processes []struct{ Key, Name, BPMN, Bindings, Model string }
		}
		read(filepath.Join(dir, "manifest.json"), &man)
		for _, p := range man.Processes {
			raw := map[string]any{}
			read(filepath.Join(dir, p.Model), &raw)
			var model store.CaseModel
			read(filepath.Join(dir, p.Model), &model)
			xml, drawn, binds, err := app.GenerateBPMN(p.Key, p.Name, model.Lifecycle)
			if err != nil {
				log.Fatalf("%s: %v", p.Key, err)
			}
			write(filepath.Join(dir, p.BPMN), []byte(xml))
			raw["stages"] = drawn.Stages
			write(filepath.Join(dir, p.Model), pretty(raw))
			var extras []map[string]any
			read(filepath.Join(dir, p.Bindings), &extras)
			out := []map[string]any{}
			for _, b := range binds {
				var extra any = map[string]any{}
				for i, x := range extras {
					if x["nodeId"] == b.NodeID {
						extra = x
						extras = append(extras[:i], extras[i+1:]...)
						break
					}
				}
				out = append(out, over(b, extra))
			}
			if len(extras) > 0 {
				log.Fatalf("%s: there is no step %v", p.Key, extras[0]["nodeId"])
			}
			write(filepath.Join(dir, p.Bindings), pretty(out))
		}
	}
}
