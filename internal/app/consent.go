package app

import (
	"context"
	"errors"
	"fmt"
)

// ConsentRequiredError means the cached content of one challenge version has not
// been accepted for execution yet (ADR-014).
//
// It is a refusal, not a failure: nothing was built, nothing ran, and no attempt
// was recorded. A front end turns it into a question; the answer is recorded with
// AcceptConsent and the operation is retried.
type ConsentRequiredError struct {
	Challenge string
	Version   string
	Language  string
	// Authors come from the cached manifest, the same bytes that will run. An
	// empty list is not hidden: the notice says the author is unknown.
	Authors []string
}

func (e *ConsentRequiredError) Error() string {
	return fmt.Sprintf("%s@%s has not been accepted for execution yet", e.Challenge, e.Version)
}

// AcceptConsent records that the user agreed to run this challenge version.
//
// Consent is keyed by (challenge, version) because packages are immutable: the
// pair names exactly the bytes that were reviewed. A new version asks again.
func (a *App) AcceptConsent(ctx context.Context, challengeID, version string) error {
	if challengeID == "" || version == "" {
		return errors.New("consent needs both a challenge and a version")
	}
	return a.Store.RecordConsent(ctx, challengeID, version, a.nowOr())
}

// ConsentAccepted reports whether this challenge version has been accepted.
func (a *App) ConsentAccepted(ctx context.Context, challengeID, version string) (bool, error) {
	return a.Store.HasConsent(ctx, challengeID, version)
}
