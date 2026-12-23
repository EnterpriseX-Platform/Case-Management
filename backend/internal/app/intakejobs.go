package app

// What can be imported, the set-ups people keep for the next file, and the
// history of runs.

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
)

// ImportChoice is something a person may import into.
type ImportChoice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	App  string `json:"app,omitempty"`
	Kind string `json:"kind"`
}

// importLists say what a person may import; an area adds its own in init(),
// next to its entry in importKinds.
var importLists = []func(s *Service, ctx context.Context, by Actor) ([]ImportChoice, error){
	func(_ *Service, _ context.Context, by Actor) ([]ImportChoice, error) {
		if !isAdmin(by) {
			return nil, nil
		}
		return []ImportChoice{{Key: "orgs", Name: "Organisations", Kind: "orgs"}, {Key: "users", Name: "Users", Kind: "users"}}, nil
	},
}

func (s *Service) ImportChoices(ctx context.Context, by Actor) ([]ImportChoice, error) {
	out := []ImportChoice{}
	for _, list := range importLists {
		l, err := list(s, ctx, by)
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	return out, nil
}

// mayImport remembers the answer: opening a target reads a lot.
func (s *Service) mayImport(ctx context.Context, by Actor) (func(target string) bool, error) {
	cs, err := s.ImportChoices(ctx, by)
	if err != nil {
		return nil, err
	}
	return func(target string) bool {
		return slices.ContainsFunc(cs, func(c ImportChoice) bool { return c.Key == target })
	}, nil
}

func (s *Service) ImportJobs(ctx context.Context, by Actor) ([]*ImportJob, error) {
	may, err := s.mayImport(ctx, by)
	if err != nil {
		return nil, err
	}
	all, err := docs[ImportJob](ctx, s, "importjob", "")
	if err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(all, func(j *ImportJob) bool { return !may(j.Target) })
	slices.SortFunc(out, func(a, b *ImportJob) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// SaveImportJob keeps a set-up for everybody who may import there.
func (s *Service) SaveImportJob(ctx context.Context, by Actor, j ImportJob) (*ImportJob, error) {
	t, err := s.ImportTarget(ctx, by, j.Target)
	if err != nil {
		return nil, err
	}
	if j.Name = cut(strings.TrimSpace(j.Name), 100); j.Name == "" {
		return nil, invalid("give it a name")
	}
	if err := t.checkJob(&j); err != nil {
		return nil, err
	}
	if j.ID == "" {
		j.ID = id.New()
	} else {
		var was ImportJob
		if err := s.S.GetDoc(ctx, "importjob", j.ID, &was); err != nil {
			return nil, err
		}
		if was.Target != j.Target {
			return nil, invalid("this set-up is for something else")
		}
	}
	j.SavedBy, j.SavedAt = by.ID, s.Now()
	return &j, s.record(ctx, by, "import.job", "import", j.ID, map[string]any{"name": j.Name, "target": j.Target}, func(ctx context.Context) error { return s.S.PutDoc(ctx, "importjob", j.ID, j) })
}

func (s *Service) DeleteImportJob(ctx context.Context, by Actor, jobID string) error {
	var j ImportJob
	if err := s.S.GetDoc(ctx, "importjob", jobID, &j); err != nil {
		return err
	}
	if _, err := s.ImportTarget(ctx, by, j.Target); err != nil {
		return err
	}
	return s.record(ctx, by, "import.job.delete", "import", j.ID, map[string]any{"name": j.Name}, func(ctx context.Context) error { return s.S.DeleteDoc(ctx, "importjob", j.ID) })
}

// ImportRuns is the history, the last first.
func (s *Service) ImportRuns(ctx context.Context, by Actor) ([]*ImportRun, error) {
	may, err := s.mayImport(ctx, by)
	if err != nil {
		return nil, err
	}
	all, err := docs[ImportRun](ctx, s, "importrun", "")
	if err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(all, func(r *ImportRun) bool { return !may(r.Target) && !isAdmin(by) })
	slices.SortFunc(out, func(a, b *ImportRun) int { return cmp.Or(b.At.Compare(a.At), strings.Compare(a.ID, b.ID)) })
	out = out[:min(200, len(out))]
	for _, r := range out { // fetched by who ran it, or an administrator
		r.Refused = r.Refused && s.Now().Sub(r.At) < keepRefusedFor && (r.By == by.ID || isAdmin(by))
	}
	return out, nil
}

// pruneImports: refused rows hold personal data and go after a month, the
// history after a year. The audit trail keeps that it was done.
func (s *Service) pruneImports(ctx context.Context) error {
	all, err := docs[ImportRun](ctx, s, "importrun", "")
	if err != nil {
		return err
	}
	for _, r := range all {
		age := s.Now().Sub(r.At)
		if r.Refused && age >= keepRefusedFor {
			if err := s.S.DeleteDoc(ctx, "importrefused", r.ID); err != nil && !isNotFound(err) {
				return err
			}
			r.Refused = false
			if err := s.S.PutDoc(ctx, "importrun", r.ID, r); err != nil {
				return err
			}
		}
		if age >= 365*24*time.Hour {
			if err := s.S.DeleteDoc(ctx, "importrun", r.ID); err != nil && !isNotFound(err) {
				return err
			}
		}
	}
	return nil
}
