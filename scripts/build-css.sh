#!/usr/bin/env bash
set -euo pipefail

npx -y @tailwindcss/cli -i web/styles/input.css -o web/static/css/app.css --minify
ls -lh web/static/css/app.css web/static/js/app.js
