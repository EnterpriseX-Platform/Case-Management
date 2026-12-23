package store

// PartPick chooses the version a new case of a part runs on: the first rule
// that fits, else the version of the part.
type PartPick struct {
	On     bool       `json:"on"`
	Kind   string     `json:"kind,omitempty"`   // the question about the type of request
	Amount string     `json:"amount,omitempty"` // and the one about the amount
	Rules  []PickRule `json:"rules"`
}

// PickRule fits when everything it says fits; what is empty is not looked at.
type PickRule struct {
	Value     string   `json:"value,omitempty"`
	Year      int      `json:"year,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	VersionID string   `json:"versionId"`
	VersionNo int      `json:"versionNo,omitempty"`
}

// Each is the part once for every version its cases can run on, its own first.
func (p AppPart) Each() []AppPart {
	out := []AppPart{p}
	if p.Pick == nil || !p.Pick.On {
		return out
	}
	seen := map[string]bool{p.VersionID: true}
	for _, r := range p.Pick.Rules {
		if !seen[r.VersionID] {
			seen[r.VersionID] = true
			x := p
			x.VersionID, x.VersionNo = r.VersionID, r.VersionNo
			out = append(out, x)
		}
	}
	return out
}

// Uses reports whether new cases can run on a version.
func (p AppPart) Uses(versionID string) bool {
	for _, x := range p.Each() {
		if x.VersionID == versionID {
			return true
		}
	}
	return false
}
