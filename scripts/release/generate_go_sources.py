#!/usr/bin/env python3
"""Generate Flatpak Go source entries for offline builds."""

import hashlib
import json
import os
import subprocess
import sys
import urllib.request
import concurrent.futures

PROXY = "https://proxy.golang.org"


def get_modules(client_dir):
    """Run go mod download -json and parse module info."""
    result = subprocess.run(
        ["go", "mod", "download", "-json"],
        cwd=client_dir,
        capture_output=True,
        text=True,
        check=True,
    )
    # Output is concatenated JSON objects (not an array)
    modules = []
    decoder = json.JSONDecoder()
    text = result.stdout.strip()
    idx = 0
    while idx < len(text):
        obj, end = decoder.raw_decode(text, idx)
        modules.append(obj)
        idx = end
        while idx < len(text) and text[idx] in " \t\n\r":
            idx += 1
    return modules


def module_to_entries(mod):
    """Convert a module to flatpak source entries (.zip, .mod, .info)."""
    path = mod["Path"]
    version = mod["Version"]
    # Go module proxy uses lowercased paths with ! escaping for uppercase
    escaped_path = "".join(
        f"!{c.lower()}" if c.isupper() else c for c in path
    )
    base_url = f"{PROXY}/{escaped_path}/@v/{version}"
    dest = f"go/pkg/mod/cache/download/{path}/@v"

    entries = []
    for ext in [".zip", ".mod", ".info"]:
        entries.append({
            "type": "file",
            "url": f"{base_url}{ext}",
            "dest": dest,
            "dest-filename": f"{version}{ext}",
        })
    return entries


def download_and_hash(entry):
    """Download a URL and compute its sha256."""
    url = entry["url"]
    try:
        req = urllib.request.Request(url)
        with urllib.request.urlopen(req, timeout=30) as resp:
            data = resp.read()
        entry["sha256"] = hashlib.sha256(data).hexdigest()
        return entry, None
    except Exception as e:
        return entry, f"Failed: {url} â€” {e}"


def main():
    client_dir = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "../../../clustta-client")
    output_file = sys.argv[2] if len(sys.argv) > 2 else os.path.join(os.path.dirname(__file__), "../../../flathub/go-sources.json")

    client_dir = os.path.abspath(client_dir)
    output_file = os.path.abspath(output_file)

    print(f"Client dir: {client_dir}")
    print(f"Output:     {output_file}")

    print("Running go mod download -json...")
    modules = get_modules(client_dir)
    print(f"Found {len(modules)} modules")

    # Build entries
    all_entries = []
    for mod in modules:
        all_entries.extend(module_to_entries(mod))

    print(f"Downloading {len(all_entries)} files and computing sha256...")

    results = []
    errors = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as executor:
        futures = {executor.submit(download_and_hash, e): i for i, e in enumerate(all_entries)}
        for future in concurrent.futures.as_completed(futures):
            idx = futures[future]
            entry, error = future.result()
            results.append((idx, entry))
            if error:
                errors.append(error)
            done = len(results)
            if done % 30 == 0 or done == len(all_entries):
                print(f"  {done}/{len(all_entries)}")

    if errors:
        print(f"\nErrors ({len(errors)}):")
        for err in errors:
            print(f"  {err}")
        sys.exit(1)

    results.sort(key=lambda x: x[0])
    final = [r[1] for r in results]

    with open(output_file, "w") as f:
        json.dump(final, f, indent=2)
        f.write("\n")

    print(f"Wrote {len(final)} entries to {output_file}")


if __name__ == "__main__":
    main()
