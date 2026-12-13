# Color and preview contract Specification

## Purpose

Define color and preview contract for the Linux client, including the responsibilities and acceptance conditions of C1–C6.

## Requirements

### Requirement: Color and preview contract

Pingwink SHALL satisfy C1–C6 below in implementation and acceptance.

#### Scenario: Color and preview contract in use

- **WHEN** a component override is changed in the inspector
- **THEN** the production scene updates the intended part independently without live account or platform effects

#### Scenario: Manual seed with a system switch

- **GIVEN** a manual seed and a focused system switch in Appearance
- **WHEN** the desktop accent changes
- **THEN** the Material group and all application-painted parts follow the manual seed; a system-owned switch may retain its platform tint
- **AND** the switch remains legible and its state, focus, stored choice and the manual seed are unchanged

Apply E1–E5, T5, D1–D5 and V3–V5. `internal/config` owns choices; `internal/ui/foundation/color` owns resolution; window bindings belong to `internal/ui/runtime`, with tool sessions and scene inputs in `internal/ui/developer` per A2. No reflection on Go field names, interpolation between unrelated colors, or independent preview resolver.

## C1. Choices and defaults

Follow desktop, light and dark are independent of color. Automatic is the default: use the current desktop accent, the public toolkit value or a stable #6750A4 fallback. Follow D1 per fact and recover immediately. Black is valid. Manual accepts any 24-bit RGB seed. Keep the last manual value across source and mode changes. A desktop event neither overwrites that value nor writes settings. Save `manual_color` and `seed` via T5. Do not expose a preset collection, algorithm, variant or specification picker.

## C2. One dynamic source

Derive sRGB from the actual seed with Material Color Utilities 0.4.0 (revision `eeaf82b8e11bf20f6d8da7c76336575b69e79e01`), Neutral, SPEC_2025, phone, standard contrast. Use CAM16 hue and HCT gamut mapping. Test both polarities against independent DynamicScheme reference vectors including black, white, primaries and arbitrary RGB inputs. No JS runtime or finite menu lookup in the executable.

Sample neutral tones for window, reading area, container, list, card, popup, field and text at [96,98,90,94,99,98,96,10] in light and [14,10,6,12,18,22,16,90] in dark. Sample primary, secondary, tertiary and error at 40 light or 80 dark; apply to action, link, unread and danger respectively before contrast resolution.

## C3. Resolution and targets

Resolve source paints → semantic defaults → component slots → explicit component overrides. Use stable typed target identifiers and one catalog of localized labels, usage, default origin, allowed states and setter semantics. The final paint is determined by the target, never by equal hex values. Keep resolution off the row/keystroke path; bind only to relevant preference, desktop and session changes. Only adapt the resulting values into nsgo theme defaults at the framework boundary. Never use that reduced set as the component model.

At minimum distinguish window, space tabs, list, card, entry, menu, toolbar, dialog, tooltip and timeline surfaces and their text. A space tab is a flat button. Signal its selection by an independent mark with neutral text ink as its default rather than another fill layer; system accent must not override manual colors. Distinguish unread and mentions there by shape, localized state and independently colored indicators. Separate the room row's background, border, name, summary, time, icon, selection, unread, mentions and focus. Keep unread room names separate from ordinary names. An unread name overrides only the name foreground, independent of hover, selection and badges. Give avatar initials a separate portrait foreground and neutral fill. Do not tint the actual picture or tie these edits to the card or room name. Keep message body, sender, link, own/other surfaces, quotes, unread line, composer, button label/fill, accent action, switches, progress, separators, outline, presence and status independent. Distinguish entry placeholder, foreground, caret, selection and focus. Specify normal, hovered, pressed, selected, selected-hover and disabled paints where a control changes state. Focus overlays rather than replaces selection or unread state. No Cartesian product for states a component cannot enter.

Use the Go package name `color` and import it as `paint` at rendering sites to distinguish component targets from literal colors and `image/color`. In `internal/ui/foundation/color`, represent each slot as the typed tuple component, part, state (normal when omitted), with a stable dotted export ID. Keep the catalog deterministic, enumerable and immutable to callers. Each slot names one semantic default; shared edits affect only slots naming that default without an explicit value. Explicit zero remains a real transparent override. Localize the three names and the origin in `internal/ui/developer/palette/labels.go` via `internal/locales`. Resolve both polarities for toolkit defaults when inputs change, use explicit colors at component call sites. Use one lookup for all runtime surfaces, including the inspector. Keep row paints independent of geometry.

Derive application-painted surfaces, interaction states and foregrounds from the same seed. Use increased contrast to strengthen separators and text, reduced transparency to composite the default paints against the relevant opaque surfaces. Do not discard the raw value of a manual edit. Preserve readable badge ink. Resolve contrast against the actual blended backdrop, including its darkest and brightest possible samples. Status and author colors remain semantically distinct.

In selectable N4 message bodies, keep the text range (`message.text-selection`) independent of the temporary jump destination (`message.highlight`). Label both by purpose. The range must change the rendered background by at least 1.2:1 over the timeline, either bubble and the highlighted reading surface, including reduced transparency. Keep unchanged body ink readable at 4.5:1 over the range. Derive the range from the selection sample against these surfaces before applying overrides. Do not remove the jump highlight or change editor selections to make a range visible.

