package live_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/live"
)

// The fixtures in testdata/eval are synthetic letters (a made-up candidate,
// made-up companies) and a frozen copy of the built-in template. The
// numbers in expected.json are what the measuring script used for V3 fix
// F1 printed for them, so the Go port is held to that ruler (R96).
type evalExpected struct {
	Letters map[string]struct {
		Words int `json:"words"`
		Share int `json:"share"`
	} `json:"letters"`
	Pairs []struct {
		A, B   string
		Shared int `json:"shared"`
		Of     int `json:"of"`
	} `json:"pairs"`
}

func evalFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "eval", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func evalBody(t *testing.T, name string) string {
	t.Helper()
	body, ok := live.LetterBody(evalFile(t, name))
	if !ok {
		t.Fatalf("%s: no body between the salutation and Sincerely,", name)
	}
	return body
}

func expected(t *testing.T) evalExpected {
	t.Helper()
	var e evalExpected
	if err := json.Unmarshal([]byte(evalFile(t, "expected.json")), &e); err != nil {
		t.Fatal(err)
	}
	if len(e.Letters) < 5 || len(e.Pairs) < 10 {
		t.Fatalf("expected.json is incomplete: %d letters, %d pairs", len(e.Letters), len(e.Pairs))
	}
	return e
}

func TestR96_TemplateShareMatchesTheScript(t *testing.T) {
	tpl := live.TemplateBody(evalFile(t, "template.txt"))
	if strings.ContainsAny(tpl, "[]") || !strings.HasPrefix(tpl, "My name is and I write to you regarding ") ||
		!strings.HasSuffix(tpl, " I hope to hear from you soon!") {
		t.Errorf("the template's body is the text between its greeting and Sincerely, without placeholders; got %q", tpl)
	}
	for name, want := range expected(t).Letters {
		body := evalBody(t, name)
		if got := len(live.Words(body)); got != want.Words {
			t.Errorf("%s: %d body words, the script counts %d", name, got, want.Words)
		}
		if got := live.TemplateShare(body, tpl); math.Abs(got-float64(want.Share)) > 1 {
			t.Errorf("%s: template share %.1f%%, the script says %d%%", name, got, want.Share)
		}
	}
}

func TestR96_SharedSentenceVerdictsMatchTheScript(t *testing.T) {
	for _, p := range expected(t).Pairs {
		shared, of := live.SharedSentences(evalBody(t, p.A), evalBody(t, p.B))
		if shared != p.Shared || of != p.Of {
			t.Errorf("%s / %s: %d/%d sentences shared, the script says %d/%d", p.A, p.B, shared, of, p.Shared, p.Of)
		}
	}
}

// TestR96_SimilarityMatchesDifflib: the sentence similarity is Python's
// difflib ratio to the last digit, including its autojunk rule, which only
// strings of 200 or more characters reach.
func TestR96_SimilarityMatchesDifflib(t *testing.T) {
	pick := func(name, prefix string) string {
		for _, s := range live.Sentences(evalBody(t, name)) {
			if strings.HasPrefix(s, prefix) {
				return s
			}
		}
		t.Fatalf("%s has no sentence starting %q", name, prefix)
		return ""
	}
	cases := []struct {
		a, pa, b, pb string
		want         float64
	}{
		{"b_rewritten.txt", "That project taught me", "e_near.txt", "That project taught me", 0.7450199203187251},
		{"c_fresh.txt", "At Fabrikam Retail I automated", "e_near.txt", "That project taught me", 0.06535947712418301},
		{"b_rewritten.txt", "I would welcome the chance", "e_near.txt", "I would welcome a chance", 0.8117647058823529},
		{"a_template_heavy.txt", "My name is Alex Rivera", "d_short.txt", "My name is Alex Rivera", 0.8775510204081632},
	}
	for _, c := range cases {
		if got := live.Similarity(pick(c.a, c.pa), pick(c.b, c.pb)); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("Similarity(%s %q…, %s %q…) = %v, difflib says %v", c.a, c.pa, c.b, c.pb, got, c.want)
		}
	}
}

