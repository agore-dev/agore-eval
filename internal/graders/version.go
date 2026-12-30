package graders

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/agore-dev/agore-eval/internal/util"
)

// ImplVersion returns the grader implementation version used by Stage 2
// score cache keys. For llm_judge it embeds the real SHA-256 of the judge
// system prompt and the prompt truncation constants.
func ImplVersion(ref string) string {
	switch ref {
	case "llm_judge":
		sum := sha256.Sum256([]byte(judgeSystemPrompt))
		return fmt.Sprintf("llm_judge/v1#sys=%s,diff=%d,files=%d,perfile=%d",
			hex.EncodeToString(sum[:]), judgeDiffMaxBytes, judgeFilesMaxBytes, judgeFilePerFileBytes)
	case "command":
		return "command/v1"
	default:
		return ref + "/v1"
	}
}

// CommandScriptInfo returns content and directory tree hashes for every
// command grader script that resolves to an existing local file. It scans all
// argv entries so interpreter invocations such as ["python3", "grader/score.py"]
// are hashed as well. Root directories are the containing grader directories,
// deduplicated and sorted for deterministic output.
func CommandScriptInfo(baseDir, workspace string, args map[string]any) (fileHash, dirHash string) {
	argv := argStrings(args, "command")
	if len(argv) == 0 {
		return "", ""
	}
	if baseDir == "" {
		baseDir = workspace
	}
	if baseDir == "" {
		baseDir = "."
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		absBase = baseDir
	}
	var files []string
	dirSet := map[string]bool{}
	for _, arg := range argv {
		candidate := strings.TrimSpace(arg)
		if candidate == "" || strings.HasPrefix(candidate, "-") {
			continue
		}
		if !filepath.IsAbs(candidate) {
			if strings.ContainsAny(candidate, `/\`) {
				candidate = filepath.Join(baseDir, candidate)
			} else {
				joined := filepath.Join(baseDir, candidate)
				if info, err := os.Stat(joined); err == nil && info.Mode().IsRegular() {
					candidate = joined
				}
			}
		}
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		absCand, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		within, relErr := filepath.Rel(absBase, absCand)
		if relErr != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
			// Ignore runtime data arguments (for example output markers)
			// that live outside the benchmark/grader directory.
			continue
		}
		files = append(files, candidate)
		dirSet[filepath.Dir(candidate)] = true
	}
	if len(files) == 0 {
		return "", ""
	}
	sort.Strings(files)
	files = uniqueStrings(files)
	var dirs []string
	for d := range dirSet {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	if len(files) == 1 {
		fileHash, _ = util.FileSHA256(files[0])
	} else {
		h := sha256.New()
		for _, f := range files {
			sum, err := util.FileSHA256(f)
			if err != nil {
				continue
			}
			h.Write([]byte(filepath.ToSlash(f)))
			h.Write([]byte{0})
			h.Write([]byte(sum))
			h.Write([]byte{'\n'})
		}
		fileHash = hex.EncodeToString(h.Sum(nil))
	}
	if len(dirs) == 1 {
		dirHash, _ = util.TreeHash(dirs[0], nil)
	} else {
		h := sha256.New()
		for _, d := range dirs {
			sum, err := util.TreeHash(d, nil)
			if err != nil {
				continue
			}
			h.Write([]byte(filepath.ToSlash(d)))
			h.Write([]byte{0})
			h.Write([]byte(sum))
			h.Write([]byte{'\n'})
		}
		dirHash = hex.EncodeToString(h.Sum(nil))
	}
	return fileHash, dirHash
}

func uniqueStrings(sorted []string) []string {
	if len(sorted) == 0 {
		return sorted
	}
	out := sorted[:1]
	for _, s := range sorted[1:] {
		if s != out[len(out)-1] {
			out = append(out, s)
		}
	}
	return out
}
