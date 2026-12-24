package agenteval

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ai-agent-config/hooks/internal/agentconfig"
)

// versionPaths are the parts of the repository that an installation reads. A
// version holds nothing else, so the cases never reach a seat through it.
var versionPaths = []string{"CLAUDE.md", "agents", "claude-agents", "config/retired-skills.json", "skills"}

// frozen is a version copied out of the repository when the run was planned.
type frozen struct {
	Version
	dir string
}

func freeze(ctx context.Context, repoRoot, spec, dir string) (frozen, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return frozen{}, err
	}
	var err error
	if source, isDir := strings.CutPrefix(spec, "dir:"); isDir {
		for _, path := range versionPaths {
			if err = copyTree(filepath.Join(source, path), filepath.Join(dir, path)); err != nil {
				return frozen{}, err
			}
		}
	} else if err = extractRef(ctx, repoRoot, spec, dir); err != nil {
		return frozen{}, err
	}
	digest, err := digestTree(dir)
	return frozen{Version: Version{Spec: spec, Digest: digest}, dir: dir}, err
}

func extractRef(ctx context.Context, repoRoot, ref, dir string) error {
	if strings.HasPrefix(ref, "-") {
		return fmt.Errorf("invalid git ref %q", ref)
	}
	args := append([]string{"-C", repoRoot, "archive", "--format=tar", ref, "--"}, versionPaths...)
	command := exec.CommandContext(ctx, "git", args...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	archive, err := command.Output()
	if err != nil {
		return fmt.Errorf("git archive %s: %w: %s", ref, err, strings.TrimSpace(stderr.String()))
	}
	reader := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if !filepath.IsLocal(header.Name) {
			return fmt.Errorf("unexpected path %q in %s", header.Name, ref)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		if err := writeFile(filepath.Join(dir, header.Name), content, header.FileInfo().Mode()); err != nil {
			return err
		}
	}
}

// install gives the seat its own copy of the version, set up by the same
// installer the owner uses.
func (f frozen) install(seat Seat) error {
	source := filepath.Join(seat.Root, "source")
	if err := copyTree(f.dir, source); err != nil {
		return err
	}
	absent := filepath.Join(seat.Home, "not-installed")
	return agentconfig.Config{
		RepoRoot: source, Home: seat.Home, ClaudeHome: seat.Config,
		CodexHome: absent, OpenCodeHome: absent, AntigravityHome: absent, AgentsHome: absent,
		Out: io.Discard, Now: time.Now, LookPath: exec.LookPath,
	}.Install()
}

// checkLoaded reports the first part of the version that is missing from the
// agent's first request.
func (f frozen) checkLoaded(request string) error {
	rules, err := os.ReadFile(filepath.Join(f.dir, "CLAUDE.md"))
	if err != nil {
		return err
	}
	if !strings.Contains(request, strings.TrimSpace(string(rules))) {
		return errors.New("the agent did not load CLAUDE.md")
	}
	skills, err := filepath.Glob(filepath.Join(f.dir, "skills", "*", "SKILL.md"))
	if err != nil {
		return err
	}
	for _, path := range skills {
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// The agent never lists the skills that only a person may start.
		if strings.Contains(string(content), "\ndisable-model-invocation: true\n") {
			continue
		}
		// The agent lists each skill on its own line. Short names such as "why"
		// also occur in the rules, so the name alone proves nothing.
		if name := filepath.Base(filepath.Dir(path)); !strings.Contains(request, "\n- "+name+":") {
			return fmt.Errorf("the agent did not load the skill %s", name)
		}
	}
	return nil
}

// copyTree copies regular files and directories. It leaves out anything else,
// such as links, which could point outside the copy.
func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(target, relative), 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return writeFile(filepath.Join(target, relative), content, info.Mode())
	})
}

func writeFile(path string, content []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, mode.Perm()|0o600)
}

// digestTree identifies the names, executable bits, and contents of a tree.
func digestTree(root string) (string, error) {
	hash := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%t\x00%d\x00", filepath.ToSlash(relative), info.Mode()&0o100 != 0, len(content))
		hash.Write(content)
		return nil
	})
	return hex.EncodeToString(hash.Sum(nil))[:12], err
}
