# Profile and identity

## Purpose

Let users inspect identities and edit their own profile without losing unfinished work or publishing unintended fields.

## ADDED Requirements

### Requirement: Independent editable fields
Name, presence message, time zone, avatar, banner, biography, pronouns and public status SHALL retain independent drafts and pending, error and saved states. Reflow, live appearance changes and navigation within settings MUST NOT reseed the form.

#### Scenario: Name editing leaves other fields intact
- **GIVEN** the user has typed an unsaved presence message and an invalid time zone with a visible error
- **WHEN** the user starts and then cancels display-name editing
- **THEN** only the name is restored and the other text, dirty states, validation and pending work are unchanged

#### Scenario: Late save cannot consume another edit
- **WHEN** the user saves status A, types B and receives the successful response for A
- **THEN** A can become the saved value but B remains visible and actionable without a success indication for B
- **AND** editing back to A before the response still counts as a newer edit

#### Scenario: Zone read races a clear
- **WHEN** a previous zone lookup completes after an explicit clear or system-zone choice
- **THEN** the newer choice remains; an invalid zone produces a local error without publication

### Requirement: Explicit publication
Only explicitly confirmed, supported public fields SHALL be sent. Unknown and localized pronoun information MUST survive partial edits. A conflict SHALL offer use-latest and save-my-version choices. A stale result MUST NOT dismiss or overwrite a newer editor.

#### Scenario: Conflict and failure
- **WHEN** another client changes a public field during editing
- **THEN** no second write occurs without explicit choice; use-latest accepts the remote field alone and a failed save-my-version preserves the exact draft for retry

#### Scenario: Different kinds of status
- **WHEN** a user saves a presence message or chooses a private chat background
- **THEN** neither action publishes a public status, banner, other profile data or preview resource

#### Scenario: Replaced upload or form
- **WHEN** an image is replaced, the form is closed and reopened, or the same person signs in again before an earlier read or write returns
- **THEN** the earlier result cannot replace pixels, dismiss the current editor, clear its busy state or make a follow-up publication for the replacement

### Requirement: Accessible identity pages
Member, sender and self entries SHALL open the intended identity with readable identifiers, supported copy actions, local time, avatar and banner, shared rooms, verification facts and available account actions. Cached permitted fields SHALL stay usable through partial failure.

#### Scenario: Long identifiers and stale images
- **WHEN** the user follows a mixed-direction identifier, changes person, then receives an image or shared-room result for the first person
- **THEN** the second person's identity and actions stay coherent, only authorized shared rooms appear and returning restores the source

#### Scenario: Partial loading failure
- **WHEN** a profile lookup fails while cached information remains authorized
- **THEN** the user can retry the missing data without losing the existing details, security information or unfinished edits
