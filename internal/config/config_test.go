package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	base := Config{
		DefaultCategory: "inbox",
		Categories: []Category{
			{Name: "inbox", Path: "/tmp/park/_inbox", Key: "i"},
			{Name: "projects", Path: "/tmp/park/_projects", Key: "p"},
		},
	}

	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name:    "valid",
			cfg:     base,
			wantErr: false,
		},
		{
			name: "missing default category",
			cfg: Config{
				Categories: base.Categories,
			},
			wantErr: true,
		},
		{
			name: "default category not found",
			cfg: Config{
				DefaultCategory: "areas",
				Categories:      base.Categories,
			},
			wantErr: true,
		},
		{
			name: "empty category name",
			cfg: Config{
				DefaultCategory: "inbox",
				Categories: []Category{
					{Name: "inbox", Path: "/tmp/park/_inbox", Key: "i"},
					{Name: "", Path: "/tmp/park/_empty", Key: "e"},
				},
			},
			wantErr: true,
		},
		{
			name: "duplicate category name",
			cfg: Config{
				DefaultCategory: "inbox",
				Categories: []Category{
					{Name: "inbox", Path: "/tmp/park/_inbox", Key: "i"},
					{Name: "inbox", Path: "/tmp/park/_inbox2", Key: "p"},
				},
			},
			wantErr: true,
		},
		{
			name: "duplicate key",
			cfg: Config{
				DefaultCategory: "inbox",
				Categories: []Category{
					{Name: "inbox", Path: "/tmp/park/_inbox", Key: "i"},
					{Name: "projects", Path: "/tmp/park/_projects", Key: "i"},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHasCategory(t *testing.T) {
	cfg := Config{
		DefaultCategory: "inbox",
		Categories: []Category{
			{Name: "inbox"},
			{Name: "projects"},
		},
	}

	if !cfg.HasCategory("inbox") {
		t.Error("HasCategory(inbox) = false, want true")
	}
	if cfg.HasCategory("missing") {
		t.Error("HasCategory(missing) = true, want false")
	}
}

func TestCategoryByName(t *testing.T) {
	cfg := Config{
		DefaultCategory: "inbox",
		Categories: []Category{
			{Name: "inbox", Path: "/tmp/inbox", Key: "i"},
		},
	}

	cat, ok := cfg.CategoryByName("inbox")
	if !ok || cat.Name != "inbox" {
		t.Errorf("CategoryByName(inbox) = %+v, %v; want inbox category", cat, ok)
	}

	_, ok = cfg.CategoryByName("nope")
	if ok {
		t.Error("CategoryByName(nope) found unexpected category")
	}
}

func TestCategoryNames(t *testing.T) {
	cfg := Config{
		Categories: []Category{
			{Name: "inbox"},
			{Name: "projects"},
		},
	}

	got := cfg.CategoryNames()
	want := []string{"inbox", "projects"}
	if len(got) != len(want) {
		t.Fatalf("CategoryNames() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("CategoryNames()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestUnknownCategoryError(t *testing.T) {
	cfg := Config{
		Categories: []Category{
			{Name: "inbox"},
			{Name: "projects"},
		},
	}

	err := cfg.UnknownCategoryError("nope")
	if err == nil {
		t.Fatal("expected non-nil error")
	}
	for _, want := range []string{`unknown category "nope"`, "inbox", "projects"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("UnknownCategoryError() = %q, want substring %q", err.Error(), want)
		}
	}
}

func TestDefaultConfigUsesRelativePaths(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Categories[0].Path != "_inbox" {
		t.Errorf("DefaultConfig path = %q, want %q", cfg.Categories[0].Path, "_inbox")
	}
}

func TestDefaultConfigForResolvesAgainstRoot(t *testing.T) {
	cfg := DefaultConfigFor("/custom/root")
	if cfg.Categories[0].Path != "/custom/root/_inbox" {
		t.Errorf("DefaultConfigFor path = %q, want %q", cfg.Categories[0].Path, "/custom/root/_inbox")
	}
}

func TestDefaultConfigExcludesArchive(t *testing.T) {
	cfg := DefaultConfig()

	archive, ok := cfg.CategoryByName("archive")
	if !ok {
		t.Fatal("archive category missing from default config")
	}
	if !archive.Excluded {
		t.Error("archive Excluded = false, want true")
	}

	for _, name := range []string{"inbox", "projects", "areas"} {
		cat, _ := cfg.CategoryByName(name)
		if cat.Excluded {
			t.Errorf("%s Excluded = true, want false", name)
		}
	}
}

func TestDumpIncludesExcluded(t *testing.T) {
	cfg := DefaultConfig()
	out, err := cfg.Dump()
	if err != nil {
		t.Fatalf("Dump() error = %v", err)
	}
	if !strings.Contains(out, "excluded = true") {
		t.Errorf("Dump() missing excluded marker:\n%s", out)
	}
	if strings.Contains(out, "excluded = false") {
		t.Errorf("Dump() emitted excluded = false for a non-excluded category:\n%s", out)
	}
}

// singleCategoryConfig is a minimal valid config whose one category uses a
// root-relative path.
const singleCategoryConfig = "default_category = \"inbox\"\n\n[[category]]\n  name = \"inbox\"\n  path = \"_inbox\"\n  key = \"i\"\n"

// writeConfigFile writes TOML content to path, creating parent directories.
func writeConfigFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create config dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config %q: %v", path, err)
	}
}

func TestLoadConfigResolvesRelativePathsAgainstRoot(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "config")
	writeConfigFile(t, path, singleCategoryConfig)

	var cfg Config
	notice, err := cfg.LoadConfig(root, path, true)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if notice != "" {
		t.Errorf("notice = %q, want empty", notice)
	}
	if got, want := cfg.Categories[0].Path, filepath.Join(root, "_inbox"); got != want {
		t.Errorf("category path = %q, want %q", got, want)
	}
}

func TestLoadConfigKeepsAbsolutePath(t *testing.T) {
	root := t.TempDir()
	abs := filepath.Join(t.TempDir(), "elsewhere")
	path := filepath.Join(t.TempDir(), "config")
	writeConfigFile(t, path, "default_category = \"inbox\"\n\n[[category]]\n  name = \"inbox\"\n  path = \""+abs+"\"\n  key = \"i\"\n")

	var cfg Config
	if _, err := cfg.LoadConfig(root, path, true); err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if got := cfg.Categories[0].Path; got != abs {
		t.Errorf("category path = %q, want %q", got, abs)
	}
}

func TestLoadConfigMissingExplicitConfigErrors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "config")

	var cfg Config
	_, err := cfg.LoadConfig(root, path, true)
	if err == nil {
		t.Fatal("expected error for missing explicit config")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error = %q, want it to name %q", err, path)
	}
}

