// Package assets ships files the server embeds at build time.
//
// fonts/: Sarabun (SIL Open Font License 1.1, see fonts/OFL.txt), a
// Latin + Thai typeface used for generated PDF reports.
package assets

import _ "embed"

//go:embed fonts/Sarabun-Regular.ttf
var FontRegular []byte

//go:embed fonts/Sarabun-Bold.ttf
var FontBold []byte
