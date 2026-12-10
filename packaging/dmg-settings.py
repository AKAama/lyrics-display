# dmgbuild settings for the lyrics-display installer window.
# https://dmgbuild.readthedocs.io/en/latest/settings.html
#
# Used by packaging/build-app.sh. The window is sized to the background image
# (660x400 logical pixels), so the icons line up with the artwork.

import os

# dmgbuild execs this file, so __file__ is not available. build-app.sh passes
# the packaging directory through the environment instead.
HERE = os.environ["DMG_SETTINGS_DIR"]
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

# Keep the window the same size as the artwork so it fills the window exactly
# instead of being tiled or cropped.
window_rect = ((200, 120), (660, 400))

# The artwork has no icon placeholders, only a small decorative arrow centred at
# (346, 203) that points from the app towards Applications. The left third is the
# flattest area of the image, so the app goes there; the right side carries the
# melody lines. The y is the icon centre and the name label sits below it, so
# aim a little above the arrow's centre to make the icon itself look level with
# it.
icon_locations = {
    APP_NAME: (165, 195),
    "Applications": (495, 195),
}

background = os.path.join(HERE, "background_660x400.tiff")

default_view = "icon-view"
show_status_bar = False
show_tab_view = False
show_toolbar = False
show_pathbar = False
show_sidebar = False

icon_size = 96
text_size = 12
