package challenge

import (
	"bytes"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/4nddrs/pantheon/assets"
)

var (
	schemaOnce sync.Once
	schema     *jsonschema.Schema
	schemaErr  error
)

// ManifestSchema returns the compiled Challenge Specification schema. It is
// compiled once; validation is pure afterwards.
func ManifestSchema() (*jsonschema.Schema, error) {
	schemaOnce.Do(func() {
		data, err := assets.ChallengeSchema()
		if err != nil {
			schemaErr = err
			return
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			schemaErr = err
			return
		}
		c := jsonschema.NewCompiler()
		c.AssertFormat()
		const name = "challenge.schema.json"
		if err := c.AddResource(name, doc); err != nil {
			schemaErr = err
			return
		}
		schema, schemaErr = c.Compile(name)
	})
	return schema, schemaErr
}
