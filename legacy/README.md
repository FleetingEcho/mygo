# legacy

The native UI of before 1.0, with the fork's changes, on 1.0's core, for
apps not yet ported to 1.0's retained `ui`:

| Here | In 1.0 |
|---|---|
| `legacy/ui` and the packages under it | `ui` |
| `legacy/plugins/terminal` | `plugins/terminal` |
| `legacy/plugins/updater`, `legacy/plugins/updater/native` | `plugins/updater` |

An app uses these or 1.0's, not both: both attach a window's content and
register plugins of the same names.

The code is that of `lazygitGo-development` (9b8d704c) with the import
paths changed. Beyond that:

- `ui/gpu_linux.go` draws with 1.0's Vulkan renderer, GtkGLArea being gone
  (`ui/window.go` draws a deferred frame again);
- `mygo dev` keeps no state across restarts (`ui/devstate.go`).

Fixes 1.0 makes to its core reach these packages; fixes to its `ui` do not.
