---
format: https://specscore.org/feature-specification
status: Implementing
---

# Feature: CLI Skills Synchronization Library

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/strongo/cli-helpers/spec/features/cli-skills-sync?op=explore) | [Edit](https://specscore.studio/app/github.com/strongo/cli-helpers/spec/features/cli-skills-sync?op=edit) | [Ask question](https://specscore.studio/app/github.com/strongo/cli-helpers/spec/features/cli-skills-sync?op=ask) | [Request change](https://specscore.studio/app/github.com/strongo/cli-helpers/spec/features/cli-skills-sync?op=request-change) |
**Status:** Implementing
**Source Ideas:** —

## Summary

Reusable offline-first, provenance-tracked Agent Skills synchronization for Go CLIs.

## Problem

Every CLI that distributes Agent Skills needs the same durable installation
semantics, but each must retain its own embedded, CLI-matched bundle. Copying
an installer into every CLI makes provenance, conflict handling, interrupted
replacement, and harness selection inconsistent. In particular, an interrupted
write must never remove the only usable copy of a user's installed skill.

## Behavior

`github.com/strongo/cli-helpers/skillsync` accepts immutable embedded bundles
and installs them into a selected harness directory. Normal sync is offline and
uses the installed CLI's matched revision. A caller may explicitly supply a
resolver for a newer compatible bundle. The core has no command-framework
dependency; the optional Cobra adapter owns target selection and rendering.
The provider and adapter MUST reach 100% statement coverage before this Feature
is publishable; a local checkpoint below that gate remains work in progress.

### REQ: immutable-bundle-provenance

The library MUST validate plugin identity, source revision, compatibility, and
the digest of every supplied bundle before it classifies or writes a target. It
MUST record only skills whose installed content it verified, along with the
supplying CLI identity. A default sync MUST NOT contact the network.

### REQ: ownership-and-coexistence

A plugin identity owns its skill names. The library MUST reject a name owned by
another plugin, an unmanaged target, a modified owned target, and symlink or
path-traversal targets. A newer bundle from the sole recorded supplier MAY
replace that plugin's verified content. When more than one CLI supplies a
plugin, every supplier MUST agree on the complete `BundleDescriptor.Source`:
repository, path, immutable revision, digest, version, and compatibility
bounds. A source mismatch, including different content under the same revision,
MUST be reported as a conflict for the whole plugin and leave existing content
unchanged.

A `PluginIdentity` is also the install/removal unit: one `Sync` call desires,
and may remove, only the skills already owned by the plugin keys present in
that call's `Config.Bundles`. A host offering several independently
installable skills (per-skill explicit consent, one `install <skill>` call
per bundle) MUST give each such skill its own `PluginIdentity`; skills that
share one identity are installed and removed together. Skills owned by a
different plugin, or never registered with skillsync, are left untouched by a
`Sync` call that does not name their key — this is validated in
`skillsync/perskill_identity_test.go`.

An existing target folder no plugin has recorded owning is not automatically
a conflict. The library MUST adopt it — recording ownership instead of
refusing it — when its own `SKILL.md` frontmatter `name` equals the bundled
skill's name and every file it contains is already part of what that
skill's bundle ships (a byte difference on a shared path is expected and
gets replaced; a path the bundle does not ship is not, and stays `Conflict`
with a reason naming what was found and what would let sync manage the
folder). An adopted folder's complete pre-adoption content MUST be preserved
at a durable, timestamped location outside any transaction before it is
replaced, so the backup survives that transaction's own commit-time cleanup;
`Sync` MUST report the adoption as a distinct `adopted` change kind carrying
that backup's path. A folder that fails either adoption check, one already
owned by a different plugin, or one with unsafe target shape remains
`Conflict` exactly as before.

A host MAY turn adoption off with `Options.NoAdopt` (default false: adoption
stays on, so existing callers are unchanged). With it set, a folder that
adoption would have taken over MUST instead be reported `Conflict` with the
reason `unmanaged target` and `Change.Adoptable` true (`"adoptable": true`),
MUST be left byte-identical with no backup made, and MUST NOT be recorded as
owned. That decision MUST be made inside the target lock together with the
write, after any pending recovery journal has been recovered, so no check
made before `Sync` can go stale. `Adoptable` MUST be true only for a folder
that very call would have adopted with the flag off, and every report MUST be
byte-identical with the flag on and off otherwise: a conflicting folder
adoption would also have refused, and a folder withdrawn by the plugin's other
unresolved conflict (`plugin has unresolved conflicts`), keep their reasons and
are not adoptable. `NoAdopt` governs the call's own take-over only: completing
the recovery journal of an earlier call, including an interrupted adoption of
the same folder begun by a call that did not set it, is not covered; the folder
then ends up owned and is reported `unchanged`, and this call makes no backup.