### Paint ownership at the native boundary

[D2](../../components/gtk/spec.md) selects the control, not another palette. Apply C1–C4 to every Pingwink-painted part, including the group, icon, title, supporting text, row states and shared switch track and thumb. The OS may draw intrinsic parts such as an AppKit switch's track, thumb or focus ring in system colors. Do not sample these colors as a seed, force a tint through private APIs, or draw a replacement over the widget. This exception does not extend to the surrounding row or relax editor, contrast, selection or focus requirements.

Only expose an editable target when the active implementation can actually paint it. Identify system-owned parts as such, not as editable Material swatches. Preserve existing slot IDs and explicit overrides for the shared implementation. Never redirect a switch edit to its row or another control. Measure actual composites under V4, including a system control against a manually colored group.

## C4. Overrides

Editing one target changes only that target unless the user explicitly chooses a documented shared default whose inheritors are listed. Show default origin and affected targets before a shared change. Preserve explicit overrides; reset removes an override, not a hard-coded color. A selected room background change must not change menu selection, unselected rooms or input selection. Editing a link must not recolor authors. An entry caret must remain visible against its actual background independently of send-button paint. Keep alpha as raw bytes, round-trip unambiguously, show transparency over a checkerboard. Evaluate real composites including image backgrounds and focused/hovered overlays. Use V4 on defaults and flag unreadable manual combinations without silently changing raw edits. For defaults use WCAG 2.2 relative luminance on sRGB channels after alpha compositing. Choose black or white on opaque action fills; when a default ink lacks contrast, move it toward the same-polarity legibility endpoint against the actual surface. Preserve raw alpha if feasible. Preserve focus and selection as separate parts. Because the native editor uses unchanged text ink over its selection, check text on both normal and selected surfaces. Require a visible change of the selection surface (at least 1.2:1, in addition to text and caret thresholds); do not use that fill as the sole indication of an active control. A selected row, checked option or focused control needs its own shape or mark at ≥3:1. Use explicit transparent pixels at the toolkit boundary when a zero value would otherwise mean inherited or platform defaults. Keep zero intact for storage, comparison and export. A status or selected state always includes a non-color cue. This explicit inheritance rule supersedes implicit edits to related fields in the old developer tool: test reset/inheritance and contrast warnings instead of automatically changing a second explicit target.

## C5. Editor lifetime

Developer settings and Ctrl+Shift+Y access one tool per owner window. Keep overrides for the running session separated by UI, polarity, source and explicit source parameters, not transient desktop samples. Closing and reopening retains draft values. Quitting clears them. Never write overrides to account data. Ignore stale tool callbacks. Provide search or grouping by component, single reset, current palette reset, copy and export with stable IDs and raw RGBA. Use real controls, interactive component state and clear labels, not implementation names masquerading as descriptions.

## C6. Real scenes

Bind the same production workspace, room list, timeline, composer, settings and menus to an isolated synthetic state store and local operations. Pass the same resolved design inputs as the active UI including navigation, language, text/display scale, motion and backdrop. Provide a real viewport at the intended size without forcing desktop scenes into the width left by the inspector. Distinguish explicit simulation from the current settings. Preserve interactive hover, focus, selection, typing, popup, loading and error scenarios. No real Matrix service, native desktop writes, outbound links, upload, clipboard side effects, disk preferences or system notifications from scene actions. Intentional inspector copy/export acts outside the scene. Compare like-for-like content with the normal entry in V3. No second fake scene renderer, recursive inspector, or screenshot as a substitute for controls.

### Scene host and input boundary

There are two independent gates. Before constructing any scene controls the host must isolate platform services, including editor menus, primary selection, paste, file drops, pickers, URL handling, notifications and tool shortcuts. If isolation is unavailable do not start the scene. A scoped access policy is additional protection, not proof of host isolation: the pinned public framework leaves some user-driven services to the platform. Never expose the host clipboard or use a real desktop window as a default. For the first model comparison use separate headless nsgo test roots, refuse native target dispatch before startup, freeze the clock and motion, and inspect host service records. This does not replace the separate isolated native comparison in V3.

Within that host, `ui/developer/preview` creates a fresh scene for the mounting scope with synthetic Matrix facts, in-memory media and narrow local operations. Seed presentation choices, not a copy of an account, preference file, media path or service. Only the owner may supply design observations. Scope exit revokes the synthetic sign-in and local workers. Local submissions can change only the synthetic store; a missing operation or asset has no live fallback. Do not supply a reading sink. `ui/app` assembles those inputs as production Pages. Pass its Mount function and the resolved Material design into the scene, not a window constructor which subscribes to the desktop. Keep language and the full content viewport on the isolated host. Compare to the normal window with equal independently seeded inputs and the same host capabilities. Do not substitute a shared control only in preview or present a model fallback as a native capture. Exercise real actions and compare the mounted structure, bounds and control state at each step, not just selected labels. See [A3](../../../architecture/dependencies/spec.md) and [V3](../../../acceptance/verification/spec.md).
