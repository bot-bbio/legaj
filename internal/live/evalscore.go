// Package live holds the scoring helpers of the letter evaluation harness
// (R96). The harness itself, and the rest of the live Gemini suite (R69),
// are tests behind the live build tag; these helpers are untagged so their
// unit tests run in verify.
//
// The measures reproduce the ruler V3 fix F1 was judged with (a script that
// compared V1's and V3's letters), word for word where it had one:
//
//   - a letter's body is the text between its salutation ("Dear …," or
//     "To Whom it May Concern,") and "Sincerely,";
//   - template share is the share of the body's words that sit in runs of 4
//     or more words matching the template (its [placeholders] removed);
//   - a sentence (over 4 words) is shared when its best character-level
//     similarity to a sentence of the other letter is at least 0.8.
//
// Both use Python's difflib.SequenceMatcher, ported below with its
// "autojunk" rule, since the verdicts change without it. The fixtures in
// testdata/eval hold that script's numbers.
package live

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var (
	letterBodyRE  = regexp.MustCompile(`(Dear [^,\n]{1,60},|To Whom it May Concern,)(.*?)Sincerely,`)
	placeholderRE = regexp.MustCompile(`\[[^\]]*\]`)
	wordRE        = regexp.MustCompile(`[a-z0-9$%’'.-]+`)
	ourRE         = regexp.MustCompile(`(?i)\bour\b`)
	legalSuffixRE = regexp.MustCompile(`(?i)[,\s]+(inc|llc|ltd|limited|corp|corporation|co|gmbh|plc)\.?$`)
)

// LetterBody returns the text between the salutation and "Sincerely,",
// with runs of white space made single spaces.
func LetterBody(text string) (string, bool) {
	m := letterBodyRE.FindStringSubmatch(strings.Join(strings.Fields(text), " "))
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[2]), true
}

// TemplateBody is a template's body (as LetterBody finds it; failing that,
// everything before "Sincerely,", or the whole text) without its
// [placeholders].
func TemplateBody(template string) string {
	text := strings.Join(strings.Fields(template), " ")
	if m := letterBodyRE.FindStringSubmatch(text); m != nil {
		text = m[2]
	} else if i := strings.Index(text, "Sincerely,"); i >= 0 {
		text = text[:i]
	}
	return strings.Join(strings.Fields(placeholderRE.ReplaceAllString(text, " ")), " ")
}

// Words are the lower-cased words of s; a trailing full stop stays on its
// word, as in the original ruler.
func Words(s string) []string { return wordRE.FindAllString(strings.ToLower(s), -1) }

// Sentences splits s after ".", "!" or "?" followed by white space and
// keeps the sentences of more than 4 words.
func Sentences(s string) []string {
	var out []string
	keep := func(x string) {
		if x = strings.TrimSpace(x); len(strings.Fields(x)) > 4 {
			out = append(out, x)
		}
	}
	rs := []rune(s)
	start := 0
	for i := 1; i < len(rs); i++ {
		if !unicode.IsSpace(rs[i]) || !strings.ContainsRune(".!?", rs[i-1]) {
			continue
		}
		keep(string(rs[start:i]))
		for i < len(rs) && unicode.IsSpace(rs[i]) {
			i++
		}
		start = i
	}
	keep(string(rs[start:]))
	return out
}

// TemplateShare is the percentage of body's words that sit in runs of 4 or
// more words matching templateBody.
func TemplateShare(body, templateBody string) float64 {
	w := Words(body)
	if len(w) == 0 {
		return 0
	}
	same := 0
	for _, b := range newMatcher(w, Words(templateBody), false).matchingBlocks() {
		if b.k >= 4 {
			same += b.k
		}
	}
	return 100 * float64(same) / float64(len(w))
}

// SharedSentences counts the sentences of a that b repeats nearly word for
// word (a similarity of 0.8 or more), out of a's sentences.
func SharedSentences(a, b string) (shared, of int) {
	sa, sb := Sentences(a), Sentences(b)
	lower := make([][]rune, len(sb))
	for i, o := range sb {
		lower[i] = []rune(strings.ToLower(o))
	}
	for _, s := range sa {
		ls := []rune(strings.ToLower(s))
		best := 0.0
		for _, o := range lower {
			best = max(best, similarity(ls, o))
		}
		if best >= 0.8 {
			shared++
		}
	}
	return shared, len(sa)
}

