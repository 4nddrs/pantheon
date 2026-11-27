package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// The schemas are copied verbatim from pantheon-challenges. Pinning their digests
// makes drift a build failure instead of a runtime mis-parse: Core must validate
// content against the contract it ships, and silently diverging copies would give
// two different definitions of "valid" (ADR-003).
const (
	challengeSchemaSHA256 = "47c1c775a68e90433c7d6d57b5a85f9a798912499205b76cef9fd4950c356602"
	catalogSchemaSHA256   = "ef9a0204ab067690bcaf3bf423ac8a99faa58f78086ea964e0972d6746521b78"
)

func digest(t *testing.T, name string, read func() ([]byte, error)) (string, int) {
	t.Helper()
	data, err := read()
	if err != nil {
		t.Fatalf("%s: reading embedded asset: %v", name, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), len(data)
}

func TestSchemaDigestsMatchTheContentRepository(t *testing.T) {
	cases := []struct {
		name string
		read func() ([]byte, error)
		want string
	}{
		{"challenge.schema.json", ChallengeSchema, challengeSchemaSHA256},
		{"catalog.schema.json", CatalogSchema, catalogSchemaSHA256},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, size := digest(t, c.name, c.read)
			if got != c.want {
				t.Fatalf("digest = %s, want %s\n"+
					"If the change is deliberate, copy the schema from pantheon-challenges and update the pin.",
					got, c.want)
			}
			if size < 500 {
				t.Errorf("schema looks truncated (%d bytes)", size)
			}
		})
	}
}
