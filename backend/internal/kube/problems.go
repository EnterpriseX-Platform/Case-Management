package kube

import "time"

// Problem is something somebody has to look at. The codes are also the events
// of the alert rules.
type Problem struct {
	Code  string     `json:"code"` // not_ready | restarting | stuck | memory
	Text  string     `json:"text"`
	Pod   string     `json:"pod,omitempty"`
	Value int64      `json:"value,omitempty"` // percent for memory, a number for the others
	Since *time.Time `json:"since,omitempty"`
}

const (
	againAndAgain = 3                // restarts of one container
	lately        = 15 * time.Minute // since the last of them
	nearLimit     = 90               // percent of the memory it may use
)

func (c *Client) problems(w *Workload) []Problem {
	out := []Problem{}
	if w.Ready < w.Wanted {
		p := Problem{Code: "not_ready", Text: "Not enough copies are ready", Value: int64(w.Wanted - w.Ready)}
		for _, x := range w.Conditions {
			if x.Code == "Available" && !x.OK {
				p.Since = x.Since
			}
		}
		out = append(out, p)
	}
	if w.Rollout.State == "stuck" {
		out = append(out, Problem{Code: "stuck", Text: "The new version does not get ready", Since: w.Rollout.Since})
	}
	for _, p := range w.Pods {
		if p.Phase == "Ending" { // it goes already: a version that was taken back
			continue
		}
		for _, k := range p.Containers {
			fell := k.LastEnd != nil && k.LastEnd.At != nil && c.Now().Sub(*k.LastEnd.At) < lately
			if k.Reason == "CrashLoopBackOff" || k.Restarts >= againAndAgain && fell {
				out = append(out, Problem{Code: "restarting", Text: "It restarts again and again", Pod: p.Name, Value: int64(k.Restarts)})
			}
			if k.Use != nil && k.MemLimit > 0 && k.Use.Memory*100 >= k.MemLimit*nearLimit {
				out = append(out, Problem{Code: "memory", Text: "The memory is nearly used up", Pod: p.Name, Value: k.Use.Memory * 100 / k.MemLimit})
			}
		}
	}
	return out
}
