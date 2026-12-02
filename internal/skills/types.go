// Package skills discovers, parses, and analyzes Agent Skills inside arbitrary directories.
package skills

import (
	"fmt"
	"time"
)

// SkillFile describes a single regular file belonging to a skill directory.
type SkillFile struct {
	RelPath    string `json:"rel_path"`
	Size       int64  `json:"size"`
	Executable bool   `json:"executable,omitempty"`
	Forbidden  bool   `json:"forbidden,omitempty"`
}

// Skill represents one discovered Agent Skill folder containing SKILL.md.
type Skill struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	License        string            `json:"license,omitempty"`
	Compatibility  string            `json:"compatibility,omitempty"`
	Author         string            `json:"author,omitempty"`
	Version        string            `json:"version,omitempty"`
	Tags           []string          `json:"tags,omitempty"`
	ExtraMeta      map[string]string `json:"extra_meta,omitempty"`
	RootDir        string            `json:"root_dir"`
	RelPath        string            `json:"rel_path"`
	Locations      []string          `json:"locations"`
	Sources        []string          `json:"sources"`
	HasFrontmatter bool              `json:"has_frontmatter"`
	RawSkillMD     string            `json:"-"`
	Body           string            `json:"-"`
	Files          []SkillFile       `json:"files"`
	TotalSize      int64             `json:"total_size"`
	ContentHash    string            `json:"content_hash"`
	HasScripts     bool              `json:"has_scripts"`
	HasReferences  bool              `json:"has_references"`
	HasAssets      bool              `json:"has_assets"`
	Warnings       []string          `json:"warnings,omitempty"`
	Errors         []string          `json:"errors,omitempty"`
}

// ScanResult holds the output of scanning a target folder for Agent Skills.
type ScanResult struct {
	RootDir     string        `json:"root_dir"`
	Skills      []Skill       `json:"skills"`
	ScannedDirs int           `json:"scanned_dirs"`
	Duration    time.Duration `json:"duration_ns"`
	Skipped     []string      `json:"skipped,omitempty"`
}

// FormatBytes formats a byte count into a human-friendly size string.
func FormatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024.0*1024.0))
	}
}
