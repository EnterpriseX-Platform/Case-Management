package main

import "testing"

func TestParseMode(t *testing.T) {
	for in, want := range map[string]string{
		"":                 "api,engine,integration,scheduler,notify",
		"all":              "api,engine,integration,scheduler,notify",
		"worker":           "engine,integration,scheduler,notify",
		"api":              "api",
		" engine, notify ": "engine,notify",
		"scheduler,api":    "api,scheduler",
	} {
		got, err := parseMode(in)
		if err != nil || keys(got) != want {
			t.Errorf("parseMode(%q) = %q, %v; want %q", in, keys(got), err, want)
		}
	}
	if _, err := parseMode("engine,foo"); err == nil {
		t.Error("unknown service accepted")
	}
}

// With a database the API does not start until somebody chose a sign-in.
func TestSignInSet(t *testing.T) {
	for _, c := range []struct {
		db, auth, issuer string
		want             bool
	}{{"", "", "", true}, {"db", "", "", false}, {"db", "typo", "", false}, {"db", "local", "", true}, {"db", "dev", "", true}, {"db", "", "https://sso", true}} {
		t.Setenv("DATABASE_URL", c.db)
		t.Setenv("AUTH", c.auth)
		t.Setenv("OIDC_ISSUER", c.issuer)
		if signInSet() != c.want {
			t.Errorf("%+v", c)
		}
	}
}
