package reports

import (
	"strings"

	"countnumbas/internal/pdf"
)

// Theme is the full visual vocabulary of a document: colours, faces and the
// table treatment. Two themes ship — Classic (the plain default) and Kami (the
// editorial look) — and which one is used is a user setting, so a boring
// statement stays one setting away.
//
// Keeping the palette in one struct means a statement body never branches on
// style: it asks the theme for "the accent colour" and gets whatever that style
// says an accent is.
type Theme struct {
	Name string

	// Ground
	Paper  pdf.RGB
	Card   pdf.RGB
	Sunk   pdf.RGB
	Stripe *pdf.RGB // zebra fill for table rows; nil disables it

	// Type
	Ink      pdf.RGB
	InkLight pdf.RGB
	InkMuted pdf.RGB

	// Accents. Positive/negative are semantic: moss/cinnabar in Classic,
	// brand-ink/terracotta in Kami.
	Accent   pdf.RGB // headings, rules, emphasis
	Positive pdf.RGB // profit, paid
	Negative pdf.RGB // loss, overdue, expenses
	Hairline pdf.RGB

	// Faces
	Display  pdf.Font // report titles and big figures
	Label    pdf.Font // column headers
	Body     pdf.Font // table body
	Italic   pdf.Font // notes and footnotes
	DisplayB pdf.Font
	LabelB   pdf.Font

	// Layout constants
	TitleSize  float64
	FigureSize float64
	LabelSize  float64
	BodySize   float64
	TableSize  float64
	// RuleWeight is the heavier rule (under the masthead, under totals).
	RuleWeight float64
	// TrackEyebrow adds letter spacing to eyebrow text as a rune-space count.
	TrackEyebrow bool

	// Table is the style handed to the PDF engine for every table.
	Table pdf.TableStyle

	// Series is the chart palette, in draw order — brand first, then the warm
	// neutrals. Taken verbatim from Kami's chart.py so charts and type share
	// one vocabulary.
	Series []pdf.RGB
	// Grid is the chart gridline colour.
	Grid pdf.RGB
	// Charts enables chart rendering for this style. Boring stays boring.
	Charts bool

	// Editorial switches the page furniture from "form" to "document": a
	// left-aligned eyebrow + serif title block, chromeless metric figures, and
	// dotted separators instead of boxes.
	Editorial bool
}

// Classic is the original, deliberately plain look: Helvetica throughout, a
// sunken header band, solid hairlines. This is the default.
func Classic() Theme {
	h := pdf.Hairline
	classicBold := pdf.HelveticaBold
	classicBody := pdf.InkLight
	classicMuted := pdf.InkMuted
	return Theme{
		Name: "classic",

		Paper: pdf.Hex(0xFFFFFF),
		Card:  pdf.PaperCard,
		Sunk:  pdf.PaperSunk,

		Ink:      pdf.Ink,
		InkLight: pdf.InkLight,
		InkMuted: pdf.InkMuted,

		Accent:   pdf.Seal,
		Positive: pdf.Moss,
		Negative: pdf.Cinnabar,
		Hairline: pdf.Hairline,

		Display:  pdf.HelveticaBold,
		DisplayB: pdf.HelveticaBold,
		Label:    pdf.HelveticaBold,
		LabelB:   pdf.HelveticaBold,
		Body:     pdf.Helvetica,
		Italic:   pdf.HelveticaOblique,

		Series: []pdf.RGB{pdf.Seal, pdf.InkLight, pdf.InkMuted, pdf.Hairline},
		Grid:   pdf.Hairline,

		TitleSize:  18,
		FigureSize: 12,
		LabelSize:  7.5,
		BodySize:   8.5,
		TableSize:  9,
		RuleWeight: 1.4,

		Table: pdf.TableStyle{
			HeaderFill: &pdf.PaperSunk,
			RowRule:    &h,
			BoldFont:   &classicBold,
			BodyColor:  &classicBody,
			MutedColor: &classicMuted,
		},
	}
}

