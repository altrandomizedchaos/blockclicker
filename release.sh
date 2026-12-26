#!/bin/sh
# Builds the version named in update.go into release/, together with the file that announces it.
# Usage: sh release.sh "What changed, in a line or two"
set -e
cd "$(dirname "$0")"
v=$(sed -n 's/^const version = "\(.*\)"$/\1/p' update.go)
[ -n "$v" ] && [ -n "$1" ]
sh ui/build.sh
go-winres make --arch amd64 --product-version "$v.0" --file-version "$v.0"
mkdir -p release
f="BlockClicker-$v.exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "release/$f" .
NOTES="$1" V="$v" F="$f" python3 - <<'P'
import hashlib, json, os
b = open("release/" + os.environ["F"], "rb").read()
json.dump({"version": os.environ["V"], "file": os.environ["F"], "sha256": hashlib.sha256(b).hexdigest(), "size": len(b), "notes": os.environ["NOTES"]}, open("release/latest.json", "w"), indent=1)
P
cat release/latest.json