Per-plugin atomicity protects only a skill this plugin already owns: mixing a
successful revision advance with a stuck old digest under the one recorded
plugin `Revision` would misrepresent that skill's real content, so a
`Conflict` on an already-owned skill (a failed update or removal) still
blocks every other skill of that plugin, and the whole plugin's ownership
record reverts to what it verified last. A skill this plugin has never
owned before — one that is simply missing, one adoption succeeds for, or one
adoption or ownership refuses — carries no such prior digest to protect: its
`Conflict` MUST stay isolated and MUST NOT block a sibling Added, Adopted, or
Unchanged skill of the same plugin from being written and recorded in that
same `Sync` call.

### REQ: crash-safe-transaction

The library MUST classify the whole requested plan before its first target
mutation. Every mutation MUST use a transaction-owned same-filesystem staging
area and a durable journal that records constrained skill names, expected old
and new digests, and recovery state before the original is moved. Recovery and
rollback MUST validate the journal, transaction ownership, and content before
removing anything. If those checks cannot prove an action preserves a known
copy, recovery MUST fail closed without deleting target content.

Each copied stage and proof file MUST be written, file-synchronized, and
closed before its containing transaction directories are synchronized. The
transaction directory entry MUST be synchronized before its journal is relied
upon. After a backup, publish, or restore rename across directory parents, the
library MUST synchronize both the source and destination parents before it
advances the journal phase or discards recovery evidence. A state marker and
journal use a write, file-sync, close, rename, and parent-directory-sync
publication protocol. A persistence failure after marker rename MUST retain the
matching marker, target, and journal for a later public `Sync` to verify and
finish safely.

A dry run MUST validate a present recovery journal and its transaction control
path without mutating either. If a valid journal is pending, it MUST return the
typed `ErrRecoveryPending` result rather than classify the interrupted target
against stale ownership. A corrupt journal remains a typed corruption error.

### REQ: target-confinement

The target directory, state marker, journal, and transaction-owned directories
MUST be non-symlinked and confined beneath the selected target. Journal parsing
MUST reject symlink journals, arbitrary paths, ancestor escape, duplicate names,
or inconsistent transaction metadata. A corrupt marker or journal MUST leave
the target untouched and return a typed corruption error.

### REQ: durable-finalization-and-reporting

The ownership state MUST be written only after successful target publication.
It MUST bind the transaction identifier before cleanup can discard backups.
Cleanup and journal-removal errors MUST remain errors. A failed apply or
rollback MUST report the actual outcome for each planned skill, never claim an
add, update, or removal that was restored or left incomplete.

### REQ: process-safe-locking

Concurrent syncs for one target MUST serialize through an operating-system
lock that the operating system releases when its owner exits. A new process
MUST be able to acquire the lock and recover an interrupted transaction without
manually deleting a stale lock artifact.

### REQ: publishable-source-closure

A bundle's digest and packaging metadata MUST cover every declared skill,
reference, executable mode, and auxiliary resource needed after installation.
The canonical source MUST NOT rely on a repository-relative symlink or a path
outside the published bundle unless that resource is explicitly modeled and
packaged. Path hashing MUST retain leading-dot paths, and executable paths MUST
be declared and reproduced by embedding or extraction.

`BundleDescriptor.Source` is the single authority for repository, path, full
immutable Git revision, semantic version, compatibility, and digest. Declared
executable paths are validated regular files and participate in both complete
bundle and per-skill digests, so a mode-only change is visible. A development
CLI may use its matched embedded snapshot with an undetermined build version
only when that snapshot has no compatibility bounds. The former WB marker's
path-and-bytes hash is accepted only to verify one migration; the new marker
records the mode-aware digest before any legacy-content replacement can begin.

The canonical descriptor, archive, embedding, public `Digest` APIs, and source
authentication remain mode-aware on every platform. Windows cannot retain
POSIX execute bits on installed regular files, so its private installed-target,
transaction-stage, proof, backup, recovery, and ownership digests normalize
only executable bits for both expected and observed copies. A mode-only source
revision still changes canonical source metadata and requires a newly verified
bundle; Windows does not claim to preserve that physical execute-bit change.

### REQ: reproducible-bundle-artifact