func TestLoadConfigDefaultsWhenNotExplicit(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "config")

	var cfg Config
	notice, err := cfg.LoadConfig(root, path, false)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if notice == "" {
		t.Error("notice is empty, want a defaults notice")
	}
	if got, want := cfg.Categories[0].Path, filepath.Join(root, "_inbox"); got != want {
		t.Errorf("default category path = %q, want %q", got, want)
	}
}

func TestLoadConfigFallsBackToColocatedConfig(t *testing.T) {
	root := t.TempDir()
	writeConfigFile(t, filepath.Join(root, "config"), singleCategoryConfig)
	primary := filepath.Join(t.TempDir(), "config")

	var cfg Config
	notice, err := cfg.LoadConfig(root, primary, false)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if notice != "" {
		t.Errorf("notice = %q, want empty for a colocated config", notice)
	}
	if got, want := cfg.Categories[0].Path, filepath.Join(root, "_inbox"); got != want {
		t.Errorf("category path = %q, want %q", got, want)
	}
}

func TestDumpRendersRootRelativePaths(t *testing.T) {
	root := t.TempDir()
	cfg := DefaultConfigFor(root)

	out, err := cfg.Dump()
	if err != nil {
		t.Fatalf("Dump() error = %v", err)
	}
	if !strings.Contains(out, `path = "_inbox"`) {
		t.Errorf("Dump() did not render a root-relative path:\n%s", out)
	}
	if strings.Contains(out, root) {
		t.Errorf("Dump() leaked the absolute root %q:\n%s", root, out)
	}
}

