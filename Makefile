ARCHS = armv7
TARGET = iphone:clang:11.4:7.0
THEOS_LAYOUT_DIR_NAME = package/data
THEOS ?= $(HOME)/theos

include $(THEOS)/makefiles/common.mk

TWEAK_NAME = TetherRev
TetherRev_FILES = device/src/TetherRevTweak.m
TetherRev_CFLAGS = -fobjc-arc -Idevice/src -fno-modules
TetherRev_FRAMEWORKS = Foundation UIKit
TetherRev_LDFLAGS = -undefined dynamic_lookup

include $(THEOS_MAKE_PATH)/tweak.mk

BUNDLE_NAME = TetherRevUI
TetherRevUI_FILES = device/src/TetherRevUI.m
TetherRevUI_CFLAGS = -fobjc-arc -Idevice/src -fno-modules
TetherRevUI_FRAMEWORKS = UIKit
TetherRevUI_PRIVATE_FRAMEWORKS = Preferences
TetherRevUI_INSTALL_PATH = /Library/PreferenceBundles
TetherRevUI_LDFLAGS = -undefined dynamic_lookup

include $(THEOS_MAKE_PATH)/bundle.mk

TOOL_NAME = tetherrevdhcp
tetherrevdhcp_FILES = device/src/TetherRevDHCP.c
tetherrevdhcp_FRAMEWORKS = CoreFoundation
tetherrevdhcp_INSTALL_PATH = /usr/bin

include $(THEOS_MAKE_PATH)/tool.mk

internal-stage::
	$(ECHO_NOTHING)mkdir -p $(THEOS_STAGING_DIR)/Library/PreferenceLoader/Preferences$(ECHO_END)
	$(ECHO_NOTHING)cp package/data/Library/PreferenceLoader/Preferences/TetherRev.plist $(THEOS_STAGING_DIR)/Library/PreferenceLoader/Preferences/TetherRev.plist$(ECHO_END)

after-install::
	install.exec "killall -9 SpringBoard"

before-package::
	$(ECHO_NOTHING)cp package/control/postinst package/control/prerm package/control/postrm $(THEOS_STAGING_DIR)/DEBIAN/$(ECHO_END)