The provider MUST produce one bounded archive format containing a complete
descriptor and the canonical content tree. Archive bytes MUST be reproducible:
entries are sorted, timestamps fixed, and file modes normalized to the
descriptor's executable metadata. The reader MUST reject duplicate,
traversing, absolute, backslash, symlink, hardlink, special, oversized, or
over-count archive entries before exposing a bundle. It MUST validate the
embedded descriptor and digest before a caller can sync it. The same producer
MUST also emit an embed-ready directory; local, embedded, archived, and
installed content reproduce the same mode-aware digest.

### REQ: reusable-committed-snapshot-producer

`skillsync/producer` and `cmd/skillsbundle` MUST let any CLI or publishable
plugin CI produce `skillsync-bundle.tar`, `skillsync-bundle.json`, and
`embed/{bundle.json,content/...}` from one captured image. Input requires
plugin identity, repository, safe source path, full immutable commit SHA,
plugin version, compatibility bounds, and an optional precomputed digest. CI
resolves branches and tags before invocation; the producer performs no network
fetch. It MUST read only the declared committed Git tree, reject untracked
checkout state, symlinks, gitlinks, special entries, unsafe paths, and
non-regular modes, preserve tracked dotfiles and executable modes, calculate or
verify the digest with the shared mode-aware implementation, and validate the
descriptor against captured bytes before publication. A fresh output directory
is required. Every Git invocation MUST disable local replacement objects,
separate bounded stderr from blob stdout, and bound tree/blob/archive bytes and
file count to the default archive-consumer limits before publication. If an origin exists, the declared repository MUST agree with it;
an originless local repository verifies commit/tree provenance but cannot
independently attest its repository identity.

### REQ: explicit-newer-compatible-release

Only explicit newer-compatible selection MAY use the GitHub Releases API. It
MUST page stable, non-draft releases through a bounded HTTP client, select the
newest compatible version strictly newer than the matched source, and download
that release's published archive rather than a branch tarball. A candidate
MUST retain plugin, repository, path, immutable revision, and descriptor/digest
identity. No newer compatible release is a normal result that retains the
matched embedded bundle. Authenticity is limited to HTTPS transport to the
configured GitHub endpoint plus the descriptor digest's artifact-integrity
check; this Feature does not claim signatures it has not verified.

### REQ: reusable-cobra-sync-command

`skillsync/cobracmd.NewSync` MUST provide a reusable Cobra leaf and `New`
MUST provide a convenience parent without assuming a product's command tree or
exit codes. Hosts supply their CLI identity, matched bundles, target layout,
error mapper, and renderer. Argument, flag, format, target-selection, and
explicit-newer configuration errors MUST be mapped as typed usage/config
errors before a target is written; home and filesystem failures remain runtime
failures. `--dir` bypasses home discovery and cannot be combined with
`--harness`; named targets preserve caller order, support aliases, comma and
repeated values, `all`, and configured home overrides, then deduplicate only
equivalent directories after each requested alias is validated.

The adapter MUST resolve and validate the selected source set once before it
starts target writes, then verify it again at each write. It MUST attempt
independent targets after an ordinary target failure, stop before later targets
after cancellation, retain every completed target report with its
harness/directory identity and runtime error, render the complete result, and
then return an aggregate typed failure. JSON stdout is exclusively JSON. Hosts
may replace rendering to preserve a legacy payload shape.

### REQ: cli-version-marker-provenance

The marker and public `Sync` report MUST record the generic current CLI version
and each resolved bundle's prior supplying CLI version without duplicating
bundle `Source`. A marker-only public status query MUST expose these values for
host drift banners. Legacy WB marker metadata, including an available
`wb_version`, MUST survive import. A changed successful supplier CLI version
MAY update marker provenance alone; a conflict MUST NOT advance it.

### REQ: compact-terminal-reporting

The shared terminal renderer MUST group target results by harness, summarize
unchanged counts, name changed and conflicted skills, distinguish planned,
applied, restored, and incomplete changes, and call dry runs previews. It MUST
never present a restored or incomplete mutation as a successful sync.

## Acceptance Criteria

### AC: matched-offline-sync

Given a CLI with a digest-pinned embedded bundle, when it syncs an empty target,
then the bundle's skills and verified ownership marker exist without a network
request; a repeated sync leaves skill timestamps unchanged.

### AC: adopts-proven-unmanaged-sibling

Given an unrecorded target folder whose `SKILL.md` frontmatter names it as
one bundled skill and whose files are all part of that skill's bundle, when
that skill's plugin syncs, then sync backs up the folder's complete original
content to a durable path outside the transaction, replaces it with the
bundled content, records ownership, and reports one `adopted` change naming
that backup path; a repeated sync then reports it `unchanged` and creates no
further backup. Given instead a folder with no `SKILL.md`, a mismatched or
absent frontmatter name, or a file the bundle does not ship, sync leaves it
untouched and reports `conflict` with a reason naming what was found and
what would let sync manage it. Given a plugin's bundle contains both such a
conflicting skill and one that is simply missing, sync still adds and
records ownership of the missing skill in that same call.