// Similarity is how alike two sentences are, case ignored, from 0 to 1:
// difflib's SequenceMatcher(None, a.lower(), b.lower()).ratio(), autojunk
// included.
func Similarity(a, b string) float64 {
	return similarity([]rune(strings.ToLower(a)), []rune(strings.ToLower(b)))
}

func similarity(a, b []rune) float64 { return newMatcher(a, b, true).ratio() }

// EmployersNamed are the employers whose name the body contains as whole
// words, ignoring case and a legal suffix such as ", Inc.", in the order
// given. Never nil.
func EmployersNamed(body string, employers []string) []string {
	low := strings.ToLower(body)
	out := []string{}
	for _, e := range employers {
		name := strings.ToLower(strings.TrimSpace(legalSuffixRE.ReplaceAllString(strings.TrimSpace(e), "")))
		if name != "" && !slices.Contains(out, e) && containsWord(low, name) {
			out = append(out, e)
		}
	}
	return out
}

func containsWord(s, word string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], word)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(word)
		if !wordRuneBefore(s, i) && !wordRuneAt(s, end) {
			return true
		}
		from = i + 1
	}
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func wordRuneBefore(s string, i int) bool {
	for j := i - 1; j >= 0; j-- {
		if s[j] < 0x80 || s[j] >= 0xC0 { // the start of the rune before i
			r := []rune(s[j:i])
			return len(r) > 0 && isWordRune(r[0])
		}
	}
	return false
}

func wordRuneAt(s string, i int) bool {
	for _, r := range s[i:] {
		return isWordRune(r)
	}
	return false
}

// LongestCopiedRun is the longest run of words the body shares with the
// job description, and the run itself.
func LongestCopiedRun(body, description string) (int, string) {
	w := Words(body)
	i, _, k := newMatcher(w, Words(description), false).findLongestMatch(0, len(w), 0, len(Words(description)))
	return k, strings.Join(w[i:i+k], " ")
}

// Arms are the variants the harness can draft with (R96): baseline is V1's
// prompt as replayed in F1; built is the production prompt; no-mandate-4 is
// the production prompt without Strict Mandate 4; focus-1 and focus-2 are
// the production prompt with R83's answers set to 1 or 2 roles and the
// current role emphasized, every job on Default (R83's live check);
// depth, growth and bridge are the production prompt with one narrative
// style saved, the same answers otherwise (R95's live check);
// baseline-own, loose-own, strict and note draft from one sample own
// template: V1's prompt, then the production prompt in Loose, in Strict,
// and in Loose with a note (R98's live check).
var Arms = []string{"baseline", "built", "no-mandate-4", "focus-1", "focus-2", "depth", "growth", "bridge",
	"baseline-own", "loose-own", "strict", "note"}

