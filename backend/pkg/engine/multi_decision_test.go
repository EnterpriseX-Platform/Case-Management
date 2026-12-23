package engine

import (
	"context"
	"testing"
)

// The choice after an approval that is asked once per row looks at a field of
// the case: yes when every row was approved.
func TestDecisionOverRows(t *testing.T) {
	p := proc(t, `<startEvent id="s"/><userTask id="sign"><multiInstanceLoopCharacteristics cm:collection="items" cm:elementVariable="item"/></userTask>
	<exclusiveGateway id="sign_ok" default="sign_ok_no"/><userTask id="done"/><userTask id="back"/><endEvent id="e"/>`+
		flow("f1", "s", "sign")+flow("f2", "sign", "sign_ok")+cflow("sign_ok_yes", "sign_ok", "done", "${sign_approved == true}")+flow("sign_ok_no", "sign_ok", "back")+flow("f3", "done", "e")+flow("f4", "back", "e"))
	for _, c := range []struct {
		second any
		want   string
	}{{true, "done"}, {false, "back"}, {nil, "back"}} {
		e, ctx := eng(), context.Background()
		in, _, err := e.Start(ctx, p, "i", "v", "", map[string]any{"items": []any{map[string]any{"n": "a"}, map[string]any{"n": "b"}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, ok := range []any{true, c.second} {
			var tok string
			for _, x := range in.Tokens {
				if x.MIInner {
					tok = x.ID
					break
				}
			}
			out := map[string]any{}
			if ok != nil {
				out["sign_approved"] = ok
			}
			if _, err := e.CompleteTask(ctx, p, in, tok, "u", out); err != nil {
				t.Fatal(err)
			}
		}
		if waiting(in, c.want) == nil {
			t.Fatalf("second answer %v: want %s, vars %v, tokens %+v", c.second, c.want, in.Vars, in.Tokens[0])
		}
	}
}