### AC: no-adopt-refuses-without-a-window

Given an unrecorded folder that adoption would take over, and `Options.NoAdopt`,
when sync runs (including after a dry run that saw no folder, with a recovery
journal from an interrupted install pending, and with concurrent callers on the
same target), then it reports `conflict` with the reason `unmanaged target` and
`adoptable` true, leaves the folder byte-identical, makes no backup, and
records no ownership; the same call without `NoAdopt` adopts it. This holds
except for completing a transaction an earlier call started: when the pending
journal is an interrupted adoption of that same folder, the call recovers it
forward, reports `unchanged` and makes no backup of its own. Given the plugin
also has another unresolved conflict, the folder is reported exactly as without
`NoAdopt` (`plugin has unresolved conflicts`, not adoptable).

### AC: safe-plugin-update

Given a target owned only by the requesting CLI, when that CLI supplies a newer
verified revision of the same plugin, then the installed skill is updated. Given
another CLI records a different complete source for that plugin, including
different bytes under the same revision, sync reports a conflict for every skill
in that plugin and preserves the current content.

### AC: abrupt-process-recovery

Given a child process exits at each journal, backup, publish, and state
boundary, when a new public `Sync` process starts on that target, then it either
restores the complete prior verified content or retains the complete committed
content, removes only verified transaction leftovers, and never loses the only
copy. These are process-exit recovery checks; they do not claim to reproduce
power loss. The journey includes failed record, publish, persistence, and
rollback paths, preserving a valid backup or proof plus journal whenever the
operation cannot prove rollback or final persistence.
A dry run during this pending state returns `ErrRecoveryPending` without changing
the target or journal; a normal public `Sync` then performs the verified recovery.

### AC: hostile-recovery-input

Given a symlinked journal, an escaped path, a transaction-directory symlink, or
corrupt journal/state metadata, when a new process attempts recovery, then it
returns a typed corruption error and does not alter files outside the target or
delete target content.

### AC: truthful-target-result

Given a failed write or recovery, when sync returns a report and error, then
every reported change distinguishes applied, restored, and incomplete work; no
rolled-back change is reported as added, updated, or removed.

### AC: publishable-plugin-content

Given both a colocated native plugin and a CLI-installed bundle at one pinned
revision, when each declared skill and its references are resolved from an
isolated installed location, then all declared entrypoints, assets, and
executable permissions work without a checkout-relative path. Their content and
mode manifests reproduce the same digest.

### AC: windows-executable-resource

Given a bundle with a declared executable resource, when Windows installs it,
repeats sync, updates its bytes, recovers an interrupted publication, removes
the skill, or detects a local byte edit, then each installed-target and recovery
comparison ignores only unavailable execute bits, preserves byte conflicts, and
never weakens canonical descriptor, archive, embedding, or source mode
authentication.

### AC: published-newer-compatible-bundle

Given paginated GitHub Release responses containing draft, prerelease,
incompatible, corrupt, and compatible archive assets, when a user explicitly
selects newer-compatible sync, then the adapter reads bounded release and asset
responses, skips ineligible entries, validates the selected archive before
sync, and retains the matched bundle when no compatible newer release exists.

### AC: canonical-producer-parity

Given a local plugin repository with two commits, dirty checkout files,
tracked dotfiles, and an executable resource, when CI invokes `skillsbundle`
with the first full commit SHA, then archive, companion descriptor, embed tree,
and a synced installation reproduce the same verified digest, bytes, and
executable mode from that first commit. Repeated builds are byte-identical;
stale metadata, short SHAs, unsafe committed tree entries, origin disagreement,
local Git replacement objects, consumer-limit overflow, an existing output path,
and output failures are reported without completed
publication.

### AC: refreshed-bundle-after-successful-binary-update

Given a CLI has replaced its binary successfully, when its self-update
integration starts the skills refresh callback, then it executes the resolved
new executable directly with a structured `skills sync` argv and installs that
new binary's matched embedded bundle. A refresh failure is a non-fatal
self-update warning that names a direct retry using the executable and argv;
the completed binary update and the existing skills remain distinguishable.
Check, dry-run, declined, and checksum-failed updates do not start a refresh.

## Open Questions

None at this time.

---
*This document follows the https://specscore.org/feature-specification*
