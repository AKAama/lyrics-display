#!/bin/bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
APP_NAME="lyrics-display"
VERSION="${VERSION:-dev}"
COMMIT="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo local)"
BUILD_DATE="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}"

DIST="$ROOT/dist"
APP="$DIST/${APP_NAME}.app"
ENTITLEMENTS="$ROOT/packaging/entitlements.plist"
MAKE_DMG=0
NOTARIZE=0

for arg in "$@"; do
  case "$arg" in
    --dmg) MAKE_DMG=1 ;;
    --notarize) NOTARIZE=1 ;;
    *) echo "未知参数: $arg" >&2; exit 1 ;;
  esac
done

# Developer ID 身份优先；找不到就退回 ad-hoc（仅本机调试，公证会失败）。
SIGN_IDENTITY="${SIGN_IDENTITY:-}"
if [[ -z "$SIGN_IDENTITY" ]]; then
  SIGN_IDENTITY="$(security find-identity -v -p codesigning 2>/dev/null \
    | sed -n 's/.*"\(Developer ID Application:[^"]*\)".*/\1/p' | head -1)"
fi
NOTARY_PROFILE="${NOTARY_PROFILE:-lyrics-display}"
# Fall back to explicit App Store Connect API credentials when no keychain
# profile is available (a locked keychain or a non-interactive shell cannot read
# it). Set these in the environment or in packaging/notary.env, which is
# gitignored because it holds the path to the private key.
NOTARY_KEY="${NOTARY_KEY:-}"
NOTARY_KEY_ID="${NOTARY_KEY_ID:-}"
NOTARY_ISSUER="${NOTARY_ISSUER:-}"
if [[ -f "$ROOT/packaging/notary.env" ]]; then
  # shellcheck disable=SC1091
  source "$ROOT/packaging/notary.env"
fi

if [[ "$NOTARIZE" -eq 1 && -z "$SIGN_IDENTITY" ]]; then
  echo "未找到 Developer ID Application 签名身份，无法公证" >&2
  exit 1
fi

# notarytool_args echoes the credentials to use: the keychain profile when it is
# readable, otherwise the API key arguments.
notarytool_args() {
  if xcrun notarytool history --keychain-profile "$NOTARY_PROFILE" >/dev/null 2>&1; then
    echo "--keychain-profile $NOTARY_PROFILE"
    return
  fi
  if [[ -n "$NOTARY_KEY" && -n "$NOTARY_KEY_ID" && -n "$NOTARY_ISSUER" && -f "$NOTARY_KEY" ]]; then
    echo "--key $NOTARY_KEY --key-id $NOTARY_KEY_ID --issuer $NOTARY_ISSUER"
    return
  fi
  return 1
}

if [[ "$NOTARIZE" -eq 1 ]]; then
  if ! NOTARY_ARGS="$(notarytool_args)"; then
    echo "无法读取公证凭据：既没有钥匙串 profile \"$NOTARY_PROFILE\"，" >&2
    echo "也没有设置 NOTARY_KEY / NOTARY_KEY_ID / NOTARY_ISSUER" >&2
    exit 1
  fi
  echo "    公证凭据: $NOTARY_ARGS"
fi

# dmgbuild writes the Finder window layout (.DS_Store) and background image
# straight into the image, so no AppleScript/Finder automation permission is
# needed. Requires `pip install --user dmgbuild`.
build_pretty_dmg() {
  local out="$1"
  command -v python3 >/dev/null 2>&1 || return 1
  python3 -c "import dmgbuild" >/dev/null 2>&1 || return 1

  # dmgbuild mounts the new image to write it. If a volume with the same name
  # is already mounted, macOS mounts this one as "lyrics-display 1" and the
  # background alias is baked with that name, so the artwork never shows up.
  for v in "/Volumes/${APP_NAME}"*; do
    [[ -d "$v" ]] && hdiutil detach "$v" -force >/dev/null 2>&1
  done

  APP_PATH="$APP" DMG_SETTINGS_DIR="$ROOT/packaging" python3 -m dmgbuild \
    -s "$ROOT/packaging/dmg-settings.py" \
    "$APP_NAME" "$out"
}

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

echo "==> 编译 ${APP_NAME} (${VERSION})"
(
  cd "$ROOT"
  CGO_ENABLED=1 go build -ldflags "$LDFLAGS" -o "$APP/Contents/MacOS/${APP_NAME}" .
)

echo "==> 写入 Info.plist"
sed "s/__VERSION__/${VERSION}/g" "$ROOT/packaging/Info.plist" > "$APP/Contents/Info.plist"

if [[ -f "$ROOT/packaging/AppIcon.icns" ]]; then
  echo "==> 复制 AppIcon.icns"
  cp "$ROOT/packaging/AppIcon.icns" "$APP/Contents/Resources/AppIcon.icns"
else
  ICON_SRC=""
  for candidate in "$ROOT/packaging/icon.png" "$ROOT/packaging/icon.jpg"; do
    if [[ -f "$candidate" ]]; then
      ICON_SRC="$candidate"
      break
    fi
  done

  if [[ -n "$ICON_SRC" ]]; then
    echo "==> 生成 AppIcon.icns"
    ICONSET="$DIST/AppIcon.iconset"
    rm -rf "$ICONSET"
    mkdir -p "$ICONSET"
    for size in 16 32 128 256 512; do
      sips -z "$size" "$size" "$ICON_SRC" --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
      sips -z $((size * 2)) $((size * 2)) "$ICON_SRC" --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
    done
    if iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns" 2>/dev/null; then
      rm -rf "$ICONSET"
    else
      echo "iconutil 不可用，改用 sips 生成 icns"
      sips -s format icns "$ICON_SRC" --out "$APP/Contents/Resources/AppIcon.icns" >/dev/null
      rm -rf "$ICONSET"
    fi
  else
    echo "==> 未找到 packaging/AppIcon.icns，跳过图标"
  fi
fi

echo "==> 签名"
if [[ -n "$SIGN_IDENTITY" ]]; then
  echo "    身份: $SIGN_IDENTITY"
  codesign --force --options runtime --timestamp \
    --entitlements "$ENTITLEMENTS" \
    --sign "$SIGN_IDENTITY" "$APP"
else
  echo "    未找到 Developer ID，退回 ad-hoc 签名（仅本机可用，Gatekeeper 会拦截）"
  codesign --force --deep --sign - --timestamp=none "$APP" >/dev/null
fi

codesign --verify --deep --strict --verbose=2 "$APP"

if [[ "$NOTARIZE" -eq 1 ]]; then
  # 先给 .app 本体公证并贴票：只公证 DMG 的话，从 DMG 拖出的 app 在离线环境下
  # 仍然过不了 Gatekeeper。
  ZIP="$DIST/${APP_NAME}-${VERSION}.zip"
  rm -f "$ZIP"
  ditto -c -k --keepParent "$APP" "$ZIP"

  echo "==> 公证 .app（通常需要 1-5 分钟）"
  xcrun notarytool submit "$ZIP" $NOTARY_ARGS --wait

  echo "==> 装订 .app 票据"
  xcrun stapler staple "$APP"
  xcrun stapler validate "$APP"
  rm -f "$ZIP"
fi

echo "==> 完成: $APP"

if [[ "$MAKE_DMG" -eq 1 ]]; then
  DMG="$DIST/${APP_NAME}-${VERSION}.dmg"
  rm -f "$DMG"

  echo "==> 制作 DMG"
  if ! build_pretty_dmg "$DMG"; then
    echo "dmgbuild 不可用或失败，改用 hdiutil 生成无样式 DMG" >&2
    STAGE="$DIST/dmg-stage"
    rm -rf "$STAGE"
    mkdir -p "$STAGE"
    cp -R "$APP" "$STAGE/${APP_NAME}.app"
    ln -sf /Applications "$STAGE/Applications"
    if ! hdiutil create -volname "$APP_NAME" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null 2>&1; then
      echo "hdiutil create 失败，.app 仍可直接使用: $APP" >&2
      exit 1
    fi
    rm -rf "$STAGE"
  fi

  if [[ -n "$SIGN_IDENTITY" ]]; then
    echo "==> 签名 DMG"
    codesign --force --timestamp --sign "$SIGN_IDENTITY" "$DMG"
  fi

  if [[ "$NOTARIZE" -eq 1 ]]; then
    echo "==> 公证 DMG（通常需要 1-5 分钟）"
    xcrun notarytool submit "$DMG" $NOTARY_ARGS --wait

    echo "==> 装订 DMG 票据"
    xcrun stapler staple "$DMG"
    xcrun stapler validate "$DMG"
  fi

  echo "==> 完成: $DMG"
fi
