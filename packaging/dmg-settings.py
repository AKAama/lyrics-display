# dmgbuild settings for the lyrics-display installer window.
# https://dmgbuild.readthedocs.io/en/latest/settings.html
#
# Used by packaging/build-app.sh. The window is sized to the built-in arrow
# background (640x240 logical pixels), so the icons line up with the arrow.

import os

APP_PATH = os.environ["APP_PATH"]
APP_NAME = os.path.basename(APP_PATH)

# UDZO is the compressed read-only format users expect from a download.
format = "UDZO"
# HFS+ keeps the .background reference working; APFS images cannot be blessed
# and some older macOS versions refuse to open them.
filesystem = "HFS+"

files = [APP_PATH]
symlinks = {"Applications": "/Applications"}

# Shown as the volume icon in the sidebar and the title bar.
badge_icon = APP_PATH

# The arrow background is 640x240; keep the window the same size so the
# artwork fills it exactly instead of being tiled or cropped.
window_rect = ((200, 120), (640, 240))

# The arrow in builtin-arrow spans x 267-390 and y 82-150, centred at (328, 116).
# The y here is the icon centre, and the name label sits below it, so aim a
# little above the arrow's centre to make the icon itself look level with it.
icon_locations = {
    APP_NAME: (160, 108),
    "Applications": (480, 108),
}

background = "builtin-arrow"

default_view = "icon-view"
show_status_bar = False
show_tab_view = False
show_toolbar = False
show_pathbar = False
show_sidebar = False

icon_size = 96
text_size = 12
