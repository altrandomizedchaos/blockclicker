#!/bin/sh
# Bundles the editor into ui/dist, which the Go program embeds.
set -e
cd "$(dirname "$0")"
mkdir -p dist/media
npx esbuild src/main.js --bundle --minify --format=iife --target=chrome100 --outfile=dist/app.js --log-level=warning
cp static/* dist/
cp node_modules/blockly/media/* dist/media/
