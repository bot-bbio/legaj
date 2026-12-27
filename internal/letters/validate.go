package letters

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// maxGreeting is the longest line SplitLetter takes for a greeting.
const maxGreeting = 120

// A letter header above the greeting, which the model may copy from the
// template, is at most maxHeader lines of at most maxHeaderLine runes
// (G-L7).
const (
	maxHeader     = 8
	maxHeaderLine = 80
)

// greetingStart is how a greeting the splitter looks past a header for
// begins: "Dear", "Hello", "Hi", "Greetings", or "To" and a word ("To
// Whom it May Concern,"); a bare "To," opens an address (round 2, R2-3).
var greetingStart = regexp.MustCompile(`(?i)^(?:(?:dear|hello|hi|greetings)\b|to\s+\S)`)

// fenceLine is a Markdown code fence, with or without a language; heading
// is a Markdown heading's leading marks; boldStars and boldUnders are
// paired emphasis marks around text, underscores only as whole words, so
// "2**20", "__init__" and "Dear ____," keep theirs (G-LCR7, R2-6).
var (
	fenceLine  = regexp.MustCompile("^```[A-Za-z]*$")
	heading    = regexp.MustCompile(`^#{1,6}\s+`)
	boldStars  = regexp.MustCompile(`\*\*([^\s*](?:[^*]*[^\s*])?)\*\*`)
	boldUnders = regexp.MustCompile(`(^|\s)__([^\s_](?:[^_]*[^\s_])?)__(\s|$)`)
)

// SplitLetter splits a plain-text letter into its parts (R91): a greeting
// line, exactly four paragraphs separated by blank lines (the opening, two
// body paragraphs and the closing) and the sign-off phrase. The name V1's
// prompt asks for after "Sincerely," is dropped, since LeGaJ prints the
// profile's name (R72): fullName as written first, whatever it holds
// ("Jane Doe, PMP"), else a line that looks like a name. Anything else
// after the sign-off is refused. A header above the greeting goes too, and
// so do Markdown's code fences, emphasis and heading marks. A paragraph's
// lines are joined into one. It returns the reason the text doesn't split,
// or "".
func SplitLetter(text, fullName string) (Draft, string) {
	var blocks [][]string // runs of non-blank lines
	var cur []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = plainLine(line); line != "" {
			cur = append(cur, line)
			continue
		}
		if len(cur) > 0 {
			blocks, cur = append(blocks, cur), nil
		}
	}
	if len(cur) > 0 {
		blocks = append(blocks, cur)
	}
	if len(blocks) == 0 {
		return Draft{}, "it was empty."
	}
	signOff, blocks, reason := splitSignOff(blocks, fullName)
	if reason != "" {
		return Draft{}, reason
	}
	if blocks = dropHeader(blocks); len(blocks) == 0 || !isGreeting(blocks[0][0]) {
		return Draft{}, "it didn't start with a greeting line such as \"Dear Hiring Team,\"."
	}
	greeting := blocks[0][0]
	if blocks[0] = blocks[0][1:]; len(blocks[0]) == 0 {
		blocks = blocks[1:]
	}
	if len(blocks) != 4 {
		return Draft{}, fmt.Sprintf("it had %d paragraphs; a letter is a greeting, exactly 4 paragraphs separated by blank lines, and the sign-off.", len(blocks))
	}
	paras := make([]string, len(blocks))
	for i, b := range blocks {
		paras[i] = strings.Join(b, " ")
	}
	return Draft{Salutation: greeting, Opening: paras[0], Body: paras[1:3], Closing: paras[3], SignOff: signOff}, ""
}

// plainLine is one line of a reply, trimmed (a CRLF's \r too), as plain
// text: a code fence line is blank, and emphasis and heading marks go.
func plainLine(line string) string {
	line = strings.TrimSpace(line)
	if fenceLine.MatchString(line) {
		return ""
	}
	line = boldUnders.ReplaceAllString(boldStars.ReplaceAllString(line, "$1"), "$1$2$3")
	return strings.TrimSpace(heading.ReplaceAllString(line, ""))
}

// dropHeader drops a letter header above the greeting, since LeGaJ prints
// its own (R72): up to maxHeader short lines (a date, an address, the
// template's placeholders, a "Here is your letter:") above a line that
// opens like a greeting. A header line may end like one ("Acme Ltd,"), so
// only a greeting's start ends the header (round 2, R2-1). Blocks with no
// such greeting below a header are returned as they are; blocks that
// open with one come back unchanged from the first line.
func dropHeader(blocks [][]string) [][]string {
	seen := 0
	for b, block := range blocks {
		for l, line := range block {
			if isGreeting(line) && greetingStart.MatchString(line) {
				return append([][]string{block[l:]}, blocks[b+1:]...)
			}
			if seen++; seen > maxHeader || utf8.RuneCountInString(line) > maxHeaderLine {
				return blocks
			}
		}
	}
	return blocks
}

