#!/usr/bin/env bash
# Run only in the main-branch release environment on a hosted macOS runner.
set -euo pipefail
for secret in MACOS_CERTIFICATE_P12_BASE64 MACOS_CERTIFICATE_PASSWORD NOTARY_KEY_P8 NSGO_NOTARY_KEY_ID NSGO_NOTARY_ISSUER; do
  if [[ -z "${!secret:-}" ]]; then
    printf '::warning::Missing %s; skipping Developer ID signing and Apple notarization.\n' "$secret"
    exit 0
  fi
done

umask 077
work=$(mktemp -d "$RUNNER_TEMP/macos-sign.XXXXXX")
keychain="$work/release.keychain-db"
cleanup() {
  security delete-keychain "$keychain" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
printf '%s' "$MACOS_CERTIFICATE_P12_BASE64" | base64 -D > "$work/signing.p12"
export NSGO_NOTARY_KEY="$work/AuthKey.p8"
printf '%s\n' "$NOTARY_KEY_P8" > "$NSGO_NOTARY_KEY"
unset MACOS_CERTIFICATE_P12_BASE64 NOTARY_KEY_P8

password=$(openssl rand -hex 32)
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 7200 "$keychain"
security unlock-keychain -p "$password" "$keychain"
security import "$work/signing.p12" -k "$keychain" -P "$MACOS_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
unset MACOS_CERTIFICATE_PASSWORD
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$password" "$keychain" >/dev/null
security list-keychains -d user -s "$keychain"
identity=$(security find-identity -v -p codesigning "$keychain" | awk '/"Developer ID Application: / { print $2 }')
if [[ ! "$identity" =~ ^[[:xdigit:]]{40}$ ]]; then
  printf '%s\n' 'Expected exactly one valid Developer ID Application identity and private key in the .p12.' >&2
  exit 1
fi

# Store credentials only in the temporary signing keychain. MyGo signs nested
# code and the DMG, waits for acceptance and staples both tickets.
xcrun notarytool store-credentials shell-release --keychain "$keychain" \
  --key "$NSGO_NOTARY_KEY" --key-id "$NSGO_NOTARY_KEY_ID" --issuer "$NSGO_NOTARY_ISSUER"
jq --arg kc "$keychain" '.macos.notarize = {keychainProfile:"shell-release", keychain:$kc}' mygo.json > "$work/mygo.json"
cp "$work/mygo.json" mygo.json
go tool mygo build -platform darwin/arm64 -sign "$identity"
printf 'notarized=true\n' >> "$GITHUB_OUTPUT"
