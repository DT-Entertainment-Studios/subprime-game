#!/usr/bin/env bash
set -e -o pipefail

LAST_SCRIPTS=(docker.sh)
SCRIPT_DIR="$(dirname "$(realpath "$0")")"

# help message
for ARGUMENT in "$@"; do
    if [ "$ARGUMENT" == "-h" ] || [ "$ARGUMENT" == "--help" ]; then
        echo "usage: $(basename "$0")"
        echo "Run all scripts in the same folder."
        echo "All arguments are passed to the build scripts."
        exit
    fi
done

function run {
    echo "Start \"$(basename "${1}")\"" >&2
    "$@"
    echo "Finished \"$(basename "${1}")\"" >&2
}

mapfile -t BUILD_SCRIPTS -d '' < <(find "$SCRIPT_DIR" -name '*.sh' -not -name "$(basename "$0")")

SECOND_RUN=()
for BUILD_SCRIPT in "${BUILD_SCRIPTS[@]}"; do
    if [[ " ${LAST_SCRIPTS[*]} " == *" $(basename "$BUILD_SCRIPT") "* ]]; then
        SECOND_RUN+=( "$BUILD_SCRIPT" )
        continue
    fi
    run "$BUILD_SCRIPT" "$@"
done

for BUILD_SCRIPT in "${SECOND_RUN[@]}"; do
    run "$BUILD_SCRIPT" "$@"
done