// TestR96_SentencesSplitLikeTheScript: sentences end at ".", "!" or "?"
// followed by white space, and only those of more than 4 words count.
func TestR96_SentencesSplitLikeTheScript(t *testing.T) {
	cases := map[string][]string{
		"One two three four. One two three four five. Yes!": {"One two three four five."},
		"Five words in this one! And five words in that one? Then  four words here. A last one with five.": {
			"Five words in this one!", "And five words in that one?", "A last one with five."},
		"No end mark at all in this text here": {"No end mark at all in this text here"},
		"Mr. Smith went to the shop.Then he left the place quietly. Done done done done done!": {
			"Smith went to the shop.Then he left the place quietly.", "Done done done done done!"},
	}
	for in, want := range cases {
		if got := live.Sentences(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Sentences(%q) = %q, the script gives %q", in, got, want)
		}
	}
}

func TestR96_EmployersNamedPerBody(t *testing.T) {
	employers := []string{"Contoso Freight", "Fabrikam Retail", "Litware, Inc.", "Tailspin"}
	cases := []struct {
		body string
		want []string
	}{
		{evalBody(t, "a_template_heavy.txt"), []string{"Contoso Freight", "Fabrikam Retail"}},
		{evalBody(t, "c_fresh.txt"), []string{"Contoso Freight", "Fabrikam Retail"}},
		// Case and a legal suffix don't matter; a longer word isn't the name.
		{"I led audits at LITWARE and at contoso freight. Tailspins aren't Tailspin's.", []string{"Contoso Freight", "Litware, Inc.", "Tailspin"}},
		{"At Contoso Freightways I learned a lot about Fabrikam Retailers.", []string{}},
	}
	for _, c := range cases {
		if got := live.EmployersNamed(c.body, employers); !reflect.DeepEqual(got, c.want) {
			t.Errorf("EmployersNamed(%.40q…) = %q, want %q", c.body, got, c.want)
		}
	}
}

func TestR96_LongestCopiedRun(t *testing.T) {
	desc := evalFile(t, "description.txt")
	cases := map[string]struct {
		n   int
		run string
	}{
		"a_template_heavy.txt": {4, "on time and complete."},
		"b_rewritten.txt":      {7, "that every order arrives on time and"},
		"c_fresh.txt":          {7, "northwind traders delivers groceries to 200 towns"},
		"d_short.txt":          {3, "on time and"},
	}
	for name, want := range cases {
		n, run := live.LongestCopiedRun(evalBody(t, name), desc)
		if n != want.n || run != want.run {
			t.Errorf("%s: longest copied run %d %q, want %d %q", name, n, run, want.n, want.run)
		}
	}
}

