//go:build live

package live_test

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestLive_FollowupGuide (R69, R87): "Guide it" on the synthetic job's
// applied nudge, with the premade direction "Keep it short". The rewrite
// passes LeGaJ's checks, opens with "Hi", never says "Dear", and is stored
// with the model that wrote it.
func TestLive_FollowupGuide(t *testing.T) {
	provider := liveClient(t)
	w := newWriting(t, provider)
	ctx := liveCtx(t)
	id := w.job(t)
	// Applied, so the nudge's {days_since} is filled: Guide it refuses a
	// draft with a placeholder left.
	if err := w.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := w.machine.Transition(ctx, tx, id, store.StageApplied, "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := followups.NewService(followups.Config{
		DB: w.db, Bus: w.bus, Now: time.Now, Profile: w.profile, AI: provider,
		Model: func(context.Context) string { return liveModel() },
	})
	d, err := svc.Draft(ctx, followups.KindAppliedNudge, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := followups.DraftInput{Kind: d.Kind, AppID: d.AppID, RoundID: d.RoundID, To: d.To, Subject: d.Subject, Body: d.Body, Due: d.Due, Model: d.Model}
	got, err := svc.Guide(ctx, in, "Keep it short")
	if err != nil {
		explain(t, "guiding a follow-up", err)
	}
	t.Logf("model %s\nsubject: %s\n%s", got.Model, got.Subject, got.Body)
	if !strings.HasPrefix(got.Body, "Hi") {
		t.Errorf("the rewrite opens %q, want \"Hi\"", strings.SplitN(got.Body, "\n", 2)[0])
	}
	if regexp.MustCompile(`(?i)\bdear\b`).MatchString(got.Subject + "\n" + got.Body) {
		t.Errorf("the rewrite says Dear:\n%s", got.Body)
	}
	if got.Model == "" {
		t.Error("the rewrite's model wasn't recorded (R68)")
	}
}
