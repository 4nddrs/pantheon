package challenge

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"gopkg.in/yaml.v3"

	"github.com/4nddrs/pantheon/internal/security"
)

// ManifestFile is the file name a manifest must have inside a package.
const ManifestFile = "challenge.yaml"

var printer = message.NewPrinter(language.English)

// Options controls semantic validation.
type Options struct {
	// Root is the package directory. When empty, only checks that do not need
	// the filesystem run.
	Root string
	// ExpectedID, when set, must equal the manifest id. Core sets it from the
	// directory name so identity cannot disagree with location.
	ExpectedID string
	// ExpectedVersion, when set, must equal the manifest version.
	ExpectedVersion string
}

// Parse decodes YAML and validates it against the published schema. Semantic
// checks that need a filesystem are not performed; use Validate for those.
func Parse(data []byte) (*Manifest, error) {
	var probe any
	if err := yaml.Unmarshal(data, &probe); err != nil {
		return nil, &ValidationError{Problems: []Problem{{Message: "invalid YAML: " + err.Error()}}}
	}
	if _, ok := probe.(map[string]any); !ok {
		return nil, &ValidationError{Problems: []Problem{{Message: "manifest must be a YAML mapping at the top level"}}}
	}

	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, &ValidationError{Problems: []Problem{{Message: "invalid manifest: " + err.Error()}}}
	}

	value, err := yamlToJSONValue(data)
	if err != nil {
		return nil, &ValidationError{Problems: []Problem{{Message: err.Error()}}}
	}

	schema, err := ManifestSchema()
	if err != nil {
		return nil, fmt.Errorf("compiling the manifest schema: %w", err)
	}
	if err := schema.Validate(value); err != nil {
		return nil, &ValidationError{Problems: schemaProblems(err)}
	}
	return &m, nil
}

// LoadFromDir reads and fully validates a challenge package directory whose
// name encodes its identity, as it does inside the cache.
func LoadFromDir(dir string) (*Manifest, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	return LoadFromDirAs(dir, Options{
		ExpectedID:      filepath.Base(filepath.Dir(abs)),
		ExpectedVersion: filepath.Base(abs),
	})
}

// LoadFromDirAs validates a package directory against an explicit identity.
//
// Installation needs this: the archive is extracted into a temporary directory
// whose name says nothing, and the identity comes from the catalog entry that was
// verified, not from a path.
func LoadFromDirAs(dir string, opts Options) (*Manifest, error) {
	path := filepath.Join(dir, ManifestFile)

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &ValidationError{Path: dir, Problems: []Problem{{Message: "missing " + ManifestFile}}}
		}
		return nil, err
	}

	m, err := Parse(data)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			ve.Path = path
		}
		return nil, err
	}

	opts.Root = dir
	if err := Validate(m, opts); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			ve.Path = path
		}
		return nil, err
	}
	return m, nil
}

