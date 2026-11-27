package cli

import (
	"testing"

	"github.com/4nddrs/pantheon/internal/testkit"
)

// testkitPublish writes a script-mode Go challenge plus a catalog, returning the
// catalog path.
func testkitPublish(root string) (string, error) {
	return testkit.Publish(root, testkit.GoScriptChallenge("fixture-challenge", "1.0.0"))
}

// testkitSolution is a correct implementation of the fixture challenge.
func testkitSolution() string { return testkit.SolutionGoScript }

var _ = testing.Short
