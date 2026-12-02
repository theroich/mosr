package skills

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mosr-cli/mosr/internal/errs"
	"github.com/mosr-cli/mosr/internal/state"
)

const maxScanDepth = 6

var skipDirNames = map[string]bool{
	".git":          true,
	"node_modules":  true,
	"vendor":        true,
	"dist":          true,
	"build":         true,
	".next":         true,
	".nuxt":         true,
	".venv":         true,
	"venv":          true,
	"__pycache__":   true,
	".cache":        true,
	"target":        true,
	".harness-home": true,
	".harness":      true,
	".mosr-home":    true,
	".mosr":         true,
}

type discoveredLoc struct {
	canonicalDir string
	relPath      string
	source       string
	dirName      string
}

// Scan inspects rootDir (and nested directories up to maxScanDepth) for Agent Skills containing SKILL.md.
// Works on any directory, including non-Git directories, and deduplicates symlinked skills.
func Scan(ctx context.Context, rootDir string) (ScanResult, error) {
	start := time.Now()
	target := strings.TrimSpace(rootDir)
	if target == "" {
		target = "."
	}
	absRoot, err := state.RealPath(target)
	if err != nil {
		return ScanResult{}, errs.Opf(target, "check the directory path", err, "could not resolve path %q", target)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return ScanResult{}, errs.Usagef("directory %q does not exist", absRoot)
		}
		return ScanResult{}, errs.Opf(absRoot, "check read permissions", err, "could not access %q", absRoot)
	}
	if !info.IsDir() {
		return ScanResult{}, errs.Usagef("%q is not a directory", absRoot)
	}

	res := ScanResult{RootDir: absRoot}
	locsByCanonical := make(map[string][]discoveredLoc)
	visitedWalkDirs := make(map[string]bool)

	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		canonDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: broken or inaccessible symlink", relDisplay(absRoot, dir)))
			return nil
		}

		// Check if this directory itself is a skill folder (contains regular file SKILL.md)
		// BEFORE checking visitedWalkDirs, so symlinked skill directories are deduplicated
		// with all their locations and source badges preserved.
		skillMDPath := filepath.Join(canonDir, "SKILL.md")
		if sinfo, statErr := os.Stat(skillMDPath); statErr == nil && !sinfo.IsDir() {
			rel := relDisplay(absRoot, dir)
			locsByCanonical[canonDir] = append(locsByCanonical[canonDir], discoveredLoc{
				canonicalDir: canonDir,
				relPath:      rel,
				source:       inferSource(rel),
				dirName:      filepath.Base(dir),
			})
			visitedWalkDirs[canonDir] = true
			// Do not recurse inside a skill directory looking for nested skills.
			return nil
		}

		if visitedWalkDirs[canonDir] {
			return nil
		}
		visitedWalkDirs[canonDir] = true
		res.ScannedDirs++

		if depth >= maxScanDepth {
			return nil
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", relDisplay(absRoot, dir), err))
			return nil
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

		for _, entry := range entries {
			name := entry.Name()
			if skipDirNames[name] {
				continue
			}
			childPath := filepath.Join(dir, name)
			isDir := entry.IsDir()
			if entry.Type()&os.ModeSymlink != 0 {
				targetInfo, statErr := os.Stat(childPath)
				if statErr != nil {
					res.Skipped = append(res.Skipped, fmt.Sprintf("%s: broken symlink", relDisplay(absRoot, childPath)))
					continue
				}
				isDir = targetInfo.IsDir()
			}
			if !isDir {
				continue
			}
			if err := walk(childPath, depth+1); err != nil {
				return err
			}
		}
		return nil
	}

	if err := walk(absRoot, 0); err != nil {
		return ScanResult{}, err
	}

	canonKeys := make([]string, 0, len(locsByCanonical))
	for k := range locsByCanonical {
		canonKeys = append(canonKeys, k)
	}
	sort.Strings(canonKeys)

	for _, canonDir := range canonKeys {
		locs := locsByCanonical[canonDir]
		sortLocations(locs)
		skill, err := buildSkill(canonDir, locs)
		if err != nil {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", locs[0].relPath, err))
			continue
		}
		res.Skills = append(res.Skills, skill)
	}

	sort.Slice(res.Skills, func(i, j int) bool {
		if res.Skills[i].ID != res.Skills[j].ID {
			return res.Skills[i].ID < res.Skills[j].ID
		}
		return res.Skills[i].RelPath < res.Skills[j].RelPath
	})

	// Handle potential ID collisions from separate canonical folders by warning.
	seenIDs := make(map[string]int)
	for i := range res.Skills {
		id := res.Skills[i].ID
		seenIDs[id]++
		if seenIDs[id] > 1 {
			res.Skills[i].Warnings = append(res.Skills[i].Warnings, fmt.Sprintf("duplicate ID %q found in another path", id))
		}
	}

	res.Duration = time.Since(start)
	return res, nil
}

