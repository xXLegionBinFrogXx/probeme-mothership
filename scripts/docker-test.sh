#!/bin/sh
# Builds libprobeme + mothership in a Linux container and runs
# `make test integration` there.
#   scripts/docker-test.sh [amd64|arm64] [path/to/libprobeme]
# The non-native architecture runs under emulation (Docker Desktop/binfmt).
set -eu

cd "$(dirname "$0")/.."

ARCH=${1:-amd64}
LIBPROBEME=${2:-../libprobeme}
TAG=probeme-mothership-test:$ARCH

[ -f "$LIBPROBEME/include/probeme.h" ] || {
	echo "libprobeme checkout not found at $LIBPROBEME" >&2
	exit 1
}

docker build --platform "linux/$ARCH" \
	--build-context libprobeme="$LIBPROBEME" \
	-f test/docker/Dockerfile -t "$TAG" .
docker run --rm --platform "linux/$ARCH" "$TAG"
