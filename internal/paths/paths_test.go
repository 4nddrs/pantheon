package paths

import (
	"path/filepath"
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestResolveLinuxUsesXDG(t *testing.T) {
	home := "/home/tester"
	got, err := ResolveFor("linux", env(map[string]string{
		"XDG_DATA_HOME":   "/xdg/data",
		"XDG_CONFIG_HOME": "/xdg/config",
		"XDG_CACHE_HOME":  "/xdg/cache",
	}), home)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]string{
		"data":   "/xdg/data/pantheon",
		"config": "/xdg/config/pantheon",
		"cache":  "/xdg/cache/pantheon",
	}
	actual := map[string]string{"data": got.Data, "config": got.Config, "cache": got.Cache}
	for key, want := range cases {
		if filepath.ToSlash(actual[key]) != want {
			t.Errorf("%s = %q, want %q", key, actual[key], want)
		}
	}
}

func TestResolveLinuxFallsBackToHomeDefaults(t *testing.T) {
	got, err := ResolveFor("linux", env(map[string]string{}), "/home/tester")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(got.Data) != "/home/tester/.local/share/pantheon" {
		t.Errorf("data = %q", got.Data)
	}
	if filepath.ToSlash(got.Config) != "/home/tester/.config/pantheon" {
		t.Errorf("config = %q", got.Config)
	}
	if filepath.ToSlash(got.Cache) != "/home/tester/.cache/pantheon" {
		t.Errorf("cache = %q", got.Cache)
	}
}

func TestResolveLinuxIgnoresRelativeXDG(t *testing.T) {
	// A relative XDG value is invalid per the specification and must not resolve
	// against the working directory.
	got, err := ResolveFor("linux", env(map[string]string{"XDG_DATA_HOME": "relative/path"}), "/home/tester")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(got.Data) != "/home/tester/.local/share/pantheon" {
		t.Errorf("data = %q, want the home fallback", got.Data)
	}
}

func TestResolveDarwinUsesApplicationSupport(t *testing.T) {
	got, err := ResolveFor("darwin", env(nil), "/Users/tester")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(got.Data) != "/Users/tester/Library/Application Support/pantheon" {
		t.Errorf("data = %q", got.Data)
	}
	if filepath.ToSlash(got.Cache) != "/Users/tester/Library/Caches/pantheon" {
		t.Errorf("cache = %q", got.Cache)
	}
}

func TestResolveWindowsUsesAppData(t *testing.T) {
	got, err := ResolveFor("windows", env(map[string]string{
		"LOCALAPPDATA": `C:\Users\tester\AppData\Local`,
		"APPDATA":      `C:\Users\tester\AppData\Roaming`,
	}), `C:\Users\tester`)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got.Data) != "pantheon" {
		t.Errorf("data = %q, want a pantheon directory under LOCALAPPDATA", got.Data)
	}
	// Assert on the logical structure rather than on path separators: this test
	// also runs on a non-Windows host, where filepath uses "/".
	if !strings.HasSuffix(filepath.ToSlash(got.Config), "/pantheon") ||
		!strings.Contains(got.Config, "Roaming") {
		t.Errorf("config = %q, want a pantheon directory under APPDATA", got.Config)
	}
}

func TestOverridesWin(t *testing.T) {
	got, err := ResolveFor("linux", env(map[string]string{
		EnvDataHome:   "/tmp/d",
		EnvConfigHome: "/tmp/c",
		EnvCacheHome:  "/tmp/k",
	}), "/home/tester")
	if err != nil {
		t.Fatal(err)
	}
	if got.Data != "/tmp/d" || got.Config != "/tmp/c" || got.Cache != "/tmp/k" {
		t.Errorf("overrides not applied: %+v", got)
	}
}

func TestDerivedPathsLiveUnderTheirRoots(t *testing.T) {
	p := Paths{Data: "/data", Config: "/conf", Cache: "/cache"}
	if filepath.ToSlash(p.DatabaseFile()) != "/data/pantheon.db" {
		t.Errorf("DatabaseFile = %q", p.DatabaseFile())
	}
	if filepath.ToSlash(p.WorkspacesDir()) != "/data/workspaces" {
		t.Errorf("WorkspacesDir = %q", p.WorkspacesDir())
	}
	if filepath.ToSlash(p.ConfigFile()) != "/conf/config.yaml" {
		t.Errorf("ConfigFile = %q", p.ConfigFile())
	}
	if filepath.ToSlash(p.DownloadsDir()) != "/cache/downloads" {
		t.Errorf("DownloadsDir = %q", p.DownloadsDir())
	}
}

func TestEmptyHomeIsAnError(t *testing.T) {
	if _, err := ResolveFor("linux", env(nil), ""); err == nil {
		t.Fatal("an empty home directory must be reported, not silently resolved")
	}
}