// ParseArms reads LEGAJ_EVAL_ARMS: comma-separated arm names, case and
// spaces ignored, repeats dropped. Empty means baseline and built.
func ParseArms(s string) ([]string, error) {
	var out []string
	for _, a := range strings.Split(s, ",") {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || slices.Contains(out, a) {
			continue
		}
		if !slices.Contains(Arms, a) {
			return nil, fmt.Errorf("unknown arm %q in LEGAJ_EVAL_ARMS; the arms are %s", a, strings.Join(Arms, ", "))
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		return []string{"baseline", "built"}, nil
	}
	return out, nil
}

// ParseRuns reads LEGAJ_EVAL_RUNS: drafts per job and arm, 1-100, default 6.
func ParseRuns(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 6, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 100 {
		return 0, errors.New("LEGAJ_EVAL_RUNS must be a whole number from 1 to 100")
	}
	return n, nil
}

// Sample is one letter the harness drafted, or the reason it couldn't.
type Sample struct {
	Arm, Job string
	Run      int
	Model    string
	Text     string
	// Split is "ok" or "failed": whether the draft's first reply split
	// into a greeting, four paragraphs and a sign-off (R91); "" when it
	// wasn't measured.
	Split string
	Err   string
}

// Scored is a sample with its measures.
type Scored struct {
	Sample
	Body           string
	BodyFound      bool
	Words          int
	TemplateShare  float64
	Employers      []string
	LongestRun     int
	LongestRunText string
	Ours           int // the word "our": a hint to check the voice by eye (R90)
}

// Score measures one sample against the template and the job description
// it was written for.
func Score(s Sample, templateBody, description string, employers []string) Scored {
	sc := Scored{Sample: s, Employers: []string{}}
	if s.Err != "" {
		return sc
	}
	sc.Body, sc.BodyFound = LetterBody(s.Text)
	if !sc.BodyFound {
		return sc
	}
	sc.Words = len(Words(sc.Body))
	sc.TemplateShare = TemplateShare(sc.Body, templateBody)
	sc.Employers = EmployersNamed(sc.Body, employers)
	sc.LongestRun, sc.LongestRunText = LongestCopiedRun(sc.Body, description)
	sc.Ours = len(ourRE.FindAllString(sc.Body, -1))
	return sc
}

// ArmSummary is one arm's averages. Pairs are the pairs of runs of the
// same job; MeanSharedPerPair averages the first letter's shared sentences
// over them.
type ArmSummary struct {
	Arm                               string
	Letters, Failed, NoBody           int
	SplitOK, SplitTried, WithOur      int
	Models                            []string
	MeanWords, MeanTemplateShare      float64
	Pairs                             int
	MeanSharedPerPair, MeanLongestRun float64
	SentencesPerLetter                float64
	EmployerCounts                    map[string]int
	jobs                              []string
}

// Summarize averages one arm's letters.
func Summarize(scored []Scored, arm string) ArmSummary {
	sum := ArmSummary{Arm: arm, EmployerCounts: map[string]int{}}
	byJob := map[string][]Scored{}
	var words, share, longest, sentences float64
	for _, s := range scored {
		if s.Arm != arm {
			continue
		}
		// The split rate counts every first reply, also those of drafts
		// that then failed (R91's live check).
		if s.Split != "" {
			sum.SplitTried++
			if s.Split == "ok" {
				sum.SplitOK++
			}
		}
		if s.Err != "" {
			sum.Failed++
			continue
		}
		sum.Letters++
		if s.Model != "" && !slices.Contains(sum.Models, s.Model) {
			sum.Models = append(sum.Models, s.Model)
		}
		if !s.BodyFound {
			sum.NoBody++
			continue
		}
		if s.Ours > 0 {
			sum.WithOur++
		}
		for _, e := range s.Employers {
			sum.EmployerCounts[e]++
		}
		words += float64(s.Words)
		share += s.TemplateShare
		longest += float64(s.LongestRun)
		sentences += float64(len(Sentences(s.Body)))
		if _, ok := byJob[s.Job]; !ok {
			sum.jobs = append(sum.jobs, s.Job)
		}
		byJob[s.Job] = append(byJob[s.Job], s)
	}
	if n := float64(sum.Letters - sum.NoBody); n > 0 {
		sum.MeanWords, sum.MeanTemplateShare = words/n, share/n
		sum.MeanLongestRun, sum.SentencesPerLetter = longest/n, sentences/n
	}
	shared := 0
	for _, job := range sum.jobs {
		runs := byJob[job]
		for i := range runs {
			for j := i + 1; j < len(runs); j++ {
				n, _ := SharedSentences(runs[i].Body, runs[j].Body)
				shared += n
				sum.Pairs++
			}
		}
	}
	if sum.Pairs > 0 {
		sum.MeanSharedPerPair = float64(shared) / float64(sum.Pairs)
	}
	return sum
}

// Report is report.md: each arm's averages beside the baseline arm's, then
// one row per letter.
func Report(scored []Scored, arms []string) string {
	var b strings.Builder
	b.WriteString("# Letter evaluation (R96)\n\n")
	b.WriteString("R90's margins against the baseline arm: template share within 3 points of its mean; shared sentences per pair within 0.5 of its mean; no company-side \"our\" (check the letters counted under \"our\" by eye).\n\n")
	b.WriteString("| arm | model | letters | failed | no body | split ok | words | template share | Δ baseline | shared per pair (pairs) | Δ baseline | sentences | longest copied run | with \"our\" | employers named |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	base := Summarize(scored, "baseline")
	hasBase := base.Letters > 0
	for _, arm := range arms {
		s := Summarize(scored, arm)
		dShare, dShared := "—", "—"
		if hasBase && arm != "baseline" {
			dShare = fmt.Sprintf("%+.1f", s.MeanTemplateShare-base.MeanTemplateShare)
			dShared = fmt.Sprintf("%+.2f", s.MeanSharedPerPair-base.MeanSharedPerPair)
		}
		split := "n/a"
		if s.SplitTried > 0 {
			split = fmt.Sprintf("%d/%d", s.SplitOK, s.SplitTried)
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %s | %.0f | %.1f%% | %s | %.2f (%d) | %s | %.1f | %.1f | %d | %s |\n",
			arm, strings.Join(s.Models, ", "), s.Letters, s.Failed, s.NoBody, split, s.MeanWords, s.MeanTemplateShare, dShare,
			s.MeanSharedPerPair, s.Pairs, dShared, s.SentencesPerLetter, s.MeanLongestRun, s.WithOur, employerCounts(s.EmployerCounts))
	}
	b.WriteString("\n## Letters\n\n| arm | job | run | model | words | template share | split | employers named | longest copied run | \"our\" | note |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range scored {
		note := s.Err
		if note == "" && !s.BodyFound {
			note = "no body between the salutation and Sincerely,"
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %d | %.1f%% | %s | %s | %d: %s | %d | %s |\n", s.Arm, cell(s.Job), s.Run, s.Model, s.Words,
			s.TemplateShare, s.Split, cell(strings.Join(s.Employers, ", ")), s.LongestRun, cell(s.LongestRunText), s.Ours, cell(note))
	}
	return b.String()
}

func employerCounts(m map[string]int) string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = fmt.Sprintf("%s ×%d", cell(n), m[n])
	}
	return strings.Join(parts, ", ")
}

