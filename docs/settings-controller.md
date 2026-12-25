# PreferenceLoader wiring

`/Library/PreferenceLoader/Preferences/TetherRev.plist` opens
`TetherRevController` from
`/Library/PreferenceBundles/TetherRevUI.bundle/TetherRevUI`. The bundle's
`Info.plist` names the executable and principal class. `Root.plist`
supplies the rows and their Objective-C getter and setter selectors.

The setter synchronizes `net.tetherrev.tetherrev` and posts
`net.tetherrev.preferences`. The SpringBoard tweak uses that notification
to refresh hotspot state and the blue bar. The launch daemon reads the
mobile user's preferences on its poll interval.

The iPad owner confirmed this bundle layout works in test2. Preserve
the same [Theos build](linux-theos-toolchain.md) when changing the pane.
[Preference keys](settings.md).
