#!/bin/bash

# Exit on error
set -e


# Build config-api
(
    cd packages/config-api
    npm run build
    npm run generate-types

    # Copy config API to finicky
    cd ../../
    cp packages/config-api/dist/finickyConfigAPI.js apps/finicky/src/assets/finickyConfigAPI.js
)

# Build finicky-ui
(
    cd packages/finicky-ui
    npm run build

    # Copy finicky-ui dist to finicky
    cd ../../

    # Ensure destination directory exists
    mkdir -p apps/finicky/src/assets/templates

    # Copy templates from dist to finicky app
    cp -r packages/finicky-ui/dist/* apps/finicky/src/assets/templates
)

# Determine app name based on target architecture (for CI builds)
if [ -n "$BUILD_TARGET_ARCH" ]; then
    APP_NAME="Finicky-${BUILD_TARGET_ARCH}.app"
else
    APP_NAME="Finicky.app"
fi


# Build the application
(
    # Get build information
    COMMIT_HASH=$(git rev-parse --short HEAD)
    BUILD_DATE=$(date -u '+%Y-%m-%d %H:%M:%S UTC')
    API_HOST=$(cat .env | grep API_HOST | cut -d '=' -f 2)


    export CGO_CFLAGS="-mmacosx-version-min=12.0"
    export CGO_LDFLAGS="-mmacosx-version-min=12.0"

    cd apps/finicky
    rm -rf build/${APP_NAME}
    mkdir -p build/${APP_NAME}/Contents/MacOS
    mkdir -p build/${APP_NAME}/Contents/Resources
    go build -C src \
        -ldflags \
        "-X 'finicky/version.commitHash=${COMMIT_HASH}' \
        -X 'finicky/version.buildDate=${BUILD_DATE}' \
        -X 'finicky/version.apiHost=${API_HOST}'" \
        -o ../build/${APP_NAME}/Contents/MacOS/Finicky
)

# Copy static assets
cp packages/config-api/dist/finicky.d.ts apps/finicky/build/${APP_NAME}/Contents/Resources/finicky.d.ts
# template-icon.pdf stays out: it is the source for create-icons.sh, and a loose
# file in Contents/ makes the bundle unsignable.
cp -r apps/finicky/assets/Info.plist apps/finicky/assets/Resources apps/finicky/build/${APP_NAME}/Contents/

# Sign local builds with a stable identity. macOS keys privacy grants (e.g. Full
# Disk Access, needed to read Chrome's profile list) to the signature; Go's
# default ad-hoc signature changes every build, so each rebuild would lose them.
# CI builds are signed later with Developer ID.
if [ -z "$CI" ]; then
    codesign --force --sign "${CODESIGN_IDENTITY:-Apple Development: willieabrams (SK7T8RBC64)}" apps/finicky/build/${APP_NAME}
fi

# Only replace existing app if not in CI (BUILD_TARGET_ARCH not set)
if [ -z "$BUILD_TARGET_ARCH" ]; then
    # Replace existing app
    rm -rf /Applications/Finicky.app
    cp -r apps/finicky/build/Finicky.app /Applications/
fi

echo "Build complete ✨"
