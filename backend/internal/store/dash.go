package store

// Parts of dashboards that people set per field or per figure.

// ReaderFilter is a field the reader of a dashboard may filter the whole page
// by. What the reader chose acts like a condition of the page.
type ReaderFilter struct {
	Field string     `json:"field"`
	Label string     `json:"label,omitempty"` // "" = the name of the field
	Many  bool       `json:"many,omitempty"`  // several choices at once
	First []ViewRule `json:"first,omitempty"` // what is chosen when the page opens
}

// NumberFormat is how a figure is written on screen, in print and in Excel.
type NumberFormat struct {
	Scale    string        `json:"scale,omitempty"` // "" | thousand | million
	Unit     string        `json:"unit,omitempty"`
	UnitEn   string        `json:"unitEn,omitempty"`
	Decimals *int          `json:"decimals,omitempty"` // nil: as many as needed, at most 2
	Limits   []NumberLimit `json:"limits,omitempty"`
	Words    []NumberWord  `json:"words,omitempty"`
}

// NumberLimit colours a figure from this value on; the highest one reached counts.
type NumberLimit struct {
	From  float64 `json:"from"`
	Color string  `json:"color"` // red | amber | green | blue
}

// NumberWord is a word that stands in place of one value.
type NumberWord struct {
	Value float64 `json:"value"`
	Text  string  `json:"text"`
}

// In is the dashboard with its words in a language, or in the other where it has none.
func (d *Dashboard) In(lang string) *Dashboard {
	n := *d
	n.Name, n.Widgets = Text{Th: d.Name, En: d.NameEn}.In(lang), make([]Widget, len(d.Widgets))
	for i, w := range d.Widgets {
		w.Title, w.Text = Text{Th: w.Title, En: w.TitleEn}.In(lang), Text{Th: w.Text, En: w.TextEn}.In(lang)
		ms := make([]Measure, len(w.Measures))
		for j, m := range w.Measures {
			m.Label = Text{Th: m.Label, En: m.LabelEn}.In(lang)
			if m.Format != nil {
				f := *m.Format
				if m.Format = &f; f.Unit != "" { // the English of a unit that was taken away says nothing
					f.Unit = Text{Th: f.Unit, En: f.UnitEn}.In(lang)
				}
			}
			ms[j] = m
		}
		if len(ms) > 0 {
			w.Measures = ms
		}
		n.Widgets[i] = w
	}
	return &n
}