// Validate applies the semantic rules that a JSON Schema cannot express. Every
// problem is collected so a contributor fixes the file once.
func Validate(m *Manifest, opts Options) error {
	if m == nil {
		return errors.New("nil manifest")
	}

	var problems []Problem
	add := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	if opts.ExpectedID != "" && m.ID != opts.ExpectedID {
		add("id", "id %q does not match its directory name %q", m.ID, opts.ExpectedID)
	}
	if opts.ExpectedVersion != "" && m.Version != opts.ExpectedVersion {
		add("version", "version %q does not match its directory name %q", m.Version, opts.ExpectedVersion)
	}
	if !IsSupportedSpec(m.SpecVersion) {
		add("spec_version", "%q is not supported by this build (supported: %s)", m.SpecVersion, SpecSupportList())
	}

	problems = append(problems, validateLanguages(m)...)

	if opts.Root != "" {
		problems = append(problems, validateFilesystem(m, opts.Root)...)
	}

	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

func validateLanguages(m *Manifest) []Problem {
	var problems []Problem
	seen := make(map[string]bool)

	for i, lang := range m.Languages {
		field := fmt.Sprintf("languages[%d]", i)

		if seen[lang.ID] {
			problems = append(problems, Problem{Field: field, Message: fmt.Sprintf("language %q is declared more than once", lang.ID)})
			continue
		}
		seen[lang.ID] = true

		// Spec 1.0 maps one language to exactly one runner. Keeping them equal
		// means a reader never consults a compatibility table.
		if lang.Runner != lang.ID {
			problems = append(problems, Problem{Field: field,
				Message: fmt.Sprintf("runner %q must equal language id %q in spec 1.0", lang.Runner, lang.ID)})
		}
		if lang.Starter == lang.Tests {
			problems = append(problems, Problem{Field: field, Message: "starter and tests must be different directories"})
		} else if nested(lang.Starter, lang.Tests) {
			problems = append(problems, Problem{Field: field, Message: "starter and tests must not be nested inside each other"})
		}
	}
	return problems
}

func validateFilesystem(m *Manifest, root string) []Problem {
	var problems []Problem
	add := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	checkMarkdown := func(field, rel string, required bool) {
		if rel == "" {
			if required {
				add(field, "is required but empty")
			}
			return
		}
		if !strings.HasSuffix(strings.ToLower(rel), ".md") {
			add(field, "must reference a Markdown file ending in .md")
			return
		}
		full, err := security.JoinWithin(root, rel)
		if err != nil {
			add(field, "%v", err)
			return
		}
		info, err := os.Stat(full)
		if err != nil {
			add(field, "references %q, which does not exist", rel)
			return
		}
		if info.IsDir() {
			add(field, "references %q, which is a directory", rel)
			return
		}
		if info.Size() == 0 {
			add(field, "references %q, which is empty", rel)
		}
	}

	checkMarkdown("instructions", m.Instructions, true)
	checkMarkdown("hints", m.Hints, false)

	for i, lang := range m.Languages {
		field := fmt.Sprintf("languages[%d]", i)
		for _, part := range []struct{ name, rel string }{
			{"starter", lang.Starter},
			{"tests", lang.Tests},
		} {
			full, err := security.JoinWithin(root, part.rel)
			if err != nil {
				add(field+"."+part.name, "%v", err)
				continue
			}
			ok, err := dirHasFiles(full)
			if err != nil {
				add(field+"."+part.name, "%q: %v", part.rel, err)
				continue
			}
			if !ok {
				add(field+"."+part.name, "%q does not exist or contains no files", part.rel)
			}
		}
	}

	problems = append(problems, checkTopLevel(root)...)

	if links, err := security.FindSymlinks(root); err != nil {
		add("", "cannot scan for symlinks: %v", err)
	} else if len(links) > 0 {
		add("", "symlinks are not allowed in a challenge package (found %s)", strings.Join(links, ", "))
	}

	return problems
}

// allowedTopLevelEntries is the package contract: anything else would ship
// without being described by the specification.
var allowedTopLevelEntries = map[string]bool{
	ManifestFile: true,
	"starter":    true,
	"tests":      true,
	"assets":     true,
}

var ignoredTopLevelEntries = map[string]bool{".DS_Store": true, ".git": true}

func checkTopLevel(root string) []Problem {
	entries, err := os.ReadDir(root)
	if err != nil {
		return []Problem{{Message: "cannot read package directory: " + err.Error()}}
	}

	var problems []Problem
	for _, entry := range entries {
		name := entry.Name()
		if ignoredTopLevelEntries[name] {
			continue
		}
		if allowedTopLevelEntries[name] || strings.HasSuffix(name, ".md") {
			continue
		}
		problems = append(problems, Problem{
			Message: fmt.Sprintf("%s: unexpected entry; allowed: %s, *.md, starter/, tests/, assets/",
				name, ManifestFile),
		})
	}
	return problems
}

func dirHasFiles(dir string) (bool, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("not a directory")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			return true, nil
		}
		if entry.IsDir() {
			if ok, err := dirHasFiles(filepath.Join(dir, entry.Name())); err != nil || ok {
				return ok, err
			}
		}
	}
	return false, nil
}

func nested(a, b string) bool {
	return a == b || strings.HasPrefix(b, a+"/") || strings.HasPrefix(a, b+"/")
}

// yamlToJSONValue normalises YAML into the JSON value model so the schema sees
// the same types a JSON consumer would.
func yamlToJSONValue(data []byte) (any, error) {
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	encoded, err := json.Marshal(normalize(raw))
	if err != nil {
		return nil, fmt.Errorf("manifest is not representable as JSON: %w", err)
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
}

func normalize(v any) any {
	switch typed := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[k] = normalize(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[fmt.Sprint(k)] = normalize(val)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, val := range typed {
			out[i] = normalize(val)
		}
		return out
	default:
		return v
	}
}

// schemaProblems flattens the validator's error tree into one problem per leaf.
func schemaProblems(err error) []Problem {
	ve, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return []Problem{{Message: err.Error()}}
	}

	var problems []Problem
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) > 0 {
			for _, cause := range e.Causes {
				walk(cause)
			}
			return
		}
		message := e.ErrorKind.LocalizedString(printer)
		problems = append(problems, Problem{Field: instancePath(e.InstanceLocation), Message: message})
	}
	walk(ve)

	if len(problems) == 0 {
		problems = append(problems, Problem{Message: err.Error()})
	}
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].Field < problems[j].Field })
	return problems
}

func instancePath(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	for _, part := range parts {
		if isNumeric(part) {
			b.WriteString("[" + part + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteString(".")
		}
		b.WriteString(part)
	}
	return b.String()
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
