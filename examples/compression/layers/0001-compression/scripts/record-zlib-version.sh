#!/bin/sh
set -eu

version=$(awk '$1 == "#define" && $2 == "ZLIB_VERSION" {
    gsub(/"/, "", $3)
    print $3
    exit
}' "$1")
test -n "$version"
printf '%s\n' "$version" > ZLIB-VERSION.txt
