package app

// Secrets of connectors, webhooks, data sources and inbound calls are named
// in the settings and set in the environment of the server. The name says
// whose they are: the home organisation reads CM_SECRET_<NAME>, any other
// one CM_SECRET_<ORGANISATION>__<NAME>. An administrator types the name, so
// nothing they type may lead to the secret of somebody else: a name with two
// underscores beside each other is nobody's.

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func secretName(x string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(strings.TrimSpace(x)))
}

// secretEnv is the variable a secret of this organisation stands in; "" for
// a name that cannot be used.
func (s *Service) secretEnv(ctx context.Context, name string) string {
	n, org := secretName(name), s.tenantOf(ctx)
	if n == "" || strings.Contains(n, "__") || org != "" && strings.HasPrefix(n, "_") {
		return ""
	}
	if org == "" {
		return "CM_SECRET_" + n
	}
	return "CM_SECRET_" + secretName(org) + "__" + n
}

// SecretValue is a named secret of the organisation; "" when it is not set.
func (s *Service) SecretValue(ctx context.Context, name string) string {
	if v := s.secretEnv(ctx, name); v != "" {
		return os.Getenv(v)
	}
	return ""
}

// AllowedHost is allowedHost for the steps that name an address themselves.
func AllowedHost(host string) error { return allowedHost(host) }

// allowedHost checks where the server may connect to on behalf of settings.
func allowedHost(host string) error {
	if allow := os.Getenv("CM_CONNECTOR_ALLOW"); allow != "" && !hostAllowed(host, allow) {
		return fmt.Errorf("host %s is not in CM_CONNECTOR_ALLOW", host)
	}
	return nil
}

// SecretProblems says which organisations name secrets nobody set, for the
// log at the start: every organisation used to read CM_SECRET_<NAME>.
func (s *Service) SecretProblems(ctx context.Context) []string {
	var out []string
	for _, k := range s.TenantKeys(ctx) {
		ctx, missing := store.WithTenant(ctx, k), []string{}
		note := func(name, where string) {
			if name == "" || s.SecretValue(ctx, name) != "" {
				return
			}
			x := fmt.Sprintf("%s of %s", firstNonEmpty(s.secretEnv(ctx, name), "the name "+name+" cannot be used:"), where)
			if !slices.Contains(missing, x) {
				missing = append(missing, x)
			}
		}
		hooks, _ := s.S.ListWebhooks(ctx)
		for _, h := range hooks {
			if h.Active {
				note(h.Secret, "webhook "+h.Name)
			}
		}
		for _, x := range s.observability(ctx).Sources {
			note(x.Secret, "data source "+x.Name)
		}
		for _, c := range s.connectorsInUse(ctx) {
			said := slices.Concat([]string{c.URL}, mapValues(c.Headers), mapValues(c.Body), mapValues(c.Query))
			if c.Auth != nil {
				note(c.Auth.Secret, "connector "+c.Name)
				said = append(said, c.Auth.User)
			}
			for _, t := range said {
				for _, m := range tmpl.FindAllStringSubmatch(t, -1) {
					if n, ok := strings.CutPrefix(strings.TrimSpace(m[1]), "secret:"); ok {
						note(n, "connector "+c.Name)
					}
				}
			}
		}
		if len(missing) > 0 {
			slices.Sort(missing)
			out = append(out, fmt.Sprintf("organisation %s names secrets that are not set: %s", k, strings.Join(missing, "; ")))
		}
	}
	return out
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// connectorsInUse are the connectors of the versions that work now.
func (s *Service) connectorsInUse(ctx context.Context) []store.Connector {
	var out []store.Connector
	ps, _ := s.S.ListProcesses(ctx)
	for _, p := range ps {
		vs, _ := s.S.ListVersions(ctx, p.Key)
		for _, v := range vs {
			if v.Model != nil && (v.Status == store.Published || v.Status == store.Deprecated) {
				out = append(out, v.Model.Connectors...)
			}
		}
	}
	return out
}