// splitSignOff takes the sign-off, and the name after it, off the end of
// the letter's blocks. The profile's own name, fullName, is matched as
// written, spacing and case aside, before a line that looks like a name.
func splitSignOff(blocks [][]string, fullName string) (string, [][]string, string) {
	fullName = strings.Join(strings.Fields(fullName), " ")
	own := func(s string) bool {
		return fullName != "" && strings.EqualFold(strings.Join(strings.Fields(s), " "), fullName)
	}
	var tail []string // the last three lines, last first
	for b := len(blocks) - 1; b >= 0 && len(tail) < 3; b-- {
		for l := len(blocks[b]) - 1; l >= 0 && len(tail) < 3; l-- {
			tail = append(tail, blocks[b][l])
		}
	}
	signOff, cut := "", 0 // cut: the lines the sign-off and name take
	phrase, name, found := strings.Cut(tail[0], ", ")
	switch {
	case isSignOff(tail[0]):
		signOff, cut = tail[0], 1
	case own(tail[0]) && len(tail) > 1 && isSignOff(tail[1]): // "Sincerely," then "Jane Doe, PMP"
		signOff, cut = tail[1], 2
	case found && isSignOff(phrase+",") && own(name): // "Sincerely, Jane Doe, PMP"
		signOff, cut = phrase+",", 1
	case found && isSignOff(phrase+",") && isName(name): // "Sincerely, Ada Lovelace"
		signOff, cut = phrase+",", 1
	case isName(tail[0]) && len(tail) > 1 && isSignOff(tail[1]):
		signOff, cut = tail[1], 2
	}
	if signOff == "" {
		for _, line := range tail[1:] {
			if isSignOff(line) {
				return "", nil, "it had text after the sign-off and name; nothing comes after the name."
			}
		}
		return "", nil, "it didn't end with a sign-off such as \"Sincerely,\"."
	}
	for range cut {
		last := len(blocks) - 1
		if blocks[last] = blocks[last][:len(blocks[last])-1]; len(blocks[last]) == 0 {
			blocks = blocks[:last]
		}
	}
	return signOff, blocks, ""
}

// isGreeting reports whether line can open a letter: short, ending with a
// comma or colon ("Dear Hiring Team,", "To the Acme team:").
func isGreeting(line string) bool {
	return utf8.RuneCountInString(line) <= maxGreeting && (strings.HasSuffix(line, ",") || strings.HasSuffix(line, ":"))
}

// isSignOff reports whether line is a closing phrase alone, such as
// "Sincerely," or "With gratitude,".
func isSignOff(line string) bool {
	phrase, ok := strings.CutSuffix(line, ",")
	return ok && phrase != "" && utf8.RuneCountInString(line) <= 60 && len(strings.Fields(phrase)) <= 6 &&
		!strings.ContainsAny(phrase, ",.!?:;@/0123456789")
}

