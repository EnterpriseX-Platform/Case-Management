package app

import "github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"

// validTone: a colour of a stage or a choice is a number from 1 to 8; what it
// looks like, in light and dark, is up to the pages.
func validTone(c string) bool { return c == "" || len(c) == 1 && c[0] >= '1' && c[0] <= '8' }

// publicStage is the name of a stage for who applied: the one written for them
// or the one of the office.
func publicStage(st *store.Stage, name string) (th, en string) {
	if st == nil {
		return name, ""
	}
	x := st.PublicName
	if x == (store.Text{}) {
		return name, st.NameEn
	}
	return firstNonEmpty(x.Th, x.En, name), x.En
}
