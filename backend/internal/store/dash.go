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
