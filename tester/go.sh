#!/usr/bin/env bash
set -e -o pipefail

DEPENDENCIES=(docker)
PULL_POLICY="${PULL_POLICY:-always}"
REPOSITORY_NAME="subprime-game"
CONTAINER_NAME="${REPOSITORY_NAME}-go-tests-$BASHPID"
SCRIPT_DIR="$(dirname "$(realpath "$0")")"

# Help message
for ARGUMENT in "$@"; do
    if [ "$ARGUMENT" == "-h" ] || [ "$ARGUMENT" == "--help" ]; then
        echo "Usage: $(basename "$0")"
        echo "Run go tests in docker."
        exit 0
    fi
done

# Check dependencies
for CMD in "${DEPENDENCIES[@]}"; do
    if [[ -z "$(which "$CMD")" ]]; then
        echo "Error: \"${CMD}\" is missing!" >&2
        exit 10
    fi
done



PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

cd "$PROJECT_DIR"
mkdir --parents test-results

docker run --interactive --name "$CONTAINER_NAME" --pull "$PULL_POLICY" --read-only --rm \
    --env "GOCACHE=/media/build-cache/gocache" \
    --env "GOPATH=/media/build-cache/gopath" \
    --tmpfs /tmp:exec \
    --volume "${REPOSITORY_NAME}-build-cache:/media/build-cache" \
    --volume "${PROJECT_DIR}:/media/workdir" \
    --workdir /media/workdir/backend \
    docker.io/madebytimo/go \
    bash -c 'set -e -o pipefail
    ERROR_EXIT_CODE=0
    go test ./... || ERROR_EXIT_CODE=$?
    go vet ./...
    exit "$ERROR_EXIT_CODE"
    '