func TestR96_ArmsParsedAndUnknownArmRefused(t *testing.T) {
	cases := map[string][]string{
		"baseline,built,growth":     {"baseline", "built", "growth"},
		" Built , baseline,,built ": {"built", "baseline"},
		"":                          {"baseline", "built"},
	}
	for in, want := range cases {
		got, err := live.ParseArms(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ParseArms(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	// no-mandate-4 went with Strict Mandate 4 after run A (D132).
	for _, bad := range []string{"baseline,growthy", "current", "built;baseline", "no-mandate-4"} {
		got, err := live.ParseArms(bad)
		if err == nil {
			t.Errorf("ParseArms(%q) = %q, want an error", bad, got)
			continue
		}
		for _, known := range []string{"baseline", "built", "growth"} {
			if !strings.Contains(err.Error(), known) {
				t.Errorf("ParseArms(%q)'s error %q doesn't list the known arm %q", bad, err, known)
			}
		}
	}
	for in, want := range map[string]int{"": 6, "3": 3, " 12 ": 12} {
		if got, err := live.ParseRuns(in); err != nil || got != want {
			t.Errorf("ParseRuns(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"0", "-1", "six", "101"} {
		if _, err := live.ParseRuns(bad); err == nil {
			t.Errorf("ParseRuns(%q) accepted", bad)
		}
	}
}

// TestR96_ReportShowsEachArmBesideTheBaseline: the report's per-arm
// averages are what R90's margins compare (template share, shared
// sentences per pair of runs of the same job).
func TestR96_ReportShowsEachArmBesideTheBaseline(t *testing.T) {
	tpl := live.TemplateBody(evalFile(t, "template.txt"))
	desc := evalFile(t, "description.txt")
	employers := []string{"Contoso Freight", "Fabrikam Retail"}
	sample := func(arm, job string, run int, file, split string) live.Scored {
		return live.Score(live.Sample{Arm: arm, Job: job, Run: run, Model: "model-x", Text: evalFile(t, file), Split: split}, tpl, desc, employers)
	}
	scored := []live.Scored{
		sample("baseline", "J1", 1, "a_template_heavy.txt", ""),
		sample("baseline", "J1", 2, "d_short.txt", ""),
		sample("built", "J1", 1, "b_rewritten.txt", "ok"),
		sample("built", "J1", 2, "e_near.txt", "failed"),
		sample("built", "J2", 1, "c_fresh.txt", "ok"),
		// A draft that failed after its first reply didn't split still
		// counts in the split rate (R91's live check).
		{Sample: live.Sample{Arm: "built", Job: "J2", Run: 2, Err: "Gemini's letter didn't pass LeGaJ's checks twice", Split: "failed"}},
	}
	base := live.Summarize(scored, "baseline")
	built := live.Summarize(scored, "built")
	// Baseline: shares 55.2 and 17.4 (the script's 55% and 17%), one pair
	// sharing 3 sentences.
	if base.Letters != 2 || base.Pairs != 1 || base.MeanSharedPerPair != 3 || math.Abs(base.MeanTemplateShare-36.3) > 1 {
		t.Errorf("baseline summary = %+v", base)
	}
	// Built: three letters and one failure; J1's pair shares 5, J2 has no pair.
	if built.Letters != 3 || built.Failed != 1 || built.Pairs != 1 || built.MeanSharedPerPair != 5 || built.SplitOK != 2 || built.SplitTried != 4 {
		t.Errorf("built summary = %+v", built)
	}
	report := live.Report(scored, []string{"baseline", "built"})
	for _, want := range []string{"| baseline |", "| built |", "model-x", "didn't pass LeGaJ's checks twice", "2/4", "northwind traders delivers groceries to 200 towns"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
}

// TestR83_FocusArmsKnown: run B's focus arms, R83's own live check ("1
// role, emphasize current" and "2 roles, emphasize current"), are arms the
// harness knows.
// TestR95_StyleArmsKnown: run B measures each narrative style against
// the same session's Depth arm.
func TestR95_StyleArmsKnown(t *testing.T) {
	got, err := live.ParseArms("depth,Growth, bridge")
	if err != nil || !reflect.DeepEqual(got, []string{"depth", "growth", "bridge"}) {
		t.Fatalf("ParseArms = %q, %v", got, err)
	}
}

// TestR98_ModeArmsKnown: run B measures Strict, Loose and the note on a
// sample own template against V1's prompt on the same template.
func TestR98_ModeArmsKnown(t *testing.T) {
	got, err := live.ParseArms("baseline-own, Loose-Own,strict,NOTE")
	if err != nil || !reflect.DeepEqual(got, []string{"baseline-own", "loose-own", "strict", "note"}) {
		t.Fatalf("ParseArms = %q, %v", got, err)
	}
}

func TestR83_FocusArmsKnown(t *testing.T) {
	got, err := live.ParseArms("focus-1, FOCUS-2,baseline")
	if err != nil || !reflect.DeepEqual(got, []string{"focus-1", "focus-2", "baseline"}) {
		t.Fatalf("ParseArms = %q, %v", got, err)
	}
	if _, err := live.ParseArms("focus-3"); err == nil {
		t.Fatal("focus-3 isn't an arm: R83 asks about 1 and 2 roles")
	}
}
