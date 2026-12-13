# GTK desktop interaction

## Purpose

Make every visible workflow feel coherent on Linux, with keyboard access, readable states and independent appearance choices.

## ADDED Requirements

### Requirement: Consistent surfaces and actions
All surfaces SHALL use the same calm control hierarchy across launch, content, preferences, tools and transients. Interactive entities SHALL have a reachable action and accessible name. Controls MUST NOT use accent-tinted icon boxes, repeat visible labels or present more than one solid suggested action per view.

#### Scenario: Grouped actions
- **WHEN** a user traverses a labeled row, its secondary button, a radio group and an icon-only action with the keyboard
- **THEN** names, roles, checked and disabled states, focus and order are clear; a suffix action never activates its row and a primary activation runs once

#### Scenario: Pending work
- **WHEN** a save starts, fails, or an empty page becomes available
- **THEN** progress replaces the existing affordance in place, an actionable localized error fits the reserved area without moving unrelated controls and a toast does not steal focus

#### Scenario: Transients
- **WHEN** the user opens a menu, sheet, confirmation or dialog and invokes Escape or an outside press
- **THEN** the innermost eligible layer handles dismissal, no press falls through and focus returns to a still-valid invoker unless the user has moved it

### Requirement: Legible native editing
Text inputs SHALL preserve text, selection and composition as presentation changes. Labels, foreground, placeholder, caret, focus, selection, context menus and accelerator text SHALL remain distinct. Passwords MUST begin masked and reveal only by explicit action outside composition.

#### Scenario: Menu over selected text
- **WHEN** a user opens and dismisses the native editing menu over a selection in either polarity
- **THEN** its surface and accelerator text are readable, the selection remains visible, and unrelated editors and windows are unaffected

### Requirement: Independent appearance and desktop facts
Fresh profiles SHALL follow desktop polarity and use its available seed. A manual RGB seed SHALL be independent of polarity and platform updates. Only Neutral SPEC_2025 is available.

#### Scenario: Lost or changed desktop source
- **WHEN** a desktop source becomes unavailable, returns no preference, reports explicit off or supplies opaque black
- **THEN** fallback uses available public facts per property without treating black as missing, and changes are observed again on recovery

#### Scenario: Switching sources
- **WHEN** someone selects a manual seed and the desktop changes before returning to automatic
- **THEN** the explicit color is unchanged until automatic resumes with current facts; invalid seed data does not discard valid preferences

### Requirement: Readability under real conditions
Default composites SHALL achieve at least 4.5:1 for ordinary text and 3:1 for large text, essential boundaries and state cues. Selected text SHALL remain readable and its background change SHALL reach 1.2:1. Color MUST NOT be the sole indicator of meaningful state.

#### Scenario: Mixed backgrounds
- **WHEN** focus, selection, unread and hover overlap a photo, pattern, opaque black accent or translucent surface
- **THEN** actual painted pairs meet the applicable thresholds, caret and focus remain visible and independent shapes identify selection, mention and status

### Requirement: Adaptive language and motion
English and Simplified Chinese SHALL cover normal and failure paths using Matrix terms without implementation details or em dashes in UI copy. Scaling, reflow, contrast, reduced transparency and reduced motion SHALL be honored live without restarting work.

#### Scenario: Narrow layout and live scaling
- **WHEN** a user runs at 360 logical points, 1024 by 600 or wider at display scales one and two, with expanded text or mixed-direction data
- **THEN** cold 160 percent text and live 100 to 160 to 100 percent retain usable actions, correctly scaled icons, labels, cursor and task position without clipping or duplicate scaling

#### Scenario: Interruption
- **WHEN** the user reverses a transition, drags a divider or requests reduced motion mid-animation
- **THEN** feedback tracks the current action without delaying it, decorative travel stops when requested and history is not animated by layout
