#!/usr/bin/env bash
set -e -o pipefail

APPLICATION_NAME="subprime-game-frontend"
BUILDER_EXPORT_ARCHIVE="${BUILDER_EXPORT_ARCHIVE:-true}"
COMPRESS_COMMAND=(compress.sh)
DEPENDENCIES=(docker)
PULL_POLICY="${PULL_POLICY:-always}"
REPOSITORY_NAME="subprime-game"
CONTAINER_NAME="${REPOSITORY_NAME}-npm-build-$BASHPID"
SCRIPT_DIR="$(dirname "$(realpath "$0")")"
WORKING_DIR="${TMPDIR:-/tmp}/temp-$(basename "$0")-$BASHPID"

# help message
for ARGUMENT in "$@"; do
    if [ "$ARGUMENT" == "-h" ] || [ "$ARGUMENT" == "--help" ]; then
        echo "usage: $(basename "$0")"
        echo "Build npm project in docker."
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
    rm -f -r "$WORKING_DIR"
}
trap cleanup EXIT

# check arguments
while [[ -n "$1" ]]; do
    if [[ "$1" = "--update-base" ]]; then
        exit
    fi
    shift
done

mkdir "$WORKING_DIR"

PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_DIR"
VERSION="$(cat Version.txt)"
mkdir --parents builds

if [[ -z "$(which "${COMPRESS_COMMAND[0]}")" ]]; then
    CONTAINER_NAME="$(basename "${PROJECT_DIR}")-builder-$(basename "$0")"
    COMPRESS_COMMAND=(
        docker run --interactive --name "$CONTAINER_NAME" --pull "$PULL_POLICY" --read-only --rm \
            --tmpfs "/media/user/.cache:size=64M" \
            --volume "${WORKING_DIR}:${WORKING_DIR}" \
            --volume "${PROJECT_DIR}:/media/workdir" \
            --workdir /media/workdir
            docker.io/madebytimo/scripts compress.sh
    )
fi

docker run --pull "$PULL_POLICY" --rm \
    --env BUILDER_OUTPUT_DIR="${WORKING_DIR}/${APPLICATION_NAME}-${VERSION}" \
    --volume "${PROJECT_DIR}:/media/workdir" \
    --volume "${WORKING_DIR}:${WORKING_DIR}" \
    --workdir /media/workdir/frontend \
    madebytimo/nodejs \
    bash -c "set -e -o pipefail
    npm install
    npm run build
    chown --recursive '${UID}:${UID}' '${WORKING_DIR}'
    "

if [[ "$BUILDER_EXPORT_ARCHIVE" == true ]]; then
    OUTPUT="builds/${APPLICATION_NAME}-${VERSION}.tar.zst"
    rm -f "$OUTPUT"
    "${COMPRESS_COMMAND[@]}" --output "$OUTPUT" \
        "${WORKING_DIR}/${APPLICATION_NAME}-${VERSION}"
fi
