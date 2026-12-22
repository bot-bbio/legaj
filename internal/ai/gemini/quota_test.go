package gemini_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
)

// quota429 is a 429 reply with a body from testdata. Those bodies are built
// from Google's documented error format (google.rpc.QuotaFailure,
// google.rpc.RetryInfo); no real one has been recorded yet. Replace them
// with responses captured in item 43's live run.
func quota429(t *testing.T, file string) reply {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: 429, body: string(body)}
}

// TestR68_429IsNotRetriedOnTheSameModel: a quota error comes back at once,
// so the chain can move to the next model; waiting here first would only
// spend time on a model that's out of quota.
func TestR68_429IsNotRetriedOnTheSameModel(t *testing.T) {
	h := newHarness(t, quota429(t, "429-minute.json"), reply{status: 200, body: okBody("too late")})
	_, err := h.client.Generate(context.Background(), textRequest())
	if apperr.CodeOf(err) != apperr.CodeAIRateLimited {
		t.Fatalf("code = %q (err %v), want rate limited", apperr.CodeOf(err), err)
	}
	if len(h.tr.requests) != 1 || len(h.sleeps) != 0 {
		t.Fatalf("%d requests, %d waits: want one request and no wait", len(h.tr.requests), len(h.sleeps))
	}
}

// TestR68_QuotaReadFromTheDetails: whether a daily quota ran out comes from
// the QuotaFailure quota ID, and the wait from RetryInfo. The message text
// is never read for either.
func TestR68_QuotaReadFromTheDetails(t *testing.T) {
	cases := []struct {
		name  string
		rp    reply
		daily bool
		delay time.Duration
	}{
		{"daily", quota429(t, "429-daily.json"), true, 41 * time.Second},
		{"per minute", quota429(t, "429-minute.json"), false, 38 * time.Second},
		{"no details", reply{status: 429, body: errBody(429, "RESOURCE_EXHAUSTED", "You exceeded your quota PerDay", "")}, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, c.rp)
			_, err := h.client.Generate(context.Background(), textRequest())
			var q ai.QuotaReset
			if !errors.As(err, &q) {
				t.Fatalf("err %v carries no quota details", err)
			}
			if daily, delay := q.Quota(); daily != c.daily || delay != c.delay {
				t.Fatalf("Quota() = %v, %v; want %v, %v", daily, delay, c.daily, c.delay)
			}
		})
	}
}

// TestR68_QuotaIDsAreCodesOnly: a quota ID is kept only when it looks like
// Google's identifiers, so nothing else from the body reaches the error or
// the log.
func TestR68_QuotaIDsAreCodesOnly(t *testing.T) {
	body := strings.Replace(quota429(t, "429-daily.json").body,
		`"GenerateRequestsPerDayPerProjectPerModel-FreeTier"`, `"PerDay: `+sentinelPrompt+`"`, 1)
	h := newHarness(t, reply{status: 429, body: body})
	_, err := h.client.Generate(context.Background(), textRequest())
	var q ai.QuotaReset
	if !errors.As(err, &q) {
		t.Fatalf("err %v carries no quota details", err)
	}
	if daily, _ := q.Quota(); daily {
		t.Fatal("a quota ID that isn't an identifier was read")
	}
	var cause *apperr.Error
	if !errors.As(err, &cause) || strings.Contains(errors.Unwrap(cause).Error(), sentinelPrompt) {
		t.Fatalf("the cause carries body text: %v", errors.Unwrap(cause))
	}
	leaks(t, "AI call log", h.log.String())
}
