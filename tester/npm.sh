#!/usr/bin/env bash
set -e -o pipefail

DEPENDENCIES=(docker)
PULL_POLICY="${PULL_POLICY:-always}"
REPOSITORY_NAME="subprime-game"
CONTAINER_NAME="${REPOSITORY_NAME}-npm-tests-$BASHPID"
SCRIPT_DIR="$(dirname "$(realpath "$0")")"

# help message
for ARGUMENT in "$@"; do
    if [ "$ARGUMENT" == "-h" ] || [ "$ARGUMENT" == "--help" ]; then
        echo "usage: $(basename "$0")"
        echo "Test npm project in docker."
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

function cleanup {
    docker stop "$CONTAINER_NAME" &> /dev/null || true
}
trap cleanup EXIT

PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_DIR"
mkdir --parents test-results

docker run --pull "$PULL_POLICY" --rm \
    --volume "${PROJECT_DIR}:/media/workdir" \
    --workdir /media/workdir/frontend \
    madebytimo/nodejs \
    bash -c 'set -e -o pipefail
    npm install
    ERROR_EXIT_CODE=0
    npm run test -- --reporter minimal || ERROR_EXIT_CODE="$$"
    npm run check
    exit "$ERROR_EXIT_CODE"
    '
