#!/usr/bin/env bash
# build_install.sh - build the gitall CLI and install it to ~/.local/bin
# (same location uv and similar tools use). If that directory is not in PATH,
# it is added (export line appended to ~/.bashrc, effective immediately for
# this shell).
set -euo pipefail

scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$scriptDir"

dest="$HOME/.local/bin"

echo "Building gitall ..."
mkdir -p bin
go build -trimpath -ldflags "-s -w" -o bin/gitall ./cmd/gitall

mkdir -p "$dest"
cp -f bin/gitall "$dest/gitall"
chmod +x "$dest/gitall"
echo "Installed gitall to $dest"

# --- make sure $dest is in PATH ----------------------------------------------
in_path=0
case ":$PATH:" in
    *":$dest:"*) in_path=1 ;;
esac

if [ "$in_path" -eq 0 ]; then
    # Persist it in ~/.bashrc unless it is already referenced there.
    rc="$HOME/.bashrc"
    if ! grep -qsF "$dest" "$rc" 2>/dev/null; then
        {
            printf '\n# Added by build_install.sh\n'
            printf 'export PATH="%s:$PATH"\n' "$dest"
        } >> "$rc"
        echo "Added $dest to PATH in $rc"
    else
        echo "Note: $dest is already referenced in $rc (not effective in this shell yet)"
    fi
    # Effective for the remainder of this script's environment.
    export PATH="$dest:$PATH"
    echo "PATH updated for the current shell session"
else
    echo "$dest is already in PATH"
fi

echo "Done. Run: gitall --help"