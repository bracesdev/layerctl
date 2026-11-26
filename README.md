# layerctl

`layerctl` manages ordered Git patch layers and materializes them as projection worktrees. This is a standalone extraction of the tool from [abg-OAI/codex](https://github.com/abg-OAI/codex), at commit [`a780a437d8a29c0cb76067d4f540c0a03c301a3d`](https://github.com/abg-OAI/codex/commit/a780a437d8a29c0cb76067d4f540c0a03c301a3d). This copy changes the module path and adds manifest-defined operations and repository composition. The upstream project is copyright OpenAI and distributed under the [Apache License 2.0](LICENSE).

## Install

Download a prebuilt archive and checksums from [GitHub Releases](https://github.com/NonLogicalDev/util.layerctl/releases), or install the tagged version with Go 1.26 or newer:

```sh
go install github.com/NonLogicalDev/util.layerctl/cmd/layerctl@v0.2.0
```

Git is required at runtime.

## Build and test

Go 1.26 and Git are required. From a checkout of this repository:

```sh
go test ./...
go install ./cmd/layerctl
```

Run the installed `layerctl` from a project directory containing `layers/`, or any subdirectory. The project does not need to be a Git repository. `go install` places it in `GOBIN`, or `$(go env GOPATH)/bin` when `GOBIN` is unset.

## Nix

With Nix flakes enabled, run the published release without cloning this repository:

```sh
nix run github:NonLogicalDev/util.layerctl/v0.2.0 -- --version
```

Run layerctl commands from the project directory containing your layer definitions. For example:

```sh
nix run github:NonLogicalDev/util.layerctl/v0.2.0 -- graph --format mermaid
```

The `v0.2.0` ref pins the release.
Omit it to run the default branch.
From a layerctl checkout, use `nix run . -- --version` or `nix build`
to build the package locally.

- The flake uses the systems exposed by `nixpkgs-unstable`, including Apple Silicon and x86-64 Linux.
- Each system has a `packages.<system>.layerctl` output and a default package.
- [nix/package.nix](nix/package.nix) uses `buildGoModule` and accepts a `source` override for use in nixpkgs.

## Releases

`layerctl --version` prints the version and source commit embedded in the executable. Local Go builds report `0.0.0-dev` and the Git revision recorded by Go when available, with `-dirty` for uncommitted changes. Versioned `go install` builds report their module version; their commit may be `unknown`. Linker flags can override both values. Prepare a dated section for the version in [CHANGELOG.md](CHANGELOG.md) before tagging. Pushing a semantic version tag such as `v1.2.3` runs the release workflow, which uses that section as its release notes, tests the project, and publishes GoReleaser archives and checksums for Linux and macOS on x86-64 and ARM64. No tag or release is created by an ordinary push to `main`.

## Project discovery and state

A project is a directory containing `layers/`. By default, layerctl searches upward from the current directory for the nearest project, independently of Git boundaries. Several projects can live under one Git repository, each with independent projection names, locks, and state.

Select a specific directory containing numbered layers with the global option before the command:

```sh
layerctl --layers-dir vendor/numtide-blueprint/layers check
layerctl --layers-dir vendor/pyinfra-dev-pyinfra/layers projection create source --worktree vendor/pyinfra-dev-pyinfra/work
```

Relative paths resolve from the current working directory. Explicit selection does not depend on which repository the caller happens to be in. Capture and refresh write back to that selected directory. Scripts receive its parent as `LAYERCTL_DEFINITION_DIR`.

If the selected layers belong to a Git working tree, state lives in its Git common directory. The original root `layers/` keeps its existing `layerctl/compositions` state; other layer directories use separate namespaces under `layerctl/definitions`. Projects outside Git use persistent user application state: `$XDG_STATE_HOME/layerctl` when absolute, `~/.local/state/layerctl` on Linux otherwise, or the platform user configuration directory plus `layerctl` on macOS and Windows. The canonical layers path identifies each standalone project. Graph inspection does not create state. Only generated source checkouts are initialized as Git repositories; layerctl does not create a bookkeeping repository in the project.

## Composition

A project contains ordered `layers/NNNN-slug/layer.toml` files. Each layer runs its operations in order and creates one commit in the composed workspace. `git-clone` imports a source tree and makes its selected source commit a parent of that layer's commit; the preceding workspace commit is the first parent when present. Source Git metadata is not copied into the workspace tree.

```toml
[layer]
enabled = true
# depends-on = ["0001-base"] # optional; each dependency must be earlier and enabled

[vcs]
commit-msg = """
Compose tools
"""
co-authors = ["Example Contributor <contributor@example.com>"] # optional

[[operation]]
[operation.git-clone]
url = "https://example.com/project.git"
ref = "refs/heads/main" # optional branch, tag, or other ref
# commit = "0123456789abcdef0123456789abcdef01234567" # optional exact commit
# depth = 20 # optional positive history depth

[[operation]]
[operation.git-clone]
url = "https://example.com/other.git"
dir = "vendor/other"
ref = "refs/tags/v1.0.0"

[[operation]]
[operation.patch]
file = "changes.patch"

[[operation]]
[operation.script]
file = "scripts/configure.sh"
args = ["example"]
```

A clone writes to the workspace root when `dir` is omitted or empty; a nonempty `dir` selects a workspace-relative destination. It can set `pre-checkout-patch = "prepare.patch"` to apply a layer-relative patch to its source tree in an isolated Git index after fetch and before files are written. Patch paths are relative to the source repository root, even for a nested clone destination. This can normalize case-colliding paths on a case-insensitive filesystem.

A clone can also set `pre-checkout-script = "scripts/prepare.sh"` to run an executable from the composed workspace root before checkout. Git commands use an isolated bare source repository and a private index initialized to the source tree, with the optional pre-checkout patch already applied. Its stdout must contain only one full commit or tree SHA; write diagnostics to stderr. A returned commit becomes the imported parent. A returned tree keeps the fetched commit as parent. The returned object determines the materialized tree.

The hook receives `GIT_DIR` and `GIT_INDEX_FILE`, plus `LAYERCTL_GIT_DIR`, `LAYERCTL_GITCLONE_BARE_DIR`, `LAYERCTL_GITCLONE_INDEX_FILE`, `LAYERCTL_SOURCE_COMMIT`, `LAYERCTL_SOURCE_TREE`, `LAYERCTL_WORKTREE_DIR`, `LAYERCTL_DEFINITION_DIR`, `LAYERCTL_LAYER_DIR`, `LAYERCTL_LAYER_ID`, and the one-based `LAYERCTL_OPERATION_INDEX`. `LAYERCTL_GITCLONE_BARE_DIR` identifies the bare repository and matches `GIT_DIR`; `LAYERCTL_GITCLONE_INDEX_FILE` identifies its private index and matches `GIT_INDEX_FILE`. For example, this executable adds a file to the prepared tree and prints its SHA:

```sh
#!/bin/sh
set -eu
blob=$(printf 'enabled\n' | git hash-object -w --stdin)
git update-index --add --cacheinfo "100644,$blob,prepared.txt"
git write-tree
```

Hooks are trusted programs and may change resources outside the repository. `check` and refresh verification replay them. When a hook returns a commit, make its creation deterministic: refresh checks that imported parent IDs match, so changing commit metadata between runs can make verification fail.

When both `ref` and `commit` are set, the commit must be reachable from the ref. A shallow depth can prevent this verification. Pin `commit` for reproducible results; otherwise the selected ref or default HEAD can move. Git shallow boundaries apply to the entire workspace object database, so overlapping source histories are rejected when either import is shallow. Clone imports refuse conflicting files or index entries. Paths must be workspace-relative and may not traverse symlinks or Git metadata.

A clone preserves each submodule's pinned commit and leaves its directory empty.
Layerctl copies `.gitmodules` verbatim to the clone destination.
For nested imports or relative submodule URLs, initializing the submodules with
Git may require manual configuration in the projection.
Editing submodules through layerctl is unsupported.

```sh
layerctl graph                    # Graphviz DOT on stdout
layerctl graph --format mermaid   # Mermaid source on stdout
layerctl projection create demo --worktree /path/to/new-workspace
layerctl projection list
layerctl projection path demo
# After resolving a reported conflict:
layerctl projection continue demo
layerctl check
layerctl projection delete demo
```

After a conflict, resolve the affected files in the reported workspace and run `projection continue`; remaining operations run before the commit. If a process stops during an operation, layerctl refuses to guess whether it completed; delete the owned projection and recreate it. If a process terminates while holding a projection lock, verify that no layerctl command is still operating on that projection before running `layerctl projection unlock NAME`. Refreshing a manifest layer preserves the original operations and appends a patch, but currently refuses manifests with comments rather than discarding them. Refresh verification replays its operations, including scripts.

The graph includes all layers, including disabled ones, and edges show their effective dependencies. A layer that omits `depends-on` depends on the preceding enabled layer; an explicit list replaces that default, and `depends-on = []` declares no dependencies. Layers still execute in numbered order.

A script-bearing layer may include supporting files, which scripts can read through `LAYERCTL_LAYER_DIR`. A script operation executes the layer-relative executable directly, with the workspace as its working directory. It receives `LAYERCTL_WORKTREE_DIR`, `LAYERCTL_DEFINITION_DIR`, `LAYERCTL_LAYER_DIR`, `LAYERCTL_LAYER_ID`, and the one-based `LAYERCTL_OPERATION_INDEX`. A successful script stages tracked changes and non-ignored new files; a nonzero exit stops the projection. Scripts are trusted programs and can have side effects outside the workspace. `layerctl check` also runs them.

The workspace path must not already exist. Without `--worktree`, layerctl creates a workspace in its local Git state directory. `projection delete` removes the owned workspace, including uncaptured changes. Patch files and overlay directories are relative to the layer directory. An overlay adds files without silently replacing an existing path. Commit messages must be nonempty UTF-8 without NUL. Without co-authors their exact bytes, including trailing newlines, are preserved; configured co-authors are added as standard `Co-authored-by` trailers.

Definitions require `layer.toml` for every layer. The original `upstream.json` format, its `upstream` commands, and `layer migrate` are unsupported. Existing incomplete projections created by older versions may need to be recreated because their recovery fingerprints have changed. Old projection refs and worktrees are not removed automatically.
