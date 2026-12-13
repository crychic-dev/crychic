# Material 3 and platform controls Specification

## Purpose

Keep one recognizable Pingwink interface while using the host's input, accessibility and standard controls. D1–D5 define the shared behavior and the Linux-specific obligations.

## Requirements

### Requirement: One adaptive Material interface

Pingwink SHALL apply D1–D5 to the same pages on every desktop target. It MUST NOT select pages by operating system or expose a control style preference. Follow E1–E5, C1–C6, N3 and V3–V5. Use Material 3 rounded groups, legible titles and supporting text, flat monochrome symbols and desktop interaction conventions. Do not copy mobile system chrome.

#### Scenario: Reflow during editing

- **WHEN** text scale changes while a field has focus
- **THEN** the field reflows without losing its selection, focus or access to its actions

### Requirement: Native controls within Material groups

For each standard control Pingwink SHALL prefer a system widget when the pinned public nsgo API supports it and it satisfies D2–D5. Otherwise it SHALL render the shared Material control in the same place with the same behavior. A native rendering backend alone MUST NOT count as a system widget.

#### Scenario: Change Blur on macOS

- **GIVEN** a macOS host whose system switch meets D2–D5
- **WHEN** the user opens Appearance and clicks the Blur label, clicks the switch, or presses Space with the switch focused
- **THEN** the Material group contains one AppKit `NSSwitch` for Blur, each activation changes Blur once, and the Animations choice is unchanged
- **AND** keyboard traversal and VoiceOver expose one named switch with its current state, not an extra row button

#### Scenario: No usable system switch

- **GIVEN** the user can change Blur
- **WHEN** the host lacks a system switch or its switch cannot meet the interaction, accessibility or appearance contract
- **THEN** the same row exposes one working Material switch, not an empty slot, a disabled substitute or two controls
- **AND** label activation, keyboard navigation, preference updates and persistence errors follow the same path

#### Scenario: A stale or disabled activation

- **WHEN** the switch is disabled, its visit closes or its target changes before activation completes
- **THEN** no preference is changed by that activation and no replacement control receives the event

## D1. Desktop facts

`internal/ui/runtime` binds `internal/appearance`, toolkit facts and preferences once per window in `BindDesign`. Deliver changes on the window queue, coalesce repeats, clear stale facts on service loss and release listeners on close. Use documented sources for the actual host. Distinguish unknown, explicit off, no preference and opaque black. Validate channels and opacity; no polling, private theme inspection, desktop mutation or invented system palette. Respect increased contrast, reduced transparency and reduced motion independently of color source.

Bind both resolved polarities, effective polarity, blur and reduced motion to one `material.Design`. `Design.Attach` provides the same read-only values and framework theme to another scope without subscribing again. Do not rebuild a palette for a language, navigation or inactive source change. Share these inputs with preview, never desktop effects or new listeners.

### Linux sources and threading

Prefer public [portal settings](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.Settings.html) for polarity, accent and contrast, then only available public toolkit values (GtkSettings gtk-accent-color since 4.24), then framework/system defaults.

Distinguish absent or malformed portal values from present no-preference (0 or a reserved unsigned value) for color-scheme, contrast and reduced-motion. 1 requests dark, increased contrast or reduced motion, respectively; color-scheme 2 requests light. A no-preference result permits toolkit fallback. An explicit off in one source is different from no preference. Honor accessibility requests from nsgo even when a color source is pinned. Check both GTK version and public property availability before subscribing. The nsgo graph is not the GTK main thread. Queue toolkit property subscriptions, reads, widget inspection, style provider changes and cleanup on GLib's default main context. Marshal immutable results back with the graph's post function. Never block either thread waiting for the other. Observe the Settings portal without requesting service activation at proxy creation or when reading values. With no owner, publish unknown portal facts immediately, keep the listener for a later owner and apply toolkit fallbacks. Ignore late delivery and close before initial subscription. Do not initialize GTK for a headless model.

## D2. Control ownership and selection

| Surface | Owner and rule |
|---|---|
| Windows, system menus, file pickers, notifications and other desktop effects | Use platform facilities through the app's scoped bindings. Never substitute live effects for missing operations in a scene. |
| Editing, IME, text selection, paste, editing menus and scrolling | Keep native behavior through public nsgo inputs and scrollers. Material supplies the field, label, focus treatment and feedback. Never emulate text input with a painted view. |
| Standard actions, switches, sliders, selectors and menus | `internal/ui/design/material` chooses the implementation per control. Prefer a supported system widget; use shared nsgo behavior otherwise. |
| Room rows, space tabs, bubbles, reply previews and settings groups | Compose the same product content and Material patterns everywhere. Keep navigation, data and action policy in their A2 owners. |

