package resume

import (
	"bytes"

	"github.com/bot-bbio/legaj/internal/ai"
)

// readSchema is the shape of a resume read (R8, R60). It has no size
// limits: with nested count and length limits Gemini refuses every request
// ("too many states for serving", D57, confirmed by the live run of
// 2026-12-21). The reply is checked against this shape as a whole; the
// limits are then applied field by field (R62), so one over-long bullet
// or a 21st job costs only that bullet or that job, never the whole read.
// Date formats and ranges are checked in Go.
const readSchema = `{
  "type": "object",
  "properties": {
    "fullName": {"type": "string"},
    "email":    {"type": "string"},
    "phone":    {"type": "string"},
    "location": {"type": "string"},
    "headline": {"type": "string"},
    "summary":  {"type": "string"},
    "links": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "label": {"type": "string"},
          "url":   {"type": "string"}
        },
        "required": ["label", "url"],
        "additionalProperties": false
      }
    },
    "experiences": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "company":  {"type": "string"},
          "title":    {"type": "string"},
          "location": {"type": "string"},
          "start":    {"type": "string", "description": "YYYY-MM, YYYY, or empty"},
          "end":      {"type": "string", "description": "YYYY-MM, YYYY, or empty when current or unknown"},
          "current":  {"type": "boolean"},
          "bullets":  {"type": "array", "items": {"type": "string"}},
          "tags":     {"type": "array", "items": {"type": "string"}, "description": "up to 2 kinds of work, such as Sales or Research"}
        },
        "required": ["company", "title", "location", "start", "end", "current", "bullets", "tags"],
        "additionalProperties": false
      }
    },
    "education": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "school":   {"type": "string"},
          "degree":   {"type": "string"},
          "field":    {"type": "string"},
          "location": {"type": "string"},
          "start":    {"type": "string"},
          "end":      {"type": "string"},
          "gpa":      {"type": "string", "description": "as written, or empty"},
          "details":  {"type": "string"}
        },
        "required": ["school", "degree", "field", "location", "start", "end", "gpa", "details"],
        "additionalProperties": false
      }
    },
    "projects": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "name":         {"type": "string"},
          "description":  {"type": "string"},
          "technologies": {"type": "array", "items": {"type": "string"}},
          "link":         {"type": "string"},
          "details":      {"type": "array", "items": {"type": "string"}}
        },
        "required": ["name", "description", "technologies", "link", "details"],
        "additionalProperties": false
      }
    },
    "research": {
      "type": "array",
      "description": "research work: a thesis, a study, lab or field work",
      "items": {
        "type": "object",
        "properties": {
          "name":         {"type": "string"},
          "description":  {"type": "string"},
          "technologies": {"type": "array", "items": {"type": "string"}},
          "link":         {"type": "string"},
          "details":      {"type": "array", "items": {"type": "string"}}
        },
        "required": ["name", "description", "technologies", "link", "details"],
        "additionalProperties": false
      }
    },
    "skills": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "category": {"type": "string"},
          "items":    {"type": "array", "items": {"type": "string"}}
        },
        "required": ["category", "items"],
        "additionalProperties": false
      }
    },
    "sections": {
      "type": "array",
      "description": "other titled lists: certifications, awards, languages, publications",
      "items": {
        "type": "object",
        "properties": {
          "title": {"type": "string"},
          "items": {"type": "array", "items": {"type": "string"}}
        },
        "required": ["title", "items"],
        "additionalProperties": false
      }
    }
  },
  "required": ["fullName", "email", "phone", "location", "headline", "summary", "links", "experiences", "education", "projects", "research", "skills", "sections"],
  "additionalProperties": false
}`

// sentSchema is readSchema as sent, built once. StripLimits keeps it free
// of size limits even if one is added to readSchema by mistake (D57).
var sentSchema = func() []byte {
	b, err := ai.StripLimits([]byte(readSchema))
	if err != nil {
		panic("resume: readSchema: " + err.Error()) // a constant: caught by any test
	}
	return b
}()

// Schema returns the response schema sent with every resume read. The live
// suite sends it on its own to tell a rejected schema from a rejected file
// (D57).
func Schema() []byte { return bytes.Clone(sentSchema) }

// The model's answer, as the schema describes it.
type (
	modelLink struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	}
	modelExperience struct {
		Company  string   `json:"company"`
		Title    string   `json:"title"`
		Location string   `json:"location"`
		Start    string   `json:"start"`
		End      string   `json:"end"`
		Current  bool     `json:"current"`
		Bullets  []string `json:"bullets"`
		Tags     []string `json:"tags"`
	}
	modelEducation struct {
		School   string `json:"school"`
		Degree   string `json:"degree"`
		Field    string `json:"field"`
		Location string `json:"location"`
		Start    string `json:"start"`
		End      string `json:"end"`
		GPA      string `json:"gpa"`
		Details  string `json:"details"`
	}
	modelProject struct {
		Name         string   `json:"name"`
		Description  string   `json:"description"`
		Technologies []string `json:"technologies"`
		Link         string   `json:"link"`
		Details      []string `json:"details"`
	}
	modelSkillGroup struct {
		Category string   `json:"category"`
		Items    []string `json:"items"`
	}
	modelSection struct {
		Title string   `json:"title"`
		Items []string `json:"items"`
	}
	modelProfile struct {
		FullName    string            `json:"fullName"`
		Email       string            `json:"email"`
		Phone       string            `json:"phone"`
		Location    string            `json:"location"`
		Headline    string            `json:"headline"`
		Summary     string            `json:"summary"`
		Links       []modelLink       `json:"links"`
		Experiences []modelExperience `json:"experiences"`
		Education   []modelEducation  `json:"education"`
		Projects    []modelProject    `json:"projects"`
		Research    []modelProject    `json:"research"` // a project's shape (R93)
		Skills      []modelSkillGroup `json:"skills"`
		Sections    []modelSection    `json:"sections"`
	}
)
