package state

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
)

// Marketplace describes a configured external skill repository.
type Marketplace struct {
	Name    string `json:"name"`
	RepoURL string `json:"repo_url"`
	Branch  string `json:"branch,omitempty"`
}

// Config stores machine-level MOSR configuration.
type Config struct {
	SchemaVersion int           `json:"schema_version"`
	RepoURL       string        `json:"repo_url"`
	DefaultBranch string        `json:"default_branch,omitempty"`
	LastDir       string        `json:"last_dir,omitempty"`
	Marketplaces  []Marketplace `json:"marketplaces,omitempty"`
}

type configDisk struct {
	SchemaVersion int           `json:"schema_version"`
	RepoURL       string        `json:"repo_url"`
	RemoteURL     string        `json:"remote_url,omitempty"`
	DefaultBranch string        `json:"default_branch,omitempty"`
	LastDir       string        `json:"last_dir,omitempty"`
	Marketplaces  []Marketplace `json:"marketplaces,omitempty"`
}

// LoadConfig reads config.json. Returns (nil, os.ErrNotExist) when not initialized.
func LoadConfig(home string) (*Config, error) {
	data, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		return nil, err
	}
	var disk configDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return nil, err
	}
	repo := strings.TrimSpace(disk.RepoURL)
	if repo == "" {
		repo = strings.TrimSpace(disk.RemoteURL)
	}
	sv := disk.SchemaVersion
	if sv == 0 {
		sv = SchemaVersion
	}
	markets := make([]Marketplace, 0, len(disk.Marketplaces))
	for _, m := range disk.Marketplaces {
		ru := strings.TrimSpace(m.RepoURL)
		if ru == "" {
			continue
		}
		nm := strings.TrimSpace(m.Name)
		if nm == "" {
			nm = ru
		}
		markets = append(markets, Marketplace{
			Name:    nm,
			RepoURL: ru,
			Branch:  strings.TrimSpace(m.Branch),
		})
	}
	return &Config{
		SchemaVersion: sv,
		RepoURL:       repo,
		DefaultBranch: strings.TrimSpace(disk.DefaultBranch),
		LastDir:       strings.TrimSpace(disk.LastDir),
		Marketplaces:  markets,
	}, nil
}

// UpsertMarketplace inserts or updates a marketplace entry matched by RepoURL or case-insensitive Name.
// Returns true if a new entry was added, false if an existing entry was updated.
func (c *Config) UpsertMarketplace(m Marketplace) bool {
	if c == nil {
		return false
	}
	m.Name = strings.TrimSpace(m.Name)
	m.RepoURL = strings.TrimSpace(m.RepoURL)
	m.Branch = strings.TrimSpace(m.Branch)
	for i := range c.Marketplaces {
		existing := &c.Marketplaces[i]
		if existing.RepoURL == m.RepoURL || (m.Name != "" && strings.EqualFold(existing.Name, m.Name)) {
			existing.Name = m.Name
			existing.RepoURL = m.RepoURL
			existing.Branch = m.Branch
			return false
		}
	}
	c.Marketplaces = append(c.Marketplaces, m)
	return true
}

// RemoveMarketplace removes a marketplace matching query by Name (case-insensitive) or RepoURL.
func (c *Config) RemoveMarketplace(query string) bool {
	if c == nil {
		return false
	}
	q := strings.TrimSpace(query)
	for i, m := range c.Marketplaces {
		if strings.EqualFold(m.Name, q) || m.RepoURL == q {
			c.Marketplaces = append(c.Marketplaces[:i], c.Marketplaces[i+1:]...)
			return true
		}
	}
	return false
}

// FindMarketplace looks up a configured marketplace by Name (case-insensitive) or RepoURL.
func (c *Config) FindMarketplace(query string) (Marketplace, bool) {
	if c == nil {
		return Marketplace{}, false
	}
	q := strings.TrimSpace(query)
	for _, m := range c.Marketplaces {
		if strings.EqualFold(m.Name, q) || m.RepoURL == q {
			return m, true
		}
	}
	return Marketplace{}, false
}

// ConfigExists reports whether config.json exists.
func ConfigExists(home string) (bool, error) {
	_, err := os.Stat(ConfigPath(home))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// SaveConfig atomically writes config.json.
func SaveConfig(home string, cfg *Config) error {
	if cfg == nil {
		return nil
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = SchemaVersion
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return WriteFileAtomic(ConfigPath(home), data, FilePerm)
}

// DeleteConfig removes config.json if it exists.
func DeleteConfig(home string) error {
	err := os.Remove(ConfigPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
