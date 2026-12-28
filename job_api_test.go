package main

import (
	"context"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/pipeline"
)

// TestR51_JobDetailsThroughTheBindings: the job page reads a job in full
// and saves its Details form; a duplicate link names the other row, and a
// bad link is refused with a reason.

// strp is a pointer to s, for an edit's sent fields.
func strp(s string) *string { return &s }

func TestR51_JobDetailsThroughTheBindings(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	_, svc, _ := app.services()
	paste := func(url, company string) int64 {
		t.Helper()
		res, err := svc.Pipeline.PasteJob(context.Background(), pipeline.PasteInput{
			URL: url, Company: company, Role: "Dev", Description: "Build things at " + company + ".",
		})
		if err != nil {
			t.Fatal(err)
		}
		return res.ID
	}
	acme := paste("https://jobs.example/1", "Acme")
	globex := paste("https://jobs.example/2", "Globex")
	api := &PipelineAPI{app: app}

	got, err := api.GetApplication(globex)
	if err != nil || got.Row.Company != "Globex" || got.Description != "Build things at Globex." {
		t.Fatalf("GetApplication = %+v, %v", got, err)
	}

	saved, err := api.UpdateApplication(globex, pipeline.Edit{Company: strp("Globex Corp"), Role: strp("Dev"), URL: strp("https://jobs.example/2"), Notes: strp("Call Ana.")})
	if err != nil || saved.DuplicateOf != 0 {
		t.Fatalf("UpdateApplication = %+v, %v", saved, err)
	}
	if saved.Detail.Row.Company != "Globex Corp" || saved.Detail.Notes != "Call Ana." || saved.Detail.Description != "Build things at Globex." {
		t.Fatalf("saved detail = %+v", saved.Detail)
	}

	dup, err := api.UpdateApplication(globex, pipeline.Edit{Company: strp("Globex Corp"), Role: strp("Dev"), URL: strp("https://jobs.example/1?utm_source=mail")})
	if err != nil || dup.DuplicateOf != acme {
		t.Fatalf("duplicate link: %+v, %v; want row %d offered", dup, err, acme)
	}

	_, err = api.UpdateApplication(globex, pipeline.Edit{Company: strp("Globex Corp"), Role: strp("Dev"), URL: strp("javascript:alert(1)")})
	if apperr.CodeOf(err) != apperr.CodeInvalid || apperr.UserMessage(err) == "" {
		t.Fatalf("bad link: err = %v, want an invalid error with a message", err)
	}
	if _, err := api.GetApplication(9999); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("missing row: err = %v, want not found", err)
	}
}
