package pdf

import (
	"encoding/binary"
	"os"
	"path/filepath"
)

// fontSet is the three faces a resume is set in, by Face, and the names the
// PDF gives them.
type fontSet struct {
	faces   [3][]byte
	names   [3]string
	shipped bool // LeGaJ's own Tinos
}

// tinos is the set LeGaJ ships: Times New Roman's widths, under an open
// licence.
var tinos = fontSet{
	faces:   [3][]byte{FaceRegular: regularTTF, FaceBold: boldTTF, FaceItalic: italicTTF},
	names:   [3]string{FaceRegular: "Tinos", FaceBold: "Tinos-Bold", FaceItalic: "Tinos-Italic"},
	shipped: true,
}

// timesFaces are Times New Roman's files in Windows' Fonts folder, with the
// PostScript names Word gives them in a PDF.
var timesFaces = [3]struct{ file, name string }{
	FaceRegular: {"times.ttf", "TimesNewRomanPSMT"},
	FaceBold:    {"timesbd.ttf", "TimesNewRomanPS-BoldMT"},
	FaceItalic:  {"timesi.ttf", "TimesNewRomanPS-ItalicMT"},
}

// fontDir is where Windows keeps its fonts. Tests point it elsewhere.
var fontDir = func() string {
	windows := os.Getenv("WINDIR")
	if windows == "" {
		windows = `C:\Windows`
	}
	return filepath.Join(windows, "Fonts")
}

// maxFontFile bounds a font file read from disk; Times New Roman's faces
// are about 1 MB each.
const maxFontFile = 32 << 20

// resumeFonts picks the resume's faces and what all three can print
// (D137): Windows' own Times New Roman, the reference resume's font, when
// its three faces are there, read as fonts and allow embedding; otherwise
// Tinos, whose widths are the same, so the layout doesn't move. LeGaJ ships
// no Times New Roman: the PDF carries the subset it uses, as Word's PDFs do.
func resumeFonts() (fontSet, map[rune]bool, error) {
	if set, ok := windowsTimes(); ok {
		// covered parses each face as gopdf will, so a damaged file falls
		// back here rather than failing the export.
		if cov, err := covered(set.faces[:]...); err == nil {
			return set, cov, nil
		}
	}
	cov, err := resumeCoverage()
	return tinos, cov, err
}

// windowsTimes reads Times New Roman's three faces, all or none.
func windowsTimes() (fontSet, bool) {
	var set fontSet
	dir := fontDir()
	for f, face := range timesFaces {
		data, ok := readFont(filepath.Join(dir, face.file))
		if !ok || !embeddable(data) {
			return fontSet{}, false
		}
		set.faces[f], set.names[f] = data, face.name
	}
	return set, true
}

// readFont reads a font file of a sensible size.
func readFont(path string) ([]byte, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFontFile {
		return nil, false
	}
	data, err := os.ReadFile(path)
	return data, err == nil && len(data) > 0
}

// embeddable reads a TrueType font's embedding permissions, its OS/2
// table's fsType. The font may go into a document unless its licence is
// restricted (bit 1, with neither print nor editable embedding allowed
// besides), it forbids subsetting (bit 8: gopdf embeds subsets) or it allows
// bitmaps only (bit 9). A font without the table grants nothing.
func embeddable(ttf []byte) bool {
	if len(ttf) < 12 {
		return false
	}
	tables := int(binary.BigEndian.Uint16(ttf[4:6]))
	for i := 0; i < tables; i++ {
		rec := 12 + 16*i
		if rec+16 > len(ttf) {
			return false
		}
		if string(ttf[rec:rec+4]) != "OS/2" {
			continue
		}
		off := uint64(binary.BigEndian.Uint32(ttf[rec+8 : rec+12]))
		if off+10 > uint64(len(ttf)) {
			return false
		}
		fsType := binary.BigEndian.Uint16(ttf[off+8 : off+10])
		if fsType&0x0300 != 0 {
			return false
		}
		return fsType&0x0002 == 0 || fsType&0x000C != 0
	}
	return false
}