func TestDefaultRootPathHonorsXDGDataHome(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	t.Setenv("XDG_DATA_HOME", data)

	if got, want := DefaultRootPath(), filepath.Join(data, "park"); got != want {
		t.Errorf("DefaultRootPath() = %q, want %q", got, want)
	}
}

func TestDefaultConfigDirIgnoresXDGDataHome(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	cfgHome := filepath.Join(t.TempDir(), "cfg")
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", cfgHome)

	if got, want := DefaultConfigDir(), filepath.Join(cfgHome, "park"); got != want {
		t.Errorf("DefaultConfigDir() = %q, want %q", got, want)
	}
}

func TestDefaultConfigPathStaysUnderConfigDir(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	cfgHome := filepath.Join(t.TempDir(), "cfg")
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", cfgHome)

	want := filepath.Join(cfgHome, "park", "config")
	if got := DefaultConfigPath(); got != want {
		t.Errorf("DefaultConfigPath() = %q, want %q", got, want)
	}
	if strings.HasPrefix(DefaultConfigPath(), data) {
		t.Errorf("DefaultConfigPath() = %q, moved with XDG_DATA_HOME", DefaultConfigPath())
	}
}

func TestDefaultRootPathPlatformDefault(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	got := DefaultRootPath()
	switch runtime.GOOS {
	case "darwin":
		if got != DefaultConfigDir() {
			t.Errorf("DefaultRootPath() = %q, want %q on darwin", got, DefaultConfigDir())
		}
	default:
		if !strings.HasSuffix(got, filepath.Join(".local", "share", "park")) {
			t.Errorf("DefaultRootPath() = %q, want a ~/.local/share/park suffix", got)
		}
	}
}

func TestDefaultRootPathAndConfigDirAreIndependent(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "cfg"))

	if DefaultConfigPath() == filepath.Join(DefaultRootPath(), "config") {
		t.Error("config path is derived from the notes root; the two must be independent")
	}
}

func TestLoadConfigNoticesLegacyNotes(t *testing.T) {
	// Config dir looks like an old default install; the notes root is empty.
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	legacyRoot := filepath.Join(cfgHome, "park")
	writeConfigFile(t, filepath.Join(legacyRoot, "_inbox", "old.md"), "note")

	root := filepath.Join(t.TempDir(), "data", "park")
	configPath := filepath.Join(cfgHome, "park", "config")

	var cfg Config
	notice, err := cfg.LoadConfig(root, configPath, false)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	for _, want := range []string{root, legacyRoot} {
		if !strings.Contains(notice, want) {
			t.Errorf("notice = %q, want it to mention %q", notice, want)
		}
	}
}

func TestLoadConfigNoLegacyNoticeWhenRootHasContent(t *testing.T) {
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	writeConfigFile(t, filepath.Join(cfgHome, "park", "_inbox", "old.md"), "note")

	root := t.TempDir()
	writeConfigFile(t, filepath.Join(root, "_inbox", "new.md"), "note")
	configPath := filepath.Join(root, "config")
	writeConfigFile(t, configPath, singleCategoryConfig)

	var cfg Config
	notice, err := cfg.LoadConfig(root, configPath, false)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if strings.Contains(notice, "set PARK_ROOT") {
		t.Errorf("notice = %q, want no legacy-notes claim when the root has content", notice)
	}
}

func TestLoadConfigNoLegacyNoticeWhenRootExplicit(t *testing.T) {
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	writeConfigFile(t, filepath.Join(cfgHome, "park", "_inbox", "old.md"), "note")

	root := filepath.Join(t.TempDir(), "data", "park")
	configPath := filepath.Join(cfgHome, "park", "config")

	var cfg Config
	notice, err := cfg.LoadConfig(root, configPath, false)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if !strings.Contains(notice, "set PARK_ROOT") {
		t.Fatalf("notice = %q, want the legacy-notes hint", notice)
	}

	// An explicit root must silence it: the user already chose a location.
	// Use a real config file so the explicit path resolves; the explicit flag
	// alone is what suppresses the hint.
	root2 := filepath.Join(t.TempDir(), "data2", "park")
	writeConfigFile(t, configPath, singleCategoryConfig)
	notice2, err := cfg.LoadConfig(root2, configPath, true)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if notice2 != "" {
		t.Errorf("notice = %q, want empty for an explicit root", notice2)
	}
}
