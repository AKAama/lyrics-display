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

if [[ "$NOTARIZE" -eq 1 && -z "$SIGN_IDENTITY" ]]; then
  echo "未找到 Developer ID Application 签名身份，无法公证" >&2
  exit 1
fi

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
  xcrun notarytool submit "$ZIP" --keychain-profile "$NOTARY_PROFILE" --wait

  echo "==> 装订 .app 票据"
  xcrun stapler staple "$APP"
  xcrun stapler validate "$APP"
  rm -f "$ZIP"
fi

echo "==> 完成: $APP"

if [[ "$MAKE_DMG" -eq 1 ]]; then
  STAGE="$DIST/dmg-stage"
  DMG="$DIST/${APP_NAME}-${VERSION}.dmg"
  rm -rf "$STAGE" "$DMG"
  mkdir -p "$STAGE"
  cp -R "$APP" "$STAGE/${APP_NAME}.app"
  ln -sf /Applications "$STAGE/Applications"

  echo "==> 制作 DMG"
  if ! hdiutil create -volname "$APP_NAME" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null 2>&1; then
    echo "hdiutil create 失败，.app 仍可直接使用: $APP" >&2
    exit 1
  fi
  rm -rf "$STAGE"

  if [[ -n "$SIGN_IDENTITY" ]]; then
    echo "==> 签名 DMG"
    codesign --force --timestamp --sign "$SIGN_IDENTITY" "$DMG"
  fi

  if [[ "$NOTARIZE" -eq 1 ]]; then
    echo "==> 公证 DMG（通常需要 1-5 分钟）"
    xcrun notarytool submit "$DMG" --keychain-profile "$NOTARY_PROFILE" --wait

    echo "==> 装订 DMG 票据"
    xcrun stapler staple "$DMG"
    xcrun stapler validate "$DMG"
  fi

  echo "==> 完成: $DMG"
fi
