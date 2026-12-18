// Package config defines the park configuration schema, validation, and
// default values.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
	"go.fuzzyporpoise.dev/park/internal/fs"
	"go.fuzzyporpoise.dev/park/schema"
)

// Config is the top-level configuration for park.
type Config struct {
	DefaultCategory string     `toml:"default_category"`
	Categories      []Category `toml:"category"`

	// root is the resolved park root, recorded by LoadConfig so Dump can render
	// category paths relative to it. It is not part of the on-disk contract and
	// is never encoded.
	root string
}

// LoadConfig reads the config file and resolves its category paths against
// root. A relative path resolves under root, while an absolute path (or one
// beginning with `~`/`$HOME`) is used as given, so one root moves the whole
// store.
//
// explicit reports whether configPath came from the user (`--park-config` or
// `PARK_CONFIG`) rather than the built-in default. Discovery when it did not:
//
//  1. configPath itself, the OS config path (see DefaultConfigPath);
//  2. a config colocated with the root (<root>/config), kept for back-compat;
//  3. built-in defaults (DefaultConfig), surfaced through the returned notice.
//
// The notice is a one-line, user-facing message to write to stderr, or "" when
// no notice applies. A missing file at an explicitly supplied configPath is an
// error rather than a silent fall back to defaults.
func (c *Config) LoadConfig(root, configPath string, explicit bool) (notice string, err error) {
	if c == nil {
		return "", fmt.Errorf("config receiver is nil")
	}
	if root == "" {
		root = DefaultRootPath()
	}

	configPath, err = fs.ExpandPath(configPath)
	if err != nil {
		return "", fmt.Errorf("expand config path: %w", err)
	}

	data, readErr := os.ReadFile(configPath)
	switch {
	case readErr == nil:
		if err := toml.Unmarshal(data, c); err != nil {
			return "", fmt.Errorf("parse config %q: %w", configPath, err)
		}
	case os.IsNotExist(readErr) && explicit:
		return "", fmt.Errorf("config file %q does not exist", configPath)
	case os.IsNotExist(readErr):
		colocated := filepath.Join(root, "config")
		colocatedData, colocatedErr := os.ReadFile(colocated)
		if colocatedErr == nil && colocated != configPath {
			if err := toml.Unmarshal(colocatedData, c); err != nil {
				return "", fmt.Errorf("parse config %q: %w", colocated, err)
			}
			configPath = colocated
		} else if colocatedErr != nil && !os.IsNotExist(colocatedErr) {
			return "", fmt.Errorf("read config %q: %w", colocated, colocatedErr)
		} else {
			*c = *DefaultConfig()
			notice = fmt.Sprintf("no config file at %s; using built-in defaults", configPath)
		}
	default:
		return "", fmt.Errorf("read config %q: %w", configPath, readErr)
	}

	if err := c.resolvePaths(root); err != nil {
		return "", err
	}
	if err := c.Validate(); err != nil {
		return "", fmt.Errorf("validate config %q: %w", configPath, err)
	}

	if legacy := legacyNotesNotice(root, explicit); legacy != "" {
		if notice != "" {
			notice += "\n"
		}
		notice += legacy
	}

	return notice, nil
}

// legacyNotesNotice warns when the notes root looks empty and a pre-split
// store is sitting in the old config directory. Notes used to default to the
// config dir; that default moved to the data dir, so a default install that
// predates the move would otherwise read as "no notes". Returns "" when the
// root was set explicitly, when the root already holds a category folder, or
// when there is nothing in the old location to recover.
func legacyNotesNotice(root string, explicit bool) string {
	if explicit || root == "" || root == DefaultConfigDir() {
		return ""
	}
	if dirHasEntries(root) {
		return ""
	}
	if !dirHasEntries(DefaultConfigDir()) {
		return ""
	}
	return fmt.Sprintf("no notes found in %s, but %s has content; move it, or set PARK_ROOT=%s",
		root, DefaultConfigDir(), DefaultConfigDir())
}

