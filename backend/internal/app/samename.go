package app

import (
	"context"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// Telling people of the same name apart. Where people are chosen a name is all
// one sees, so those who share it get a word beside it: the organisation they
// belong to, and the address they sign in with when that does not settle it.

// SameNames gives that word by account, only for people whose name another
// active person has too.
func (s *Service) SameNames(ctx context.Context, us []*store.UserProfile) map[string]string {
	same := map[string][]*store.UserProfile{}
	for _, u := range us {
		if n := strings.ToLower(strings.Join(strings.Fields(u.Name), " ")); n != "" && u.Active {
			same[n] = append(same[n], u)
		}
	}
	out := map[string]string{}
	var orgs map[string]string
	for _, l := range same {
		if len(l) < 2 {
			continue
		}
		if orgs == nil {
			orgs = map[string]string{}
			if list, err := s.S.ListOrgs(ctx); err == nil {
				for _, o := range list {
					orgs[o.Code] = o.Name
				}
			}
		}
		n := map[string]int{}
		for _, u := range l {
			n[u.Organization]++
		}
		for _, u := range l {
			org := orgs[u.Organization]
			if org == "" {
				org = u.Organization
			}
			if org != "" && n[u.Organization] == 1 {
				out[u.ID] = org
				continue
			}
			who := u.ID
			if !strings.Contains(who, "@") && u.Email != "" {
				who = u.Email
			}
			out[u.ID] = strings.TrimPrefix(org+", "+who, ", ")
		}
	}
	return out
}
