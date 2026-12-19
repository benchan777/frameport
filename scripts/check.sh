#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
python3 -B -m unittest discover -s scripts -p "test_*.py"
go test -mod=vendor -count=1 ./...
if [[ $(uname -s) == Darwin ]]; then
    bash mac/build.sh
    build/native/Frameport.app/Contents/MacOS/Frameport --smoke-test
else
    go test -mod=vendor -count=1 -tags 'mactest mobiletest' ./...
fi
