#!/bin/sh
# Builds the two files HolyArrs' developer mode needs into build/taste/.
set -eu
cd "$(dirname "$0")"
GOOS= GOARCH= go run ./tools/name
out=build/taste
mkdir -p "$out"
CGO_ENABLED=0 GOOS=linux GOARCH="${GOARCH:-amd64}" go build -trimpath -o "$out/plugin" .
# Developer mode ignores icon_file, so the icon goes into the manifest itself.
node -e '
const fs = require("fs"), m = JSON.parse(fs.readFileSync("holyarrs-plugin.json", "utf8"));
m.icon = "data:image/svg+xml;base64," + fs.readFileSync(m.icon_file).toString("base64"); delete m.icon_file;
fs.writeFileSync(process.argv[1] + "/holyarrs-plugin.json", JSON.stringify(m, null, 2));' "$out"
echo "built $out"