// dirHasEntries reports whether dir exists and holds at least one entry.
func dirHasEntries(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// resolvePaths records root and resolves every relative category path against
// it. Absolute and `~`/`$HOME`-prefixed paths are expanded but otherwise left
// alone.
func (c *Config) resolvePaths(root string) error {
	c.root = root
	for i := range c.Categories {
		path, err := fs.ExpandPathInRoot(root, c.Categories[i].Path)
		if err != nil {
			return fmt.Errorf("expand category path %q: %w", c.Categories[i].Path, err)
		}
		c.Categories[i].Path = path
	}
	return nil
}

// Validate checks that the config is well-formed.
func (c *Config) Validate() error {
	if c.DefaultCategory == "" {
		return fmt.Errorf("default_category is required")
	}
	if !c.HasCategory(c.DefaultCategory) {
		return fmt.Errorf("default_category %q does not match any category name", c.DefaultCategory)
	}

	seenNames := make(map[string]struct{})
	seenKeys := make(map[string]struct{})
	for _, cl := range c.Categories {
		if cl.Name == "" {
			return fmt.Errorf("category name cannot be empty")
		}
		if _, ok := seenNames[cl.Name]; ok {
			return fmt.Errorf("duplicate category name %q", cl.Name)
		}
		seenNames[cl.Name] = struct{}{}

		if cl.Key != "" {
			if _, ok := seenKeys[cl.Key]; ok {
				return fmt.Errorf("duplicate key %q for category %q", cl.Key, cl.Name)
			}
			seenKeys[cl.Key] = struct{}{}
		}
	}
	return nil
}

// HasCategory reports whether a category with the given name exists.
func (c *Config) HasCategory(name string) bool {
	for _, cl := range c.Categories {
		if cl.Name == name {
			return true
		}
	}
	return false
}

// CategoryByName returns the category with the given name, or zero value if not found.
func (c *Config) CategoryByName(name string) (Category, bool) {
	for _, cl := range c.Categories {
		if cl.Name == name {
			return cl, true
		}
	}
	return Category{}, false
}

// CategoryNames returns all category names in order.
func (c *Config) CategoryNames() []string {
	names := make([]string, len(c.Categories))
	for i, cl := range c.Categories {
		names[i] = cl.Name
	}
	return names
}

// UnknownCategoryError is the single constructor for "unknown category"
// errors, so every command and package reports the same message.
func (c *Config) UnknownCategoryError(name string) error {
	return fmt.Errorf("unknown category %q; valid: %s", name, strings.Join(c.CategoryNames(), ", "))
}

// Dump returns the config as a TOML string. Category paths are rendered
// relative to the loaded root when they live under it, so redirecting
// `park config` into a config file produces a portable config that moves with
// the root instead of freezing absolute paths.
func (c *Config) Dump() (string, error) {
	out := *c
	out.Categories = make([]Category, len(c.Categories))
	for i, cl := range c.Categories {
		cl.Path = c.portablePath(cl.Path)
		out.Categories[i] = cl
	}

	var b strings.Builder
	enc := toml.NewEncoder(&b)
	if err := enc.Encode(out); err != nil {
		return "", fmt.Errorf("encode config: %w", err)
	}
	return b.String(), nil
}

// portablePath renders an absolute category path relative to the config's root
// when it lives under it. Paths outside the root, and configs with no recorded
// root (for example the built-in default), are returned unchanged.
func (c *Config) portablePath(path string) string {
	if c.root == "" {
		return path
	}
	rel, err := filepath.Rel(c.root, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return path
	}
	return rel
}

// DefaultConfigPath returns the default config file location, independent of
// the notes root: the config directory (see DefaultConfigDir) plus "config".
// Because it never consults the notes root, moving PARK_ROOT does not move
// where park looks for the config.
func DefaultConfigPath() string {
	return filepath.Join(DefaultConfigDir(), "config")
}

// DefaultConfigDir returns the directory that holds park's config: the OS
// config directory's park subdirectory.
//
// Resolution order:
//  1. $XDG_CONFIG_HOME/park if $XDG_CONFIG_HOME is set.
//  2. os.UserConfigDir()/park, following the OS convention
//     (e.g. ~/Library/Application Support/park on macOS,
//     ~/.config/park on Linux and other Unix systems).
//  3. $HOME/.config/park if os.UserConfigDir fails.
func DefaultConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "park")
	}

	rootDir, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := fs.ExpandPath("~")
		if homeErr != nil {
			return ""
		}
		rootDir = filepath.Join(home, ".config")
	}
	return filepath.Join(rootDir, "park")
}

// DefaultRootPath returns the default park root, where notes live. Notes are
// user data, so this is the OS data directory, not the config directory:
// keeping the two separate is what lets one root move the whole store while
// the config stays put.
//
// Resolution order:
//  1. $XDG_DATA_HOME/park if $XDG_DATA_HOME is set.
//  2. On macOS, the OS config directory (see DefaultConfigDir), because macOS
//     has no stdlib data dir and its convention puts both under
//     ~/Library/Application Support.
//  3. $HOME/.local/share/park, the XDG default, everywhere else.
func DefaultRootPath() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "park")
	}
	if runtime.GOOS == "darwin" {
		return DefaultConfigDir()
	}

	home, err := fs.ExpandPath("~")
	if err != nil {
		return DefaultConfigDir()
	}
	return filepath.Join(home, ".local", "share", "park")
}

// Category defines a single category (inbox, project, area, archive, or
// user-defined) with its storage path and TUI hotkey. Excluded categories are
// omitted from `park list` by default and reappear with `--all`.
type Category struct {
	Name     string `toml:"name"`
	Path     string `toml:"path"`
	Key      string `toml:"key"`
	Excluded bool   `toml:"excluded,omitempty"`
}

// DefaultConfig returns the built-in IPAA configuration with category paths
// relative to the park root (for example "_inbox"). LoadConfig resolves them
// against the root, so one root moves the whole store and a persisted config
// stays portable across machines.
func DefaultConfig() *Config {
	return &Config{
		DefaultCategory: string(schema.CategoryInbox),
		Categories: []Category{
			{Name: string(schema.CategoryInbox), Path: "_inbox", Key: "i"},
			{Name: string(schema.CategoryProjects), Path: "_projects", Key: "p"},
			{Name: string(schema.CategoryAreas), Path: "_areas", Key: "a"},
			{Name: string(schema.CategoryArchive), Path: "_archive", Key: "x", Excluded: true},
		},
	}
}

// DefaultConfigFor returns the built-in default configuration with its
// category paths resolved against root, the in-memory equivalent of loading a
// config file that declares root-relative paths. Use it when you hold a root
// and want a ready-to-use config without touching disk.
func DefaultConfigFor(root string) *Config {
	if root == "" {
		root = DefaultRootPath()
	}
	c := DefaultConfig()
	if err := c.resolvePaths(root); err != nil {
		// DefaultConfig holds only literal relative paths, so expansion cannot
		// fail; keep the signature panic-free and fall back to the defaults.
		return DefaultConfig()
	}
	return c
}
