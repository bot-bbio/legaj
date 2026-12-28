package files

import (
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// maxName bounds a saved file's name, in characters: with the save
// folder's path and a counter it stays under Windows' 260-character limit.
const maxName = 150

// maxExt is the longest extension SafeName keeps apart from the name; a
// longer "extension" is just a dot inside the name.
const maxExt = 16

// reserved are the device names Windows won't take as a file name, with or
// without an extension.
var reserved = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true, "com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// SafeName makes name a file name Windows accepts (R55): each character it
// refuses becomes "_", spaces around the name and dots at its end go, a
// device name (CON, NUL, COM1…) gets "_" in front, and a long name is cut
// to maxName characters, keeping its extension. Nothing left is "file".
func SafeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if ext = strings.TrimRight(ext, ". "); utf8.RuneCountInString(ext) > maxExt {
		stem, ext = stem+ext, ""
	}
	stem = trimStem(stem)
	if r := []rune(stem); len(r)+utf8.RuneCountInString(ext) > maxName {
		stem = trimStem(string(r[:maxName-utf8.RuneCountInString(ext)]))
	}
	if stem == "" {
		stem = "file"
	}
	if device, _, _ := strings.Cut(stem, "."); reserved[strings.ToLower(strings.TrimRight(device, " "))] {
		stem = "_" + stem
	}
	return stem + ext
}

// trimStem drops the spaces around a name and the dots and spaces at its
// end, which Windows would drop itself.
func trimStem(s string) string { return strings.TrimLeft(strings.TrimRight(s, ". "), " ") }

// maxComponent is the longest name NTFS takes, in UTF-16 code units.
const maxComponent = 255

// ValidName checks a name the user typed for a file (R57): one name, not a
// path, that Windows takes as it is. Unlike SafeName it changes nothing:
// it says what's wrong, so the user can fix it.
func ValidName(name string) error {
	invalid := func(msg string) error { return apperr.New(apperr.CodeInvalid, msg) }
	switch {
	case strings.TrimSpace(name) == "":
		return invalid("Type a name for the file.")
	case strings.ContainsAny(name, `\/`) || name == "." || name == "..":
		return invalid(`A name can't contain \ or /, or be "." or "..": the file stays in its folder.`)
	case strings.ContainsAny(name, `<>:"|?*`) || strings.IndexFunc(name, func(r rune) bool { return r < 0x20 }) >= 0:
		return invalid(`A name can't contain < > : " | ? * or control characters.`)
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return invalid("A name can't end with a dot or a space.")
	case len(utf16.Encode([]rune(name))) > maxComponent:
		return invalid("That name is too long. Choose a shorter one.")
	}
	if device, _, _ := strings.Cut(name, "."); reserved[strings.ToLower(strings.TrimRight(device, " "))] {
		return invalid("Windows keeps that name for a device. Choose another one.")
	}
	return nil
}
