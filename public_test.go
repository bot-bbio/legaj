package main

import (
	"log/slog"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// TestR63_UnexplainedRejectionLoggedAsError: a request Gemini refuses for no
// reason it names is "most likely a LeGaJ bug" (R63), so it's logged at
// Error, like V2's internal errors, where log triage looks. The user's own
// mistakes and states they can fix stay at Info (gate V3-1 CR3).
func TestR63_UnexplainedRejectionLoggedAsError(t *testing.T) {
	for code, want := range map[apperr.Code]slog.Level{
		apperr.CodeAIRequestRejected: slog.LevelError,
		apperr.CodeInternal:          slog.LevelError,
		apperr.CodeStorage:           slog.LevelError,
		apperr.CodeAIUnavailable:     slog.LevelError,
		apperr.CodeInvalid:           slog.LevelInfo,
		apperr.CodeAIKeyRejected:     slog.LevelInfo,
		apperr.CodeAIBilling:         slog.LevelInfo,
		apperr.CodeAIRateLimited:     slog.LevelInfo,
	} {
		if got := failureLevel(code); got != want {
			t.Errorf("failureLevel(%s) = %s, want %s", code, got, want)
		}
	}
}
