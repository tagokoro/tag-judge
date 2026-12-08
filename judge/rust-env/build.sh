#!/bin/bash
# Builds the crates in Cargo.toml and installs them into OUT_DIR as a
# self-contained directory the judge can compile submissions against:
#
#   OUT_DIR/deps/         every rlib and proc-macro library rustc may load
#   OUT_DIR/externs.txt   one "crate_name=OUT_DIR/deps/lib..." per line,
#                         listing only the crates Cargo.toml names directly
#
# Usage: build.sh [OUT_DIR]   (default: ./target/judge-env)
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
out_dir="${1:-$here/target/judge-env}"
mkdir -p "$out_dir"
out_dir="$(cd "$out_dir" && pwd)"

cd "$here"
messages="$(mktemp)"
metadata="$(mktemp)"
trap 'rm -f "$messages" "$metadata"' EXIT

cargo build --release --locked --message-format=json >"$messages"
cargo metadata --locked --format-version 1 >"$metadata"

rm -rf "$out_dir/deps"
mkdir -p "$out_dir/deps"

# Files are taken from cargo's own artifact messages rather than from
# target/release/deps, whose layout differs between cargo versions.
python3 - "$metadata" "$messages" "$out_dir" <<'PY'
import json
import os
import shutil
import sys

metadata_path, messages_path, out_dir = sys.argv[1:]

with open(metadata_path) as f:
    metadata = json.load(f)
root = metadata["resolve"]["root"]
direct = next(node["deps"] for node in metadata["resolve"]["nodes"] if node["id"] == root)
direct_ids = {dep["pkg"]: dep["name"] for dep in direct}

externs = {}
with open(messages_path) as f:
    for line in f:
        message = json.loads(line)
        if message.get("reason") != "compiler-artifact":
            continue
        kinds = message["target"]["kind"]
        if "lib" not in kinds and "rlib" not in kinds and "proc-macro" not in kinds:
            continue
        # Every library, transitive ones included: rustc loads them from deps/.
        for path in message["filenames"]:
            shutil.copy2(path, os.path.join(out_dir, "deps"))
        name = direct_ids.get(message["package_id"])
        if name is None:
            continue
        if "proc-macro" in kinds:
            libraries = message["filenames"]
        elif "lib" in kinds:
            libraries = [path for path in message["filenames"] if path.endswith(".rlib")]
        else:
            continue
        if len(libraries) != 1:
            sys.exit(f"expected one library for {name}, got {message['filenames']}")
        externs[name] = os.path.join(out_dir, "deps", os.path.basename(libraries[0]))

missing = set(direct_ids.values()) - set(externs)
if missing:
    sys.exit(f"no rlib was built for {sorted(missing)}")

with open(os.path.join(out_dir, "externs.txt"), "w") as f:
    for name in sorted(externs):
        f.write(f"{name}={externs[name]}\n")
PY

echo "installed $(wc -l <"$out_dir/externs.txt" | tr -d ' ') crates into $out_dir"
