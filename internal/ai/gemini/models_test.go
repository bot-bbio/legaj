package gemini_test

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/gemini"
	"github.com/bot-bbio/legaj/internal/apperr"
)

// listing builds a models.list page. Each name maps to its supported
// generation methods; nil means generateContent and countTokens.
func listing(t *testing.T, next string, models map[string][]string) string {
	t.Helper()
	var out []map[string]any
	for name, methods := range models {
		if methods == nil {
			methods = []string{"generateContent", "countTokens"}
		}
		out = append(out, map[string]any{"name": "models/" + name, "displayName": "Display " + name, "supportedGenerationMethods": methods})
	}
	body := map[string]any{"models": out}
	if next != "" {
		body["nextPageToken"] = next
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ids(models []ai.ModelInfo) []string {
	var out []string
	for _, m := range models {
		out = append(out, m.ID)
	}
	return out
}

// TestR67_ListModelsKeepsStableFlashModels: only stable Flash and Flash-Lite
// text models survive, Flash-Lite first, newest version first. Everything a
// listing can also hold (previews, experiments, image, speech, live and audio
// models, aliases that move, dated snapshots, other families, models without
// generateContent, malformed names) is dropped by one strict name pattern.
func TestR67_ListModelsKeepsStableFlashModels(t *testing.T) {
	h := newHarness(t, reply{status: 200, body: listing(t, "", map[string][]string{
		"gemini-2.5-flash":                     nil,
		"gemini-3.1-flash-lite":                nil,
		"gemini-2.5-flash-lite":                nil,
		"gemini-3.1-flash":                     nil,
		"gemini-10-flash-lite":                 nil, // versions compare as numbers, not text
		"gemini-2.5-pro":                       nil,
		"gemini-3.1-flash-preview-09-2026":     nil,
		"gemini-2.0-flash-exp":                 nil,
		"gemini-2.5-flash-image":               nil,
		"gemini-2.5-flash-preview-tts":         nil,
		"gemini-live-2.5-flash":                nil,
		"gemini-2.5-flash-native-audio-dialog": nil,
		"gemini-flash-latest":                  nil,
		"gemini-2.0-flash-001":                 nil,
		"text-embedding-004":                   {"embedContent"},
		"gemini-1.5-flash":                     {"countTokens"},
		"gemini-9-flash-lite; DROP":            nil,
	})})
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The seed first (D76), then Flash-Lite before Flash, newest first.
	want := []string{"gemini-3.1-flash-lite", "gemini-10-flash-lite", "gemini-2.5-flash-lite", "gemini-3.1-flash", "gemini-2.5-flash"}
	if got := ids(models); !slices.Equal(got, want) {
		t.Fatalf("models = %q\nwant      %q", got, want)
	}
	if models[0].DisplayName != "Display gemini-3.1-flash-lite" {
		t.Fatalf("display name = %q", models[0].DisplayName)
	}
}

// TestR67_ListModelsRequest: a GET to models.list, the key in the header
// only, every page followed, and a repeated page token can't loop forever.
func TestR67_ListModelsRequest(t *testing.T) {
	h := newHarness(t,
		reply{status: 200, body: listing(t, "p2", map[string][]string{"gemini-3.1-flash-lite": nil})},
		reply{status: 200, body: listing(t, "p2", map[string][]string{"gemini-3.1-flash": nil})},
	)
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(models); !slices.Equal(got, []string{"gemini-3.1-flash-lite", "gemini-3.1-flash"}) {
		t.Fatalf("models = %q", got)
	}
	if len(h.tr.requests) != 2 {
		t.Fatalf("%d requests, want 2 (the repeated token stops the walk)", len(h.tr.requests))
	}
	first, second := h.tr.requests[0], h.tr.requests[1]
	if first.Method != "GET" || first.URL.Path != "/v1beta/models" || first.URL.Query().Get("pageToken") != "" {
		t.Fatalf("first request = %s %s", first.Method, first.URL)
	}
	if second.URL.Query().Get("pageToken") != "p2" {
		t.Fatalf("second request = %s", second.URL)
	}
	for _, r := range h.tr.requests {
		if r.Header.Get("x-goog-api-key") != sentinelKey {
			t.Fatal("key not sent in the header")
		}
		if u, _ := url.QueryUnescape(r.URL.String()); strings.Contains(u, sentinelKey) {
			t.Fatal("key leaked into the URL")
		}
	}
	leaks(t, "AI call log", h.log.String())
}

// TestR67_ListModelsErrorsMapped: listing errors carry the same honest
// messages as any Gemini call (R63), except a 404: no model was selected, so
// the listing says its own list is missing (gate V3-1 CR8).
func TestR67_ListModelsErrorsMapped(t *testing.T) {
	h := newHarness(t, reply{status: 400, body: errBody(400, "INVALID_ARGUMENT", "API key not valid.", "API_KEY_INVALID")})
	if _, err := h.client.ListModels(context.Background()); apperr.CodeOf(err) != apperr.CodeAIKeyRejected {
		t.Fatalf("err = %v, want key rejected", err)
	}

	h = newHarness(t, reply{status: 404, body: errBody(404, "NOT_FOUND", "x", "")})
	_, err := h.client.ListModels(context.Background())
	if apperr.CodeOf(err) != apperr.CodeAIUnavailable || strings.Contains(err.Error(), "selected") {
		t.Fatalf("404: got %q %q, want unavailable with the listing's own message", apperr.CodeOf(err), err.Error())
	}

	// The key check still wins over the listing's 404 wording (gate V3-1 r2).
	h = newHarness(t, reply{status: 404, body: errBody(404, "NOT_FOUND", "x", "API_KEY_INVALID")})
	if _, err := h.client.ListModels(context.Background()); apperr.CodeOf(err) != apperr.CodeAIKeyRejected {
		t.Fatalf("404 with a bad key: err = %v, want key rejected", err)
	}
}

// TestR67_ListModelsFailsFastOnQuota: a listing that hits the quota isn't
// retried (it would wait up to a minute per try); the caller falls back to
// the list it has (gate V3-1 r2).
func TestR67_ListModelsFailsFastOnQuota(t *testing.T) {
	h := newHarness(t,
		reply{status: 429, body: errBody(429, "RESOURCE_EXHAUSTED", "quota", ""), headers: map[string]string{"Retry-After": "60"}},
		reply{status: 200, body: listing(t, "", map[string][]string{"gemini-3.1-flash-lite": nil})},
	)
	if _, err := h.client.ListModels(context.Background()); apperr.CodeOf(err) != apperr.CodeAIRateLimited {
		t.Fatalf("err = %v, want rate limited", err)
	}
	if len(h.tr.requests) != 1 || len(h.sleeps) != 0 {
		t.Fatalf("%d requests, %d waits: want one request, no wait", len(h.tr.requests), len(h.sleeps))
	}
}

// TestR67_ListModelsRetriesTransientErrors: a 503 or a dropped connection on
// the listing is retried like a generation call, so one blip doesn't send
// the app to its fallback list (gate V3-1 CR8).
func TestR67_ListModelsRetriesTransientErrors(t *testing.T) {
	h := newHarness(t,
		reply{status: 503, body: errBody(503, "UNAVAILABLE", "overloaded", "")},
		reply{status: 200, body: listing(t, "", map[string][]string{"gemini-3.1-flash-lite": nil})},
	)
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if got := ids(models); !slices.Equal(got, []string{"gemini-3.1-flash-lite"}) {
		t.Fatalf("models = %q", got)
	}
	if len(h.tr.requests) != 2 || len(h.sleeps) != 1 {
		t.Fatalf("%d requests, %d waits: want one retry after a wait", len(h.tr.requests), len(h.sleeps))
	}

	var replies []reply
	for range 10 {
		replies = append(replies, reply{status: 503, body: errBody(503, "UNAVAILABLE", "overloaded", "")})
	}
	h = newHarness(t, replies...)
	if _, err := h.client.ListModels(context.Background()); apperr.CodeOf(err) != apperr.CodeAIUnavailable {
		t.Fatalf("persistent 503: err = %v", err)
	}
	// Fewer tries than a generation call: the listing has a fallback, and a
	// Settings refresh shouldn't spin for minutes (gate V3-1 r2).
	if n := len(h.tr.requests); n != gemini.ListAttempts {
		t.Fatalf("%d requests, want %d", n, gemini.ListAttempts)
	}
}

// TestR67_ListedDisplayNamesCleaned: display names come from the network and
// are shown in Settings, so control and format characters go (C0, C1,
// bidi overrides, zero-width, line separators: they can reverse or hide
// text), long ones are cut, and an empty one falls back to the ID.
func TestR67_ListedDisplayNamesCleaned(t *testing.T) {
	// Built from code points so no invisible character sits in this file.
	invisible := string([]rune{0x202E, 0x200B, 0x0085, 0x2028, 0x2066, 0xFEFF})
	body, _ := json.Marshal(map[string]any{"models": []any{
		map[string]any{"name": "models/gemini-2.0-flash-lite", "displayName": "Gemini" + invisible + " Lite", "supportedGenerationMethods": []string{"generateContent"}},
		map[string]any{"name": "models/gemini-3.1-flash-lite", "displayName": "Gemini\n3.1\x07 Flash-Lite", "supportedGenerationMethods": []string{"generateContent"}},
		map[string]any{"name": "models/gemini-3.1-flash", "displayName": strings.Repeat("Ł", 200), "supportedGenerationMethods": []string{"generateContent"}},
		map[string]any{"name": "models/gemini-2.5-flash", "displayName": "  ", "supportedGenerationMethods": []string{"generateContent"}},
	}})
	h := newHarness(t, reply{status: 200, body: string(body)})
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range models {
		got[m.ID] = m.DisplayName
	}
	if got["gemini-3.1-flash-lite"] != "Gemini3.1 Flash-Lite" {
		t.Errorf("control characters kept: %q", got["gemini-3.1-flash-lite"])
	}
	if got["gemini-2.0-flash-lite"] != "Gemini Lite" {
		t.Errorf("format characters kept: %+q", got["gemini-2.0-flash-lite"])
	}
	if n := len([]rune(got["gemini-3.1-flash"])); n != 80 {
		t.Errorf("long name is %d runes, want 80", n)
	}
	if got["gemini-2.5-flash"] != "gemini-2.5-flash" {
		t.Errorf("empty name = %q, want the ID", got["gemini-2.5-flash"])
	}
}

// TestR67_RealListingOrder: the eligible models a real key listed in the
// live run of 2026-12-21 (item 2; only the eligible part was recorded),
// sent in random order, come back in Automatic order: the seed first
// (D76), then Flash-Lite before Flash, newest first.
func TestR67_RealListingOrder(t *testing.T) {
	recorded := []string{
		"gemini-3.1-flash-lite", "gemini-3.5-flash-lite", "gemini-2.5-flash-lite",
		"gemini-3.8-flash", "gemini-3.7-flash", "gemini-3.6-flash", "gemini-3.5-flash", "gemini-2.5-flash",
	}
	page := map[string][]string{}
	for _, id := range recorded {
		page[id] = nil // listing() walks a map, so the order sent is random
	}
	h := newHarness(t, reply{status: 200, body: listing(t, "", page)})
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(models); !slices.Equal(got, recorded) {
		t.Fatalf("models = %q\nwant      %q", got, recorded)
	}
}

// TestD76_AutomaticTriesTheSeedFirst: given a listing with the seed and
// newer Flash-Lite models, the seed comes first and the rest keep R67's
// order.
func TestD76_AutomaticTriesTheSeedFirst(t *testing.T) {
	page := map[string][]string{gemini.DefaultModel: nil}
	for _, id := range []string{"gemini-9-flash-lite", "gemini-4-flash-lite", "gemini-9-flash"} {
		page[id] = nil
	}
	h := newHarness(t, reply{status: 200, body: listing(t, "", page)})
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{gemini.DefaultModel, "gemini-9-flash-lite", "gemini-4-flash-lite", "gemini-9-flash"}
	if got := ids(models); !slices.Equal(got, want) {
		t.Fatalf("models = %q\nwant      %q", got, want)
	}
}

// TestD76_SeedMissingFallsThroughToR67Order: once Google retires the seed,
// the listing alone decides, with no error.
func TestD76_SeedMissingFallsThroughToR67Order(t *testing.T) {
	h := newHarness(t, reply{status: 200, body: listing(t, "", map[string][]string{
		"gemini-9-flash": nil, "gemini-4-flash-lite": nil, "gemini-9-flash-lite": nil,
	})})
	models, err := h.client.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"gemini-9-flash-lite", "gemini-4-flash-lite", "gemini-9-flash"}
	if got := ids(models); !slices.Equal(got, want) {
		t.Fatalf("models = %q\nwant      %q", got, want)
	}
}

// TestR67_Eligible: the name rule the model cache checks IDs read back from
// disk with, the same one the listing filters by.
func TestR67_Eligible(t *testing.T) {
	for id, want := range map[string]bool{
		"gemini-3.5-flash-lite":            true,
		"gemini-2.5-flash":                 true,
		"gemini-10-flash":                  true,
		"gemini-3.1-flash-preview-09-2026": false,
		"gemini-flash-latest":              false,
		"gemini-2.5-pro":                   false,
		"gemini-2.0-flash-001":             false,
		"models/gemini-2.5-flash":          false,
		"gemini-2.5-flash ":                false,
		"":                                 false,
	} {
		if got := gemini.Eligible(id); got != want {
			t.Errorf("Eligible(%q) = %v, want %v", id, got, want)
		}
	}
}

// TestR67_SeedIsTheDefault: the built-in fallback, used when listing fails,
// is the one model ID LeGaJ ships with.
func TestR67_SeedIsTheDefault(t *testing.T) {
	if !slices.Equal(gemini.SeedModels(), []string{gemini.DefaultModel}) {
		t.Fatalf("seed = %q", gemini.SeedModels())
	}
}
