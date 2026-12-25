# Settings preferences

Open **Settings → TetherRev** after installing the Theos package and
respringing. The pane writes to `net.tetherrev.tetherrev` and posts
`net.tetherrev.preferences` after a change.

| Setting | Key | Default |
| --- | --- | --- |
| Enable TetherRev | `Enabled` | Off |
| Reverse WAN | `WAN` | Off on a fresh install |
| Show Blue Bar | `ShowBlueBar` | On |
| Use host proxy | `Proxy` | Off |
| USB interface | `Interface` | `auto` |

Existing preferences retain their saved values. **Show Blue Bar** lets iOS
display its native Personal Hotspot bar. Off hides the hotspot assertion
while TetherRev is enabled. The bar depends on iOS seeing an active client.

**Use host proxy** stores the preference. Automatic system proxy setup is
tracked in the [networking plan](networking-plan.md). For the current
explicit proxy, configure a proxy-aware client with the host address from
the [use-case guide](use-cases.md).
