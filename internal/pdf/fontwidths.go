package pdf

import (
	"fmt"
	"strings"
)

// Font dictionaries.
//
// A Type 1 font dict without a /Widths array forces every viewer to invent its
// own advance widths for WinAnsi codes. Most use the Adobe core-14 metrics and
// happen to agree with us, but a viewer that substitutes a wider face (Brave's
// PDFium does for some Helvetica codes) renders right-aligned text past the
// position we placed it, and the margin looks broken.
//
// Emitting /FirstChar /LastChar /Widths removes the guesswork: the viewer is
// told the exact advance for every code it can be asked to draw, so what it
// renders matches what we measured. Text placement stops depending on which
// application opened the file.

// winAnsiWidth returns the advance for a WinAnsi-encoded byte in a given face,
// in 1/1000 em, or 0 when the code is undefined (which draws as .notdef).
func winAnsiWidth(code byte, f Font) int {
	r, ok := winAnsiRuneForWidth(code)
	if !ok {
		return 0
	}
	return glyphWidth(r, f)
}

// winAnsiRuneForWidth maps a cp1252 byte to its rune, covering the range this
// writer can emit. Codes outside it are never produced by escapeWinAnsi.
func winAnsiRuneForWidth(b byte) (rune, bool) {
	if b >= 0x20 && b <= 0x7e {
		return rune(b), true
	}
	if r, ok := cp1252High[b]; ok {
		return r, true
	}
	return 0, false
}

// cp1252High is the 0x80-0xff half of cp1252, which differs from Latin-1.
var cp1252High = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡',
	0x88: 'ˆ', 0x89: '‰', 0x8a: 'Š', 0x8b: '‹', 0x8c: 'Œ', 0x8e: 'Ž', 0x91: '‘',
	0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—', 0x98: '˜',
	0x99: '™', 0x9a: 'š', 0x9b: '›', 0x9c: 'œ', 0x9e: 'ž', 0x9f: 'Ÿ',
	0xa0: ' ', 0xa1: '¡', 0xa2: '¢', 0xa3: '£', 0xa4: '¤', 0xa5: '¥', 0xa6: '¦',
	0xa7: '§', 0xa8: '¨', 0xa9: '©', 0xaa: 'ª', 0xab: '«', 0xac: '¬', 0xad: '-',
	0xae: '®', 0xaf: '¯', 0xb0: '°', 0xb1: '±', 0xb2: '²', 0xb3: '³', 0xb4: '´',
	0xb5: 'µ', 0xb6: '¶', 0xb7: '·', 0xb8: '¸', 0xb9: '¹', 0xba: 'º', 0xbb: '»',
	0xbc: '¼', 0xbd: '½', 0xbe: '¾', 0xbf: '¿', 0xc0: 'À', 0xc1: 'Á', 0xc2: 'Â',
	0xc3: 'Ã', 0xc4: 'Ä', 0xc5: 'Å', 0xc6: 'Æ', 0xc7: 'Ç', 0xc8: 'È', 0xc9: 'É',
	0xca: 'Ê', 0xcb: 'Ë', 0xcc: 'Ì', 0xcd: 'Í', 0xce: 'Î', 0xcf: 'Ï', 0xd0: 'Ð',
	0xd1: 'Ñ', 0xd2: 'Ò', 0xd3: 'Ó', 0xd4: 'Ô', 0xd5: 'Õ', 0xd6: 'Ö', 0xd7: '×',
	0xd8: 'Ø', 0xd9: 'Ù', 0xda: 'Ú', 0xdb: 'Û', 0xdc: 'Ü', 0xdd: 'Ý', 0xde: 'Þ',
	0xdf: 'ß', 0xe0: 'à', 0xe1: 'á', 0xe2: 'â', 0xe3: 'ã', 0xe4: 'ä', 0xe5: 'å',
	0xe6: 'æ', 0xe7: 'ç', 0xe8: 'è', 0xe9: 'é', 0xea: 'ê', 0xeb: 'ë', 0xec: 'ì',
	0xed: 'í', 0xee: 'î', 0xef: 'ï', 0xf0: 'ð', 0xf1: 'ñ', 0xf2: 'ò', 0xf3: 'ó',
	0xf4: 'ô', 0xf5: 'õ', 0xf6: 'ö', 0xf7: '÷', 0xf8: 'ø', 0xf9: 'ù', 0xfa: 'ú',
	0xfb: 'û', 0xfc: 'ü', 0xfd: 'ý', 0xfe: 'þ', 0xff: 'ÿ',
}

// widthsArray renders a PDF /Widths array covering the printable WinAnsi range
// for one face. Codes this document never draws still get a value, so the array
// is dense from FirstChar to LastChar as the spec requires.
func widthsArray(f Font) string {
	const first, last = 0x20, 0xff
	var b strings.Builder
	b.WriteString("[")
	for code := first; code <= last; code++ {
		w := winAnsiWidth(byte(code), f)
		if code > first {
			b.WriteString(" ")
		}
		b.WriteString(fmt.Sprintf("%d", w))
	}
	b.WriteString("]")
	return b.String()
}

// fontDict builds a complete Type 1 font dictionary with explicit metrics.
func fontDict(baseFont string, f Font) []byte {
	return []byte(fmt.Sprintf(
		"<< /Type /Font /Subtype /Type1 /BaseFont /%s /Encoding /WinAnsiEncoding "+
			"/FirstChar 32 /LastChar 255 /Widths %s >>",
		baseFont, widthsArray(f)))
}
