#!/bin/bash
# Run only on a disposable macOS release runner, after compilation.
set -euo pipefail
umask 077
: "${RUNNER_TEMP:?}" "${VERSION:?}" "${MACOS_CERTIFICATE_P12_BASE64:?}" "${MACOS_CERTIFICATE_PASSWORD:?}"
: "${APPLE_API_KEY_P8_BASE64:?}" "${APPLE_API_KEY_ID:?}" "${APPLE_API_ISSUER_ID:?}"

work=$(mktemp -d "$RUNNER_TEMP/apple.XXXXXXXX")
keychain="$work/signing.keychain-db"
orig_keychains=()
while IFS= read -r kc; do
  kc=${kc#*\"}
  kc=${kc%\"*}
  [[ -n "$kc" ]] && orig_keychains+=("$kc")
done < <(security list-keychains -d user)

cleanup() {
  if (( ${#orig_keychains[@]} > 0 )); then
    security list-keychains -d user -s "${orig_keychains[@]}" >/dev/null 2>&1 || true
  fi
  security delete-keychain "$keychain" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

# Do not inherit the raw signing material in compiler or packaging processes.
cert_password=$MACOS_CERTIFICATE_PASSWORD
printf '%s' "$MACOS_CERTIFICATE_P12_BASE64" | tr -d ' \t\r\n' | /usr/bin/base64 -D > "$work/signing.p12"
printf '%s' "$APPLE_API_KEY_P8_BASE64" | tr -d ' \t\r\n' | /usr/bin/base64 -D > "$work/notary.p8"
[[ -s "$work/signing.p12" && -s "$work/notary.p8" ]] || { echo "::error::Decoded signing certificate or Apple API key is empty" >&2; exit 1; }
unset MACOS_CERTIFICATE_P12_BASE64 MACOS_CERTIFICATE_PASSWORD APPLE_API_KEY_P8_BASE64
password=$(openssl rand -hex 32)
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
if (( ${#orig_keychains[@]} > 0 )); then
  security list-keychains -d user -s "$keychain" "${orig_keychains[@]}"
else
  security list-keychains -d user -s "$keychain"
fi
echo "Importing signing certificate into temporary keychain..."
security import "$work/signing.p12" -k "$keychain" -P "$cert_password" -f pkcs12 -A -T /usr/bin/codesign -T /usr/bin/security
echo "Configuring keychain partition list..."
if ! security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$password" "$keychain" >/dev/null; then
  echo "::error::Failed to set key partition list. Checking identities in temporary keychain..." >&2
  security find-identity -p codesigning "$keychain" >&2 || true
  exit 1
fi
rm "$work/signing.p12"
unset cert_password password
identity=$(security find-identity -v -p codesigning "$keychain" | awk '/"Developer ID Application: /{print $2}')
if ! [[ "$identity" =~ ^[A-Fa-f0-9]{40}$ ]]; then
  echo "Expected exactly one valid Developer ID Application identity" >&2
  echo "--- valid codesigning identities ---" >&2
  security find-identity -v -p codesigning "$keychain" >&2 || true
  echo "--- all codesigning identities ---" >&2
  security find-identity -p codesigning "$keychain" >&2 || true
  exit 1
fi

# Secret material stays inside the 0700 work directory; packaged files use normal permissions.
umask 022

notarize_and_staple() {
  local submission="$1"
  local staple_target="$2"
  local label="$3"

  echo "Submitting $label to Apple Notary service..."
  set +e
  xcrun notarytool submit "$submission" --key "$work/notary.p8" \
    --key-id "$APPLE_API_KEY_ID" --issuer "$APPLE_API_ISSUER_ID" \
    --wait --timeout 20m --output-format json > "$work/status.json" 2> "$work/notary.err"
  local notary_rc=$?
  set -e
  local sub_id sub_status sub_msg
  sub_id=$(jq -r '.id // empty' "$work/status.json" 2>/dev/null || true)
  sub_status=$(jq -r '.status // empty' "$work/status.json" 2>/dev/null || true)
  sub_msg=$(jq -r '.message // empty' "$work/status.json" 2>/dev/null || true)
  echo "Notarization result for $label: rc=$notary_rc status=${sub_status:-unknown} id=${sub_id:-none} message=${sub_msg:-none}"
  if [[ "$notary_rc" -ne 0 || "$sub_status" != "Accepted" ]]; then
    if [[ -s "$work/notary.err" ]]; then
      echo "--- notarytool stderr ---" >&2
      cat "$work/notary.err" >&2
    fi
    if [[ -s "$work/status.json" ]]; then
      echo "--- notarytool status.json ---" >&2
      cat "$work/status.json" >&2
    fi
    if [[ -n "$sub_id" ]]; then
      echo "--- Apple notarization log ($sub_id) ---" >&2
      xcrun notarytool log "$sub_id" --key "$work/notary.p8" \
        --key-id "$APPLE_API_KEY_ID" --issuer "$APPLE_API_ISSUER_ID" >&2 || true
    fi
    echo "::error::Notarization failed for $label (rc=$notary_rc, status=${sub_status:-unknown}, id=${sub_id:-none})."
    exit 1
  fi

  echo "Stapling notarization ticket to $label..."
  local stapled=0
  for attempt in 1 2 3 4 5 6; do
    if xcrun stapler staple -v "$staple_target"; then
      stapled=1
      break
    fi
    if (( attempt < 6 )); then
      local wait_secs=$(( attempt * 10 ))
      echo "::warning::stapler staple failed for $label (attempt $attempt/6); retrying in ${wait_secs}s..." >&2
      sleep "$wait_secs"
    fi
  done
  if (( stapled != 1 )); then
    echo "::error::Failed to staple notarization ticket for $label after 6 attempts (submission id=${sub_id:-none})."
    exit 1
  fi
}

mkdir "$RUNNER_TEMP/notarized"
for arch in arm64 amd64; do
  target=darwin-$arch
  stage="$RUNNER_TEMP/$target"
  app="$stage/SJTU-MCP.app"
  cpu=$arch
  if [[ "$arch" == amd64 ]]; then cpu=x86_64; fi
  lipo "$app/Contents/MacOS/sjtu-mcp" -verify_arch "$cpu"
  [[ "$(plutil -extract SJTUReleaseVersion raw -o - "$app/Contents/Info.plist")" == "$VERSION" ]]
  [[ -s "$app/Contents/Resources/icon.icns" ]] || { echo "::error::Missing icon.icns in $app" >&2; exit 1; }

  echo "Signing $target ($app)..."
  codesign --force --sign "$identity" --keychain "$keychain" --options runtime --timestamp "$app"
  codesign --verify --strict --verbose=2 "$app"
  ditto -c -k --keepParent "$app" "$work/$target.zip"
  notarize_and_staple "$work/$target.zip" "$app" "$target app"

  # Verify the final tar round-trip, including the ticket, before any upload.
  echo "Verifying round-tripped $target archive..."
  dest="$RUNNER_TEMP/notarized/$target.tar.gz"
  node --input-type=module - "$stage" "$dest" <<'NODE'
import { archiveMacBundle } from "./scripts/mygo-updates.mjs";
archiveMacBundle(process.argv[2], process.argv[3]);
NODE
  mkdir "$work/$target"
  COPYFILE_DISABLE=1 tar -xzf "$dest" -C "$work/$target"
  restored="$work/$target/SJTU-MCP.app"
  codesign --verify --strict --verbose=2 -R='anchor apple generic and identifier "me.changyo.sjtumcp" and certificate leaf[field.1.2.840.113635.100.6.1.13] exists' "$restored"
  xcrun stapler validate "$restored"
  spctl --assess --type execute --verbose=2 "$restored"

  echo "Building and notarizing $target DMG..."
  dmg="$RUNNER_TEMP/notarized/$target.dmg"
  node scripts/macos-dmg.mjs "$restored" "$dmg" "SJTU-MCP"
  codesign --force --sign "$identity" --keychain "$keychain" --timestamp "$dmg"
  notarize_and_staple "$dmg" "$dmg" "$target dmg"
  codesign --verify --strict --verbose=2 "$dmg"
  xcrun stapler validate "$dmg"
  spctl --assess --type open --context context:primary-signature --verbose=2 "$dmg"
done
