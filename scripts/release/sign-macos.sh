#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?VERSION is required}"
: "${APPLE_API_ISSUER_ID:?APPLE_API_ISSUER_ID is required}"
: "${APPLE_API_KEY_ID:?APPLE_API_KEY_ID is required}"
: "${APPLE_API_PRIVATE_KEY:?APPLE_API_PRIVATE_KEY is required}"
: "${APPLE_DEVELOPER_ID_CERTIFICATE_P12:?APPLE_DEVELOPER_ID_CERTIFICATE_P12 is required}"
: "${APPLE_DEVELOPER_ID_CERTIFICATE_PASSWORD:?APPLE_DEVELOPER_ID_CERTIFICATE_PASSWORD is required}"
: "${APPLE_DEVELOPER_ID_INSTALLER_P12:?APPLE_DEVELOPER_ID_INSTALLER_P12 is required}"
: "${APPLE_DEVELOPER_ID_INSTALLER_PASSWORD:?APPLE_DEVELOPER_ID_INSTALLER_PASSWORD is required}"

app_store_mode=${APP_STORE_MODE:-upload}
case "$app_store_mode" in
  skip) ;;
  upload)
    : "${APPLE_DISTRIBUTION_CERTIFICATE_P12:?APPLE_DISTRIBUTION_CERTIFICATE_P12 is required}"
    : "${APPLE_DISTRIBUTION_CERTIFICATE_PASSWORD:?APPLE_DISTRIBUTION_CERTIFICATE_PASSWORD is required}"
    : "${APPLE_INSTALLER_CERTIFICATE_P12:?APPLE_INSTALLER_CERTIFICATE_P12 is required}"
    : "${APPLE_INSTALLER_CERTIFICATE_PASSWORD:?APPLE_INSTALLER_CERTIFICATE_PASSWORD is required}"
    : "${APPLE_PROVISIONING_PROFILE:?APPLE_PROVISIONING_PROFILE is required}"
    ;;
  *)
    echo "Unsupported App Store mode: $app_store_mode" >&2
    exit 1
    ;;
esac

keychain="$RUNNER_TEMP/clustta-release.keychain-db"
keychain_password=$(openssl rand -hex 24)
api_key_directory="$HOME/.private_keys"
api_key="$api_key_directory/AuthKey_${APPLE_API_KEY_ID}.p8"
store_app="$RUNNER_TEMP/store/Clustta.app"
website_app="$RUNNER_TEMP/website/Clustta.app"

cleanup() {
  security delete-keychain "$keychain" >/dev/null 2>&1 || true
  rm -f "$api_key"
}
trap cleanup EXIT

security create-keychain -p "$keychain_password" "$keychain"
security set-keychain-settings -lut 21600 "$keychain"
security unlock-keychain -p "$keychain_password" "$keychain"
security list-keychains -d user -s "$keychain" login.keychain-db
mkdir -p "$api_key_directory"

import_certificate() {
  local encoded=$1
  local password=$2
  local path=$3
  printf '%s' "$encoded" | base64 --decode > "$path"
  security import "$path" -k "$keychain" -P "$password" -T /usr/bin/codesign -T /usr/bin/productbuild
  rm -f "$path"
}

import_certificate "$APPLE_DEVELOPER_ID_CERTIFICATE_P12" "$APPLE_DEVELOPER_ID_CERTIFICATE_PASSWORD" "$RUNNER_TEMP/developer-id.p12"
import_certificate "$APPLE_DEVELOPER_ID_INSTALLER_P12" "$APPLE_DEVELOPER_ID_INSTALLER_PASSWORD" "$RUNNER_TEMP/developer-id-installer.p12"
if [ "$app_store_mode" = "upload" ]; then
  import_certificate "$APPLE_DISTRIBUTION_CERTIFICATE_P12" "$APPLE_DISTRIBUTION_CERTIFICATE_PASSWORD" "$RUNNER_TEMP/apple-distribution.p12"
  import_certificate "$APPLE_INSTALLER_CERTIFICATE_P12" "$APPLE_INSTALLER_CERTIFICATE_PASSWORD" "$RUNNER_TEMP/apple-installer.p12"
fi
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$keychain_password" "$keychain"

mkdir -p "$(dirname "$website_app")"
ditto bin/clustta.app "$website_app"
xattr -cr "$website_app"

codesign --force --timestamp --options=runtime --keychain "$keychain" \
  --sign "Developer ID Application: Eaxum Creative LTD (XZHBM768JV)" \
  --entitlements build/darwin/developer-id.entitlements "$website_app/Contents/MacOS/clustta"
codesign --force --timestamp --options=runtime --keychain "$keychain" \
  --sign "Developer ID Application: Eaxum Creative LTD (XZHBM768JV)" \
  --entitlements build/darwin/developer-id.entitlements "$website_app"
codesign --verify --deep --strict --verbose=4 "$website_app"
productbuild --keychain "$keychain" \
  --sign "Developer ID Installer: Eaxum Creative LTD (XZHBM768JV)" \
  --component "$website_app" /Applications "bin/clustta-${VERSION}-mackintosh.pkg"

printf '%s' "$APPLE_API_PRIVATE_KEY" > "$api_key"
chmod 600 "$api_key"
xcrun notarytool submit "bin/clustta-${VERSION}-mackintosh.pkg" \
  --key "$api_key" --key-id "$APPLE_API_KEY_ID" --issuer "$APPLE_API_ISSUER_ID" --wait
xcrun stapler staple "bin/clustta-${VERSION}-mackintosh.pkg"
xcrun stapler validate "bin/clustta-${VERSION}-mackintosh.pkg"

if [ "$app_store_mode" = "upload" ]; then
  mkdir -p "$(dirname "$store_app")"
  ditto bin/clustta.app "$store_app"
  printf '%s' "$APPLE_PROVISIONING_PROFILE" | base64 --decode > "$store_app/Contents/embedded.provisionprofile"
  xattr -cr "$store_app"
  codesign --force --timestamp --options=runtime --keychain "$keychain" \
    --sign "Apple Distribution: Eaxum Creative LTD (XZHBM768JV)" \
    --entitlements build/darwin/app-store.entitlements "$store_app"
  productbuild --keychain "$keychain" \
    --sign "3rd Party Mac Developer Installer: Eaxum Creative LTD (XZHBM768JV)" \
    --component "$store_app" /Applications "bin/clustta-${VERSION}-mac-app-store.pkg"
  xcrun altool --upload-app \
    --file "bin/clustta-${VERSION}-mac-app-store.pkg" \
    --type macos \
    --apiKey "$APPLE_API_KEY_ID" \
    --apiIssuer "$APPLE_API_ISSUER_ID"
fi
