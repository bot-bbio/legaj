package letters

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// outputSchema is the drafting answer. Exactly three "why" options; Gemini
// strips minLength/maxLength, so ai.ValidateJSON enforces them client-side.
const outputSchema = `{
  "type": "object",
  "properties": {
    "salutation": {"type": "string", "minLength": 1, "maxLength": 120},
    "opening":    {"type": "string", "minLength": 1, "maxLength": 1200},
    "whyOptions": {"type": "array", "minItems": 3, "maxItems": 3,
                   "items": {"type": "string", "minLength": 1, "maxLength": 1200}},
    "body":       {"type": "array", "minItems": 1, "maxItems": 3,
                   "items": {"type": "string", "minLength": 1, "maxLength": 1500}},
    "closing":    {"type": "string", "minLength": 1, "maxLength": 800},
    "signOff":    {"type": "string", "minLength": 1, "maxLength": 60}
  },
  "required": ["salutation", "opening", "whyOptions", "body", "closing", "signOff"],
  "additionalProperties": false
}`

// answer is the model's reply, as the schema describes it.
type answer struct {
	Salutation string   `json:"salutation"`
	Opening    string   `json:"opening"`
	WhyOptions []string `json:"whyOptions"`
	Body       []string `json:"body"`
	Closing    string   `json:"closing"`
	SignOff    string   `json:"signOff"`
}

func decodeAnswer(text string) (answer, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	var a answer
	if err := dec.Decode(&a); err != nil {
		return answer{}, errors.New("the answer was not the expected JSON")
	}
	return a, nil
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

// check rejects drafts with placeholders, that never name the company
// they're for, or that name another company from the pipeline (a letter
// written for the wrong company, R21). It returns a reason suitable for the
// retry note, or "" when the draft is acceptable.
func check(a answer, app store.Application, p profile.Profile, rule CompanyRule) string {
	company := app.Company
	all := append([]string{a.Salutation, a.Opening, a.Closing, a.SignOff}, append(a.WhyOptions, a.Body...)...)
	for _, s := range all {
		if m := placeholder.FindString(s); m != "" {
			return "it contained the placeholder " + strconvQuote(m) + "."
		}
		if reason := checkRules(s, app); reason != "" {
			return reason
		}
	}
	if reason := checkSignOff(a.SignOff, p); reason != "" {
		return reason
	}
	if company = strings.TrimSpace(company); company != "" {
		if !rule.Names(strings.Join(append([]string{a.Opening}, a.WhyOptions...), "\n")) {
			return "it never named the company " + strconvQuote(company) + " in the opening or the why paragraphs."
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
// letter to LinkedIn or Indeed itself may name it.
func checkRules(s string, app store.Application) string {
	for _, m := range sourceRE.FindAllString(s, -1) {
		if !strings.Contains(squash(app.Company), sourceWord(m)) {
			return "it said where the job was listed (" + strconvQuote(m) + "); a letter never names the job board or site."
		}
	}
	if emailRE.MatchString(s) {
		return "it included an email address; contact details are in the letter's header, not its text."
	}
	if strings.Contains(s, "|") {
		return "it copied a \"|\" from the job title; call the role " + strconvQuote(CleanRole(app.Role)) + "."
	}
	return ""
}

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
