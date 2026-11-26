# Example layer stacks

Each example has its own `layers/` directory. Run the commands from the Layerctl repository root with Layerctl installed and Git author details configured. The examples fetch public source repositories.

## Basic

The [README walkthrough](../README.md#try-it) builds a projection from these two layers.

- [Source layer](basic/layers/0001-source/layer.toml) imports a Layerctl release at the workspace root.
- [Note layer](basic/layers/0002-note/layer.toml) depends on the source layer and adds a file from its overlay.

## Compression

The [compression manifest](compression/layers/0001-compression/layer.toml) builds a single workspace for pigz and zlib.

- Imports pigz at the root and zlib under `vendor/zlib`. Each import pins a tagged commit and limits history to one commit.
- Applies a [patch](compression/layers/0001-compression/changes.patch) so pigz builds with the imported zlib headers and static library.
- Copies [build instructions](compression/layers/0001-compression/overlay/BUILDING.md) into the workspace.
- Runs a [script](compression/layers/0001-compression/scripts/record-zlib-version.sh) that reads the imported header and writes `ZLIB-VERSION.txt`.

```sh
layers=examples/compression/layers
workspace=$(layerctl --layers-dir "$layers" projection create compression)
git -C "$workspace" show -s --format='%s%nParents: %P'
cat "$workspace/ZLIB-VERSION.txt"
cat "$workspace/BUILDING.md"
```

The layer commit lists two source parents. Follow `BUILDING.md` from the projection root if you want to compile pigz. When you’re done, run `layerctl --layers-dir "$layers" projection delete compression` to remove the workspace.
