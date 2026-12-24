package app

import (
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/connect"
)

// SetDriver puts a system of a test in the place of all of one kind.
func SetDriver(s *Service, kind string, d connect.Driver) {
	s.sources.driver(kind) // the others stay as they are
	s.sources.mu.Lock()
	defer s.sources.mu.Unlock()
	s.sources.drivers[kind] = d
}

// SumForTest is what an approval of one operation would hold for.
func SumForTest(c *store.AppContent, src *Source, name string) string {
	t, o := opOf(c, name)
	return opSum(c, src, t, o, marksOf(src, t))
}

// AsSystem is another system that works in one app, AsVisitor somebody
// without an account.
func AsSystem(id, app string, roles ...string) Actor { return Actor{ID: id, Roles: roles, only: app} }

func AsVisitor(id string, roles ...string) Actor { return Actor{ID: id, Roles: roles, web: true} }

// CheckAppContent is what saving an app refuses.
func CheckAppContent(c *store.AppContent) error { return cleanContent(c) }