func cell(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "/"), "\n", " ") }

// matcher is Python's difflib.SequenceMatcher without a junk function:
// find_longest_match, get_matching_blocks and ratio, with the autojunk rule
// (elements of b making up more than 1% of a b of 200 or more are left out
// of the index, though a match can still extend over them).
type matcher[T comparable] struct {
	a, b []T
	b2j  map[T][]int
}

type block struct{ i, j, k int }

func newMatcher[T comparable](a, b []T, autojunk bool) *matcher[T] {
	m := &matcher[T]{a: a, b: b, b2j: map[T][]int{}}
	for j, x := range b {
		m.b2j[x] = append(m.b2j[x], j)
	}
	if n := len(b); autojunk && n >= 200 {
		ntest := n/100 + 1
		for x, idx := range m.b2j {
			if len(idx) > ntest {
				delete(m.b2j, x)
			}
		}
	}
	return m
}

func (m *matcher[T]) findLongestMatch(alo, ahi, blo, bhi int) (besti, bestj, bestsize int) {
	besti, bestj = alo, blo
	j2len := map[int]int{}
	for i := alo; i < ahi; i++ {
		next := map[int]int{}
		for _, j := range m.b2j[m.a[i]] {
			if j < blo {
				continue
			}
			if j >= bhi {
				break
			}
			k := j2len[j-1] + 1
			next[j] = k
			if k > bestsize {
				besti, bestj, bestsize = i-k+1, j-k+1, k
			}
		}
		j2len = next
	}
	for besti > alo && bestj > blo && m.a[besti-1] == m.b[bestj-1] {
		besti, bestj, bestsize = besti-1, bestj-1, bestsize+1
	}
	for besti+bestsize < ahi && bestj+bestsize < bhi && m.a[besti+bestsize] == m.b[bestj+bestsize] {
		bestsize++
	}
	return besti, bestj, bestsize
}

func (m *matcher[T]) matchingBlocks() []block {
	la, lb := len(m.a), len(m.b)
	queue := [][4]int{{0, la, 0, lb}}
	var found []block
	for len(queue) > 0 {
		q := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		alo, ahi, blo, bhi := q[0], q[1], q[2], q[3]
		i, j, k := m.findLongestMatch(alo, ahi, blo, bhi)
		if k == 0 {
			continue
		}
		found = append(found, block{i, j, k})
		if alo < i && blo < j {
			queue = append(queue, [4]int{alo, i, blo, j})
		}
		if i+k < ahi && j+k < bhi {
			queue = append(queue, [4]int{i + k, ahi, j + k, bhi})
		}
	}
	sort.Slice(found, func(x, y int) bool {
		if found[x].i != found[y].i {
			return found[x].i < found[y].i
		}
		if found[x].j != found[y].j {
			return found[x].j < found[y].j
		}
		return found[x].k < found[y].k
	})
	var out []block
	cur := block{}
	for _, b := range found {
		if cur.i+cur.k == b.i && cur.j+cur.k == b.j {
			cur.k += b.k
			continue
		}
		if cur.k > 0 {
			out = append(out, cur)
		}
		cur = b
	}
	if cur.k > 0 {
		out = append(out, cur)
	}
	return append(out, block{la, lb, 0})
}

func (m *matcher[T]) ratio() float64 {
	total := len(m.a) + len(m.b)
	if total == 0 {
		return 1
	}
	matches := 0
	for _, b := range m.matchingBlocks() {
		matches += b.k
	}
	return 2 * float64(matches) / float64(total)
}