func buildSkill(canonDir string, locs []discoveredLoc) (Skill, error) {
	primary := locs[0]
	rawDirName := filepath.Base(canonDir)
	if primary.dirName != "" && primary.dirName != "." {
		rawDirName = primary.dirName
	}

	var warnings []string
	var skillErrors []string

	rawMD, err := os.ReadFile(filepath.Join(canonDir, "SKILL.md"))
	if err != nil {
		return Skill{}, err
	}
	fm := ParseFrontmatter(rawMD)
	if fm.Warning != "" {
		warnings = append(warnings, fm.Warning)
	}
	if fm.HasFrontmatter && strings.TrimSpace(fm.Description) == "" {
		warnings = append(warnings, "missing 'description' field in SKILL.md")
	}

	// When scanning a skill directory directly (relPath == "."), prefer frontmatter name if present.
	if primary.relPath == "." && strings.TrimSpace(fm.Name) != "" {
		rawDirName = fm.Name
	}

	id := rawDirName
	if err := ValidateID(id); err != nil {
		norm := NormalizeID(rawDirName)
		warnings = append(warnings, fmt.Sprintf("folder name %q will be normalized to %q when saved", rawDirName, norm))
		id = norm
	}

	if fm.Name != "" && fm.Name != id {
		warnings = append(warnings, fmt.Sprintf("frontmatter name (%q) differs from folder (%q)", fm.Name, id))
	}

	displayName := fm.Name
	if strings.TrimSpace(displayName) == "" {
		displayName = id
	}

	var files []SkillFile
	var totalSize int64
	var hasScripts, hasRefs, hasAssets bool
	hasher := sha256.New()

	err = filepath.WalkDir(canonDir, func(curr string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), ".git") {
				return filepath.SkipDir
			}
			return nil
		}
		relOS, err := filepath.Rel(canonDir, curr)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(relOS)

		if d.Type()&os.ModeSymlink != 0 {
			warnings = append(warnings, fmt.Sprintf("skipped internal symlink: %s", relSlash))
			return nil
		}

		info, err := os.Lstat(curr)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(curr)
		if err != nil {
			return err
		}

		forbidden := IsForbiddenFile(relSlash)
		if forbidden {
			warnings = append(warnings, fmt.Sprintf("sensitive file skipped on save: %s", relSlash))
		}
		execBit := info.Mode().Perm()&0o111 != 0
		files = append(files, SkillFile{
			RelPath:    relSlash,
			Size:       info.Size(),
			Executable: execBit,
			Forbidden:  forbidden,
		})
		totalSize += info.Size()

		if strings.HasPrefix(relSlash, "scripts/") || execBit {
			hasScripts = true
		}
		if strings.HasPrefix(relSlash, "references/") || strings.HasPrefix(relSlash, "docs/") {
			hasRefs = true
		}
		if strings.HasPrefix(relSlash, "assets/") || strings.HasPrefix(relSlash, "templates/") {
			hasAssets = true
		}

		if !forbidden {
			fmt.Fprintf(hasher, "%s:%x:%d\n", relSlash, sha256.Sum256(data), boolToInt(execBit))
		}
		return nil
	})
	if err != nil {
		return Skill{}, err
	}

	sort.Slice(files, func(i, j int) bool {
		if files[i].RelPath == "SKILL.md" {
			return true
		}
		if files[j].RelPath == "SKILL.md" {
			return false
		}
		return files[i].RelPath < files[j].RelPath
	})

	locPaths := make([]string, 0, len(locs))
	srcSet := make(map[string]bool)
	var sources []string
	for _, l := range locs {
		locPaths = append(locPaths, l.relPath)
		if !srcSet[l.source] {
			srcSet[l.source] = true
			sources = append(sources, l.source)
		}
	}
	sort.Strings(sources)

	return Skill{
		ID:             id,
		Name:           displayName,
		Description:    fm.Description,
		License:        fm.License,
		Compatibility:  fm.Compatibility,
		Author:         fm.Author,
		Version:        fm.Version,
		Tags:           fm.Tags,
		ExtraMeta:      fm.ExtraMeta,
		RootDir:        canonDir,
		RelPath:        primary.relPath,
		Locations:      locPaths,
		Sources:        sources,
		HasFrontmatter: fm.HasFrontmatter,
		RawSkillMD:     string(rawMD),
		Body:           fm.Body,
		Files:          files,
		TotalSize:      totalSize,
		ContentHash:    hex.EncodeToString(hasher.Sum(nil))[:16],
		HasScripts:     hasScripts,
		HasReferences:  hasRefs,
		HasAssets:      hasAssets,
		Warnings:       warnings,
		Errors:         skillErrors,
	}, nil
}

func sortLocations(locs []discoveredLoc) {
	sort.Slice(locs, func(i, j int) bool {
		pi := sourcePriority(locs[i].source)
		pj := sourcePriority(locs[j].source)
		if pi != pj {
			return pi < pj
		}
		return locs[i].relPath < locs[j].relPath
	})
}

func sourcePriority(src string) int {
	switch src {
	case "agents":
		return 0
	case "skills":
		return 1
	case "opencode":
		return 2
	case "claude":
		return 3
	case "antigravity":
		return 4
	default:
		return 5
	}
}

func inferSource(relPath string) string {
	slash := filepath.ToSlash(relPath)
	parts := strings.Split(slash, "/")
	for _, p := range parts {
		switch strings.ToLower(p) {
		case ".agents":
			return "agents"
		case ".agent":
			return "antigravity"
		case ".opencode":
			return "opencode"
		case ".claude":
			return "claude"
		case ".cursor":
			return "cursor"
		case ".codex":
			return "codex"
		case ".gemini":
			return "gemini"
		case "skills":
			// Only return "skills" if no specific agent prefix matched earlier.
		}
	}
	for _, p := range parts {
		if strings.EqualFold(p, "skills") {
			return "skills"
		}
	}
	return "local"
}

func relDisplay(root, target string) string {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "" {
		return "."
	}
	return filepath.ToSlash(rel)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
