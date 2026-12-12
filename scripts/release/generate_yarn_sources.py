#!/usr/bin/env python3
"""Generate Flatpak Yarn source entries for offline builds."""

import base64
import json
import os
import re
import sys


def parse_yarn_lock(yarn_lock_path):
    """Parse yarn.lock and extract resolved URLs with integrity hashes."""
    with open(yarn_lock_path) as f:
        content = f.read()

    entries = []
    # Match blocks with resolved + integrity
    pattern = re.compile(
        r'resolved\s+"(https://registry\.yarnpkg\.com/[^"]+)".*?\n\s+integrity\s+(sha\d+)-([A-Za-z0-9+/=]+)',
        re.DOTALL,
    )

    for match in pattern.finditer(content):
        url = match.group(1)
        hash_algo = match.group(2)
        hash_b64 = match.group(3)

        # Convert base64 to hex
        hash_hex = base64.b64decode(hash_b64).hex()

        # Derive dest-filename from URL
        # e.g. https://registry.yarnpkg.com/@dagrejs/dagre/-/dagre-1.1.4.tgz
        # -> @dagrejs-dagre-1.1.4.tgz
        url_path = url.split("registry.yarnpkg.com/")[-1]
        # Remove fragment/query
        url_path = url_path.split("#")[0].split("?")[0]

        if url_path.startswith("@"):
            # Scoped: @scope/name/-/name-version.tgz
            parts = url_path.split("/-/")
            if len(parts) == 2:
                scope_and_name = parts[0]  # @scope/name
                filename_part = parts[1]   # name-version.tgz
                scope = scope_and_name.split("/")[0]  # @scope
                dest_filename = f"{scope}-{filename_part}"
            else:
                dest_filename = url_path.replace("/", "-")
        else:
            # Unscoped: name/-/name-version.tgz
            parts = url_path.split("/-/")
            if len(parts) == 2:
                dest_filename = parts[1]
            else:
                dest_filename = url_path.replace("/", "-")

        entries.append({
            "type": "file",
            "url": url,
            "dest": "flatpak-node/yarn-mirror",
            "dest-filename": dest_filename,
            hash_algo: hash_hex,
        })

    return entries


def main():
    client_dir = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "../../../clustta-client")
    output_file = sys.argv[2] if len(sys.argv) > 2 else os.path.join(os.path.dirname(__file__), "../../../flathub/generated-sources.json")

    client_dir = os.path.abspath(client_dir)
    output_file = os.path.abspath(output_file)

    yarn_lock_path = os.path.join(client_dir, "frontend", "yarn.lock")

    print(f"Client dir: {client_dir}")
    print(f"yarn.lock:  {yarn_lock_path}")
    print(f"Output:     {output_file}")

    if not os.path.exists(yarn_lock_path):
        print(f"Error: yarn.lock not found at {yarn_lock_path}")
        sys.exit(1)

    entries = parse_yarn_lock(yarn_lock_path)

    # Filter out file: protocol entries (e.g. @clustta/web-adapters)
    entries = [e for e in entries if e["url"].startswith("https://")]

    with open(output_file, "w") as f:
        json.dump(entries, f, indent=2)
        f.write("\n")

    print(f"Wrote {len(entries)} entries to {output_file}")


if __name__ == "__main__":
    main()