A candidate must support the required value, state, label, focus, keyboard and pointer behavior, accessibility, scaling, contrast and effect policies on its target. Verify those capabilities for the pinned implementation, not just the OS name. Choose before mounting; do not probe by showing a blank widget or replace a focused control on a preference update. A missing platform capability is not a missing user permission. If the operation itself is unavailable, preserve its disabled or unavailable state in either implementation.

### Switch rows

Use [switches](https://developer.gnome.org/hig/patterns/controls/switches.html) for immediate binary choices. At nsgo `d97e5fccfdc1`, check `core.SystemSwitchAvailable(cx)` before using `core.SystemSwitch`. The macOS implementation hosts [NSSwitch](https://developer.apple.com/documentation/appkit/nsswitch). Linux and Windows lack that public switch at this pin; use `base.Switch` with the shared Material track and thumb. Never reach into nsgo internals or imitate another OS's widget. Reassess support when the pin changes.

Keep the icon, title, supporting text, spacing and surface in the Material row. Center a native switch at its intrinsic size. The whole primary area activates one logical switch: one focus stop, one accessible name, switch role, checked and disabled states, and one change callback. Route label and row presses to the same action without intercepting native pointer gestures. A completed switch drag must not also trigger a row click. Never wrap the switch in a second focusable button. Space and assistive activation each act once. A separate suffix action remains independent.

Read the checked value from the owner. Forward the chosen boolean, not an inversion of a possibly newer value. Reject disabled, cancelled, obsolete and duplicate events. Reconcile rejected changes with the owner's value without emitting a second action. A T5 persistence failure is different: keep the accepted value and retry the write, not the toggle.

### Shared interaction

Keep primitive controls, grouped patterns and feature composition distinct. Use typed options and public nsgo nodes for actions, labeled fields, groups, radio rows, switches, dialogs, menus, tooltips and feedback. Reuse press, focus, input and pending behavior. Specialized rows may reuse control styles, part ink, selection and focus without rebuilding button behavior. The caller owns trigger and target policy; the design package constructs application menus. No account data, Matrix operations or app-level preference object in these controls. On Linux compare GTK preedit and caret behavior, AdwActionRow label/activation relationships and AdwNavigationSplitView focus on collapse. Whole interactive rows have one primary target; suffix buttons and links never fire the parent action. Keep keyboard order visual, support radio roving, checked/disabled roles, menu arrows, Escape and focus return to the invoker. Use real focusable inputs with labels, explicit foreground, placeholder, caret, selection and visible focus. Password reveal is an explicit toggle. Native input menus must be legible and any process-level style resource must be scoped and released; never override unrelated windows.

For N3 the Material package supplies a single focusable adjustable divider using public core.View pan, press, keyboard and accessibility events. Center its six-point desktop hit band over the pane boundary without consuming layout width; preserve touch slop. Give it a localized label, current/minimum/maximum values, an independent Divider focus outline and one line. Report logical drag distance, cancellation, physical arrow intent, named-pane accessibility steps and double activation without owning widths, preferences or navigation. A drag is not a click. No global key listener.

For shared implementations use nsgo base button, radio, switch, menu and dialog behavior with explicitly scoped group states. Use `core.Input` for editing. Report composition transitions through a scoped input observer supplied by the navigation owner; balance outstanding preedit on disposal. The observer must not import a client or decide navigation. Use a single row target for a switch or radio.

In a room row reserve the outer one-point edge for independent border paint; inset its two-point focus outline beyond that edge without changing allocation. For Shift+F10, activate the sibling menu trigger only on confirmed focus inside its own scope for the captured target, not on an assumed next queue turn. Cancel the handoff on target, visit or focus loss. Return Escape to that primary target unless a newer interaction took focus. When a room control needs a separately readable accessibility description that base.Button does not expose, use core.View with RoleButton, the same focus/keyboard behavior and AccessibilityDescriptionFunc. A hint describes the action; it is not the selected room's state description. For independent suffix actions place siblings in visual/tab order, never nest a second button inside the primary hit area.

Provide one accessible name, checked, expanded, disabled, busy and invalid attributes as applicable. Keep a pending action's dimensions and reserve an error line that can grow for translated content. Keep an input mounted through value, palette, focus, error and text-size changes. Mask passwords by default; an explicit reveal may change the native mask only outside composition, preserving text and selection. Do not echo the field in labels, messages or logs.

Present a short non-actionable toast with a single polite status role. Use public nsgo base/toast, independent Feedback fill and text targets and the shared popup treatment. It is a nonmodal, pointer-transparent overlay within the owning page. The caller supplies the localized message and controls replacement and lifetime; an empty message removes it. Do not take focus, displace content, repeat the announcement or replace a recoverable error with a transient success message. Test replacement and removal during text composition.

Linux input menus: use only documented GTK widget, focus and CSS provider APIs. Qualify any correction to the editor's transparent native menu with that focused editor's process-unique name, validated against the pinned toolkit naming convention. The pinned toolkit fades an opaque input selection to 30% on native editors. In that same scoped provider set the focused GTK editor selection to the exact resolved color over its own field with unchanged input ink; never reduce a requested opaque selection or modify the stored bytes to compensate. If the owner cannot be established, do not install a broad fallback rule. Keep native item labels and accelerator text in the same item ink with a distinct gap even when editor CSS resets descendant margins. Remove the display provider and release it on replacement or disposal. Do not inspect private CSS or change desktop settings.

Use the same controlled dialog, focus and dismissal behavior for preferences as for short dialogs, with an adaptive content area instead of the short dialog's 540-point cap. At most 94% of available width and 92% of height, clamped to 960 by 768 logical points, with inset content and a persistent header outside the scrollers. Do not expose hidden navigation targets to focus. A replacing trigger can supply a live fallback reference; only use it on dismissal with no newer focus and no surviving original invoker. A specialized navigation list may use public base.Button with the selected state and shared focus, surface, ink and minimum sizes. Keep route and dismissal policy with the caller.

## D3. Structure

Use calm window, sidebar, content, header, card, popover and entry surfaces; short localized labels with clear hierarchy. Default buttons are flat, symbolic and monochrome. No accent-tinted icon boxes or glyph borders. Use neutral containers for attachments and circular controls. One solid suggested action per view at most. Accent for that action, progress, focus, links, selection and unread indicators. Independent semantic warning, danger, success and presence. Distinguish destructive actions by text and confirmation. Apply one bounded backdrop blur to bubbles, menus, dialogs and suitable floating surfaces. Never filter the text or symbols. Blur off, increased contrast or reduced transparency removes that filter, independently of image preparation. Reserve pending suffix and error space so unrelated rows stay still. Limit wide preferences columns; clamp without hiding actions. Do not repeat page titles, labeled placeholders or visible labels in tooltips. An interactive-looking entity, author, preview, badge or link is actionable and accessible.

## D4. Measurement and movement

In `internal/ui/foundation`, `typography` exposes role styles, `icons` binds both glyph dimensions to live scale and `motion` exposes transitions, overlay entrance and scope-owned progress with an explicit reduced-motion reader. Material chooses the role and motion for each application-drawn interaction. No dependency on a window design or page in these packages.

Use logical sizes and role-based type hierarchy (caption, body, heading, title); prefer platform fonts and measure translated content. Symbolic glyphs track authored size and live text scaling exactly once, including layout, and preserve aspect ratio. Test intrinsic non-square icons. Use content-driven widths, clamped media and accessible tap sizes. Use one motion policy for press/selection, expand, navigation and overlays; scope transitions to their owner, retarget from current progress, stop on interruption. Drag follows the pointer directly. An explicit animation disable or a reduced-motion request immediately settles existing transitions without replay. Preserve state feedback without decorative travel. No animation is a prerequisite for action or completion.

Measure the host's intrinsic control size alongside translated labels. Let labels wrap and rows grow; do not stretch a native control to match a Material track or shrink the hit area to the glyph. Keep one visible focus indicator. Do not paint a second track, focus ring or animation over a system widget. The timings below govern application motion; a native implementation must still satisfy the effective motion policy.

Use platform-scaled text with logical 12/15/16/21-point caption/body/heading/title, semibold headings and bold titles; allow wrapping except where a bounded summary explicitly elides. Use content-sized controls with at least a 36-point action target and 48-point preference row, enlarged by content. Use 6/12/18-point spacing, a 12-point group radius and, for application-drawn focus, an inset keyboard focus outline independent of layout. Use short ease-out transitions: press 90 ms, selection 140 ms, expand 180 ms, navigation 220 ms and overlay 150 ms. A default menu, tooltip or dialog keeps its opaque fill even during entry; use a short scale transition instead of fading text and surface together. No layout transition applied to the timeline or during user drag. Apply reduced motion immediately on preference changes, including in-progress transitions.

## D5. Language and checks

Use Matrix terminology and the localized catalog. No framework, storage, implementation details or em dashes in user-facing copy. Native product names and user data are not implementation labels. Provide English and Simplified Chinese, including error paths, plural forms, mixed-direction identifiers and pseudo-locale checks. Verify keyboard-only navigation, accessible names, pending and failure transitions, live scale/contrast updates, label associations, tooltips, stable offsets and keyboard focus. Compare normal and reduced motion at equivalent end states. Verify visual and behavioral equivalence separately as V3–V4 require.
