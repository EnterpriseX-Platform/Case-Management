// flow1 draws the flows of the modules that build1.py writes. It takes case
// types described as stages and answers with what the stages designer of the
// product makes of them, so a module and a case type built on the screens are
// the same thing. Run by build1.py, not a part of the server.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func main() {
	var in []struct {
		Key       string
		Name      string
		Lifecycle *store.Lifecycle
	}
	if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
		log.Fatal(err)
	}
	out := map[string]any{}
	for _, t := range in {
		xml, m, binds, err := app.GenerateBPMN(t.Key, t.Name, t.Lifecycle)
		if err != nil {
			log.Fatalf("%s: %v", t.Key, err)
		}
		out[t.Key] = map[string]any{"bpmn": xml, "stages": m.Stages, "bindings": binds}
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		log.Fatal(err)
	}
}
