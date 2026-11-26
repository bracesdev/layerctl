// Modified from abg-OAI/codex: module import path changed for this extraction.
package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/NonLogicalDev/util.layerctl/internal/definition"
	"github.com/NonLogicalDev/util.layerctl/internal/gitrepo"
	"github.com/NonLogicalDev/util.layerctl/internal/projection"
)

type repositoryLoader struct {
	Getwd     func() (string, error) // required
	Log       *log.Logger            // required
	LayersDir string
}

// Load selects the requested layers or the nearest project from the working
// directory. Git ownership follows the selected layers.
func (r *repositoryLoader) Load(ctx context.Context) (*definition.Repository, *gitrepo.Repository, error) {
	directory := r.LayersDir
	if !filepath.IsAbs(directory) {
		wd, err := r.Getwd()
		if err != nil {
			return nil, nil, fmt.Errorf("get working directory: %w", err)
		}
		if directory == "" {
			directory, err = discoverLayers(wd)
			if err != nil {
				return nil, nil, err
			}
		} else {
			directory = filepath.Join(wd, directory)
		}
	}
	canonical, err := definition.LoadLayers(directory)
	if err != nil {
		return nil, nil, fmt.Errorf("load canonical definition: %w", err)
	}
	git, err := optionalGit(ctx, canonical.LayersDirectory())
	if err != nil {
		return nil, nil, err
	}
	return canonical, git, nil
}

// OpenProjection loads the definition and constructs a projection service
// that uses the invocation logger for progress.
func (r *repositoryLoader) OpenProjection(ctx context.Context) (*projection.CompositionService, error) {
	canonical, git, err := r.Load(ctx)
	if err != nil {
		return nil, err
	}
	stateDir := ""
	if git == nil {
		stateDir, err = standaloneState(canonical.LayersDirectory())
		if err != nil {
			return nil, err
		}
		git = &gitrepo.Repository{Root: canonical.Root}
	}
	return &projection.CompositionService{
		Definition: canonical,
		Git:        git,
		Log:        r.Log,
		StateDir:   stateDir,
	}, nil
}

// discoverLayers selects the nearest project, independently of Git boundaries.
// An existing but invalid layers entry is returned so loading reports its error
// instead of silently selecting a different project farther up the tree.
func discoverLayers(directory string) (string, error) {
	directory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", err
	}

	for {
		candidate := filepath.Join(directory, "layers")
		if _, err := os.Lstat(candidate); err == nil {
			return candidate, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("inspect layers directory %q: %w", candidate, err)
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", errors.New("no layers directory found from working directory")
		}
		directory = parent
	}
}

// optionalGit distinguishes absence of Git metadata from a broken or
// inaccessible repository, so failures cannot silently switch state stores.
func optionalGit(ctx context.Context, directory string) (*gitrepo.Repository, error) {
	directory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, err
	}
	for {
		if _, err := os.Lstat(filepath.Join(directory, ".git")); err == nil {
			repository, err := gitrepo.Discover(ctx, directory)
			if err != nil {
				return nil, fmt.Errorf("discover Git repository: %w", err)
			}
			return repository, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return nil, nil
		}
		directory = parent
	}
}

// standaloneState is persistent application state, not a disposable cache.
// Merely resolving it does not create directories or initialize a Git repo.
func standaloneState(layers string) (string, error) {
	root := os.Getenv("XDG_STATE_HOME")
	if root == "" || !filepath.IsAbs(root) {
		var err error
		if runtime.GOOS == "linux" {
			root, err = os.UserHomeDir()
			root = filepath.Join(root, ".local", "state")
		} else {
			root, err = os.UserConfigDir()
		}
		if err != nil {
			return "", fmt.Errorf("resolve application state: %w", err)
		}
	}
	canonical, err := filepath.EvalSymlinks(layers)
	if err != nil {
		return "", err
	}
	identity := sha256.Sum256([]byte(canonical))
	return filepath.Join(root, "layerctl", "definitions", hex.EncodeToString(identity[:]), "compositions"), nil
}
