// Modified from abg-OAI/codex: module import path changed for this extraction.
// Package cli parses layerctl commands and renders their results. Domain
// packages own projection, layer, and upstream behavior.
package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/NonLogicalDev/util.layerctl/internal/definition"
	"github.com/NonLogicalDev/util.layerctl/internal/gitrepo"
	"github.com/NonLogicalDev/util.layerctl/internal/graph"
	"github.com/NonLogicalDev/util.layerctl/internal/layer"
	"github.com/NonLogicalDev/util.layerctl/internal/projection"
)

// Run selects a filesystem layer project and executes one invocation.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	global := flag.NewFlagSet("layerctl", flag.ContinueOnError)
	global.SetOutput(stderr)
	layersDir := global.String("layers-dir", "", "directory containing numbered layer definitions (default: nearest ancestor layers directory)")
	if err := global.Parse(args); err != nil {
		return err
	}
	args = global.Args()
	if len(args) == 0 {
		return errors.New("usage: layerctl projection <create|list|path|continue|unlock|delete> ...")
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	directory := *layersDir
	if directory == "" {
		directory, err = discoverLayers(workingDirectory)
		if err != nil {
			return err
		}
	}
	canonical, err := definition.LoadLayers(directory)
	if err != nil {
		return fmt.Errorf("load canonical definition: %w", err)
	}
	// Select ownership from the definitions, never from an unrelated caller's
	// working directory. Absolute overrides behave identically from any cwd.
	git, err := optionalGit(ctx, canonical.LayersDirectory())
	if err != nil {
		return err
	}
	if args[0] == "graph" {
		flags := flag.NewFlagSet("graph", flag.ContinueOnError)
		flags.SetOutput(stderr)
		format := flags.String("format", "dot", "graph output format: dot or mermaid")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("usage: layerctl graph [--format dot|mermaid]")
		}
		return graph.Write(stdout, canonical.Layers, *format)
	}
	stateDir := ""
	if git == nil {
		stateDir, err = standaloneState(canonical.LayersDirectory())
		if err != nil {
			return err
		}
		git = &gitrepo.Repository{Root: canonical.Root}
	}
	return runComposition(ctx, canonical, git, stateDir, args, stdout, stderr)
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
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("inspect layers directory %q: %w", candidate, err)
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("no layers directory found from working directory")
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

func runLayer(ctx context.Context, service *layer.Service, args []string, stderr io.Writer) error {
	if len(args) < 2 {
		return errors.New("usage: layerctl layer <add|refresh> ...")
	}
	id := args[1]
	flags := flag.NewFlagSet("layer "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	from := flags.String("from", "", "capture from PROJECTION")
	switch args[0] {
	case "add":
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *from == "" {
			return errors.New("usage: layerctl layer add NNNN-LAYER-SLUG --from PROJECTION")
		}
		return service.Add(ctx, layer.AddRequest{ID: id, Projection: *from})
	default:
		return fmt.Errorf("unknown layer command %q", args[0])
	}
}

type projectionRunner interface {
	Create(context.Context, projection.CreateRequest) (projection.Projection, error)
	List(context.Context) ([]projection.Projection, error)
	Path(context.Context, string) (string, error)
	Delete(context.Context, string) error
}

func runProjection(ctx context.Context, service projectionRunner, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: layerctl projection <create|list|path|continue|unlock|delete> ...")
	}
	switch args[0] {
	case "create":
		return runProjectionCreate(ctx, service, args[1:], stdout, stderr)
	case "list":
		if len(args) != 1 {
			return errors.New("usage: layerctl projection list")
		}
		projections, err := service.List(ctx)
		if err != nil {
			return err
		}
		for _, item := range projections {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", item.Name, item.Base, item.Head, item.WorktreePath)
		}
		return nil
	case "path":
		if len(args) != 2 {
			return errors.New("usage: layerctl projection path NAME")
		}
		path, err := service.Path(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, path)
		return nil
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: layerctl projection delete NAME")
		}
		return service.Delete(ctx, args[1])
	default:
		return fmt.Errorf("unknown projection command %q", args[0])
	}
}

func runProjectionCreate(ctx context.Context, service projectionRunner, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: layerctl projection create NAME [--worktree PATH] [--through LAYER]")
	}
	flags := flag.NewFlagSet("projection create", flag.ContinueOnError)
	flags.SetOutput(stderr)
	worktree := flags.String("worktree", "", "attach the projection at PATH")
	through := flags.String("through", "", "stop after LAYER")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: layerctl projection create NAME [--worktree PATH] [--through LAYER]")
	}
	created, err := service.Create(ctx, projection.CreateRequest{
		Name:         args[0],
		WorktreePath: *worktree,
		Through:      *through,
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, created.WorktreePath)
	return nil
}
