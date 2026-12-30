#!/bin/sh
#
# Copies the per-flavor Firebase config into the built app bundle.
# Run from the "Firebase config" Xcode build phase (Runner target).
set -eu

src="$SRCROOT/Firebase/$PRODUCT_BUNDLE_IDENTIFIER/GoogleService-Info.plist"
dest_dir="$TARGET_BUILD_DIR/$UNLOCALIZED_RESOURCES_FOLDER_PATH"
dest="$dest_dir/GoogleService-Info.plist"

rm -f "$dest"

if [ ! -f "$src" ]; then
	echo "warning: no $src; building without Firebase config"
	exit 0
fi

if ! bundle_id="$("${PLUTIL:-/usr/bin/plutil}" -extract BUNDLE_ID raw -o - "$src" 2>/dev/null)"; then
	echo "error: could not read BUNDLE_ID from GoogleService-Info.plist for $PRODUCT_BUNDLE_IDENTIFIER"
	exit 1
fi

if [ -z "$bundle_id" ] || [ "$bundle_id" != "$PRODUCT_BUNDLE_IDENTIFIER" ]; then
	echo "error: GoogleService-Info.plist BUNDLE_ID does not match $PRODUCT_BUNDLE_IDENTIFIER"
	exit 1
fi

mkdir -p "$dest_dir"
cp "$src" "$dest"
