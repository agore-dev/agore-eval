package graders

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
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

// CommandScriptInfo returns content and directory tree hashes for a command
// grader script when args.command[0] resolves to a local file.
func CommandScriptInfo(baseDir, workspace string, args map[string]any) (fileHash, dirHash string) {
	argv := argStrings(args, "command")
	if len(argv) == 0 {
		return "", ""
	}
	path := argv[0]
	if baseDir == "" {
		baseDir = workspace
	}
	if baseDir == "" {
		baseDir = "."
	}
	if !filepath.IsAbs(path) && strings.ContainsAny(path, `/\`) {
		path = filepath.Join(baseDir, path)
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", ""
	}
	fileHash, _ = util.FileSHA256(path)
	dirHash, _ = util.TreeHash(filepath.Dir(path), nil)
	return fileHash, dirHash
}
