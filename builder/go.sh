#!/usr/bin/env bash
set -e -o pipefail

DEPENDENCIES=(docker)
PLATFORMS=(darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64)
PULL_POLICY="${PULL_POLICY:-always}"
REPOSITORY_NAME="subprime-game"
SCRIPT_DIR="$(dirname "$(realpath "$0")")"

# help message
for ARGUMENT in "$@"; do
    if [ "$ARGUMENT" == "-h" ] || [ "$ARGUMENT" == "--help" ]; then
        echo "usage: $(basename "$0") [ARGUMENT...]"
        echo "Build go project in docker."
        echo "ARGUMENT can be:"
        echo "    --platform PLATFORM Build only for specified platform."
        exit
    fi
done

# check dependencies
for CMD in "${DEPENDENCIES[@]}"; do
    if [[ -z "$(which "$CMD")" ]]; then
        echo "\"${CMD}\" is missing!"
        exit 1
    fi
done

# check arguments
while [[ -n "$1" ]]; do
    if [[ "$1" = "--platform" ]]; then
        shift
        PLATFORMS=("$1")
    elif [[ "$1" = "--update-base" ]]; then
        exit
    fi
    shift
done

PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_DIR"
VERSION="$(cat Version.txt)"
mkdir --parents builds

docker run --pull "$PULL_POLICY" --rm \
    --env "GOCACHE=/media/build-cache/gocache" \
    --env "GOPATH=/media/build-cache/gopath" \
    --env "VERSION=$VERSION" \
    --volume "${REPOSITORY_NAME}-build-cache:/media/build-cache" \
    --volume "${PROJECT_DIR}:/media/workdir" \
    --workdir /media/workdir/backend \
    madebytimo/go \
    bash -c "set -e
    for PLATFORM in ${PLATFORMS[*]}; do
        for COMMAND in ./cmd/*; do
            echo \"Building \${COMMAND#./cmd/} for \${PLATFORM}\"
            OUTPUT=\"../builds/\${COMMAND#./cmd/}-${VERSION}-\${PLATFORM//'/'/-}\"
            if [[ \${PLATFORM%/*} == windows ]]; then
                OUTPUT+=.exe
            fi
            GOARCH=\${PLATFORM#*/} GOOS=\${PLATFORM%/*} \
                go build -o \"\${OUTPUT}\" -trimpath \"\${COMMAND}\"
        done
    done"
