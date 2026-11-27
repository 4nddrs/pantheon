// Package assets embeds the published contract files Core validates against.
//
// Core ships its own copy of the JSON Schemas rather than fetching them. The
// digest of each copy is pinned by a test, so drift between this repository and
// the content repository is a build failure rather than a runtime surprise.
package assets

import (
	"embed"
	"fmt"
)

//go:embed schemas/challenge.schema.json schemas/catalog.schema.json
var files embed.FS

// ChallengeSchema returns the Challenge Specification manifest schema.
func ChallengeSchema() ([]byte, error) {
	return read("schemas/challenge.schema.json")
}

// CatalogSchema returns the catalog schema.
func CatalogSchema() ([]byte, error) {
	return read("schemas/catalog.schema.json")
}

func read(name string) ([]byte, error) {
	data, err := files.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("embedded asset %s: %w", name, err)
	}
	return data, nil
}