// isName reports whether line looks like a name the model put after the
// sign-off ("Ada Lovelace", "A. Lovelace"): at most six words of letters,
// ending with a letter, and not a sentence, link or contact detail.
func isName(line string) bool {
	words := strings.Fields(line)
	if len(words) == 0 || len(words) > 6 || utf8.RuneCountInString(line) > 80 {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(line)
	if !unicode.IsLetter(last) || strings.ContainsAny(line, "@/:;!?0123456789") {
		return false
	}
	for i, r := range line { // a dot only ends an initial or abbreviation: "www.example.org" isn't a name
		if r == '.' {
			next, _ := utf8.DecodeRuneInString(line[i+1:])
			if unicode.IsLetter(next) {
				return false
			}
		}
	}
	return true
}

// placeholder matches template leftovers (U7, A10): words in square
// brackets ("[Hiring Manager]"), capitalised tags ("<Company>",
// "<Your Name>"), lower-case tags of template words ("<hiring manager>",
// "<company name>"), {{mustaches}} and "Hiring Manager Name". Technical text
// such as "std::vector<int>", "<10ms" or a "[1]" citation isn't one.
var placeholder = regexp.MustCompile(`\[[A-Za-z][^\[\]\n]{0,40}\]|\{\{|\}\}|<[A-Z][A-Za-z .'-]{1,40}>|` +
	`(?i:<[a-z .'-]{0,30}\b(?:company|name|position|role|title|manager|recipient|date|address|city|hiring|your|job)\b[a-z .'-]{0,30}>)|` +
	`(?i:hiring manager name)`)

// FindPlaceholder returns the first template leftover in s, or "". Form
// answers (R25) use the same rule as letters.
func FindPlaceholder(s string) string { return placeholder.FindString(s) }

// check rejects drafts with placeholders, that break V1's rules (R72),
// that never name the company they're for, or that name another company
// from the pipeline (a letter written for the wrong company, R21). It runs
// on the split parts (R91) and returns a reason suitable for the retry
// note, or "" when the draft is acceptable.
func check(d Draft, app store.Application, p profile.Profile, rule CompanyRule) string {
	company := app.Company
	all := append([]string{d.Salutation, d.Opening}, append(append([]string{}, d.Body...), d.Closing, d.SignOff)...)
	for _, s := range all {
		if m := placeholder.FindString(s); m != "" {
			return "it contained the placeholder " + strconvQuote(m) + "."
		}
		if reason := checkRules(s, app, p); reason != "" {
			return reason
		}
	}
	if reason := checkSignOff(d.SignOff, p); reason != "" {
		return reason
	}
	if company = strings.TrimSpace(company); company != "" {
		if !rule.Names(d.Salutation + "\n" + d.Opening) {
			return "it never named the company " + strconvQuote(company) + " in the greeting or the opening paragraph."
		}
	}
	for _, s := range all {
		if other := rule.Wrong(s); other != "" {
			return "it named another company, " + strconvQuote(other) + ", instead of " + strconvQuote(company) + "."
		}
	}
	return ""
}

// checkRules applies V1's letter rules to one paragraph (R72): it never
// says where the job was listed, holds no contact details (the header has
// them), and calls the role without a job board's "| Remote | $80k". A
// letter to LinkedIn or Indeed itself may name it, and so may one from
// someone who worked or studied there.
func checkRules(s string, app store.Application, p profile.Profile) string {
	if m := listedAt(s, app.Company, ownNames(p)); m != "" {
		return "it said where the job was listed (" + strconvQuote(m) + "); a letter never names the job board or site."
	}
	if emailRE.MatchString(s) {
		return "it included an email address; contact details are in the letter's header, not its text."
	}
	if strings.Contains(s, "|") {
		return "it copied a \"|\" from the job title; call the role " + strconvQuote(CleanRole(app.Role)) + "."
	}
	return ""
}

// listedAt returns the first mention in s of a site where jobs are
// listed, or "". A letter to LinkedIn or Indeed may name it anywhere. A
// mention inside one of own, an employer, school, project or Research
// entry the profile names written out, is the user's history, not where the job was listed
// ("At LinkedIn, I led search", G3-CR1); the project "Campus Job Board"
// doesn't excuse a bare "job board" elsewhere (G3R2-C2). A profile link
// exempts nothing: nearly everyone links to LinkedIn.
func listedAt(s, company string, own []*regexp.Regexp) string {
	co := squash(company)
	var mine [][]int
	for _, re := range own {
		for _, at := range re.FindAllStringIndex(s, -1) {
			before, _ := utf8.DecodeLastRuneInString(s[:at[0]])
			after, _ := utf8.DecodeRuneInString(s[at[1]:])
			if !isWordRune(before) && !isWordRune(after) {
				mine = append(mine, at)
			}
		}
	}
	for _, at := range sourceRE.FindAllStringIndex(s, -1) {
		m := s[at[0]:at[1]]
		if co != "" && strings.Contains(co, sourceWord(m)) {
			continue
		}
		if slices.ContainsFunc(mine, func(o []int) bool { return o[0] < at[1] && at[0] < o[1] }) {
			continue
		}
		return m
	}
	return ""
}

// ownNames matches each employer, school, project and Research entry
// (R93) the profile names, in any case and spacing. listedAt checks that a match is whole words.
func ownNames(p profile.Profile) []*regexp.Regexp {
	var names []string
	for _, e := range p.Experiences {
		names = append(names, e.Company)
	}
	for _, e := range p.Education {
		names = append(names, e.School)
	}
	for _, pr := range p.Projects {
		names = append(names, pr.Name)
	}
	for _, r := range p.Research {
		names = append(names, r.Name)
	}
	var out []*regexp.Regexp
	for _, n := range names {
		words := strings.Fields(n)
		if len(words) == 0 {
			continue
		}
		for i, w := range words {
			words[i] = regexp.QuoteMeta(w)
		}
		out = append(out, regexp.MustCompile(`(?i)`+strings.Join(words, `\s+`)))
	}
	return out
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// squash lower-cases s and drops its spaces: "Linked In Corp" is
// "linkedincorp".
func squash(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }

// sourceWord is the site a source mention names, squashed, without its
// preposition or ".com": "on Indeed" and "indeed.com" are "indeed".
func sourceWord(m string) string {
	words := strings.Fields(strings.ToLower(m))
	if len(words) > 1 && slices.Contains([]string{"on", "via", "through", "from", "at", "in"}, words[0]) {
		words = words[1:]
	}
	if len(words) > 1 && (words[0] == "a" || words[0] == "an") {
		words = words[1:]
	}
	return strings.TrimSuffix(strings.Join(words, ""), ".com")
}

// checkSignOff requires the sign-off to be a phrase alone, such as
// "Sincerely,": the name is added below it and nothing may follow the
// name (R72), so a name, a second line or contact details in it fail.
func checkSignOff(s string, p profile.Profile) string {
	bad := strings.ContainsAny(s, "\n\r@/0123456789") || strings.Contains(strings.ToLower(s), "www.")
	names := nameForms(p.FullName)
	if words := strings.Fields(p.FullName); len(words) > 1 {
		names = append(names, nameForms(words[0])...)
	}
	for _, re := range names {
		bad = bad || re.MatchString(s)
	}
	if bad {
		return "the sign-off held more than its closing phrase; end with a phrase alone, such as \"Sincerely,\": LeGaJ adds the name below it and nothing comes after the name."
	}
	return ""
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