// Kami is the editorial look from the Kami document system: parchment off-white
// ground, a single ink-blue accent used sparingly, serif type carrying the
// hierarchy, dotted hairline rules and striped tables. Everything is tuned for
// print — the accent stays well under 5% of the page.
func Kami() Theme {
	stripe := pdf.Hex(0xFAF9F5)
	headRule := pdf.Hex(0xE8E6DC)
	rowRule := pdf.Hex(0xE5E3D8)
	headerColor := pdf.Hex(0x504E49)
	headerFont := pdf.TimesBold
	bodyFont := pdf.Times
	boldFont := pdf.TimesBold
	bodyColor := pdf.Hex(0x3D3D3A)
	mutedColor := pdf.Hex(0x6B6A64)
	return Theme{
		Name: "kami",

		Paper:  pdf.Hex(0xF5F4ED), // parchment
		Card:   pdf.Hex(0xFAF9F5), // ivory
		Sunk:   pdf.Hex(0xFAF9F5),
		Stripe: &stripe,

		Ink:      pdf.Hex(0x141413), // near-black
		InkLight: pdf.Hex(0x3D3D3A), // dark warm
		InkMuted: pdf.Hex(0x6B6A64), // stone

		Accent:   pdf.Hex(0x1B365D), // brand ink blue
		Positive: pdf.Hex(0x1B365D), // Kami uses one accent; keep profit in brand
		Negative: pdf.Hex(0x8B4513), // terracotta, for losses only
		Hairline: headRule,

		Display:  pdf.Times,
		DisplayB: pdf.TimesBold,
		Label:    pdf.TimesBold,
		LabelB:   pdf.TimesBold,
		Body:     pdf.Times,
		Italic:   pdf.TimesItalic,

		TitleSize:  25,
		FigureSize: 17,
		LabelSize:  7.5,
		BodySize:   9,
		TableSize:  9,
		RuleWeight: 0.7,

		Series: []pdf.RGB{
			pdf.Hex(0x1B365D), // brand ink blue
			pdf.Hex(0x504E49), // olive
			pdf.Hex(0x6B6A64), // stone
			pdf.Hex(0xB8B7B0), // light stone
			pdf.Hex(0xD4D3CD), // mist
			pdf.Hex(0xEEF2F7), // brand tint
		},
		Grid: pdf.Hex(0xE8E7E1),

		Charts:       true,
		TrackEyebrow: true,
		Editorial:    true,

		Table: pdf.TableStyle{
			HeaderFill:    nil, // no band — a hairline is the whole header
			HeaderColor:   &headerColor,
			HeaderFont:    &headerFont,
			HeaderRule:    &headRule,
			RowRule:       &rowRule,
			RowRuleWidth:  0.4,
			RowRuleDotted: true,
			BodyFont:      &bodyFont,
			BoldFont:      &boldFont,
			BodyColor:     &bodyColor,
			MutedColor:    &mutedColor,
			Pad:           6,
			LineSpacing:   1.32,
			Stripe:        &stripe,
		},
	}
}

// ThemeFor resolves a style name from settings. Anything unrecognised falls back
// to Classic — a document must never fail to render because of a typo.
func ThemeFor(style string) Theme {
	if strings.EqualFold(strings.TrimSpace(style), "kami") {
		return Kami()
	}
	return Classic()
}

// Tone picks the colour for a signed value: positive figures use the positive
// accent, negative the negative one.
func (t Theme) Tone(cents int64) pdf.RGB {
	if cents < 0 {
		return t.Negative
	}
	return t.Positive
}

// Eyebrow renders wide-tracked small caps — the Kami signature line above a
// title. Letter spacing is faked by inserting thin spaces, because the base-14
// fonts carry no kerning control in this engine.
func (t Theme) Eyebrow(s string) string {
	s = strings.ToUpper(s)
	if !t.TrackEyebrow {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(r)
		if r != ' ' {
			b.WriteRune(' ')
		}
	}
	return strings.TrimSpace(b.String())
}
