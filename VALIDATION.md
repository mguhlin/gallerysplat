# GallerySplat 0.4.1-preview

The first import now offers a folder picker and an optional space estimate. The estimate uses file metadata, before deduplication or generating previews. The app identifies partial counts. Only Scan & import starts copying.

The release workflow builds each target on its own operating system, packages an empty library and checks startup with an isolated temporary folder. Linux runs the Go race tests. Full device testing of file dialogs, codecs, editing and printing is still pending. Packages have no publisher signature or notarization.

## Previous release

# GallerySplat 0.4.0-preview validation

This release adds capture dates with explicit precision, reusable print collections, calendar PDFs and photo-book PDFs. People/custom/Year tag behavior remains covered by regression checks. Source builds and portable archives contain no family data. Each portable ZIP has an explicit empty data folder, and only approved executable/instruction/license entries. Release hashes are in `qa/release-manifest.json` and `releases/SHA256SUMS.txt`.


## Capture dates and print exports

- PASS: transactional schema-1 upgrade retains year precision and saves an intact pre-upgrade catalog backup. Validation rejects impossible dates and precision mismatches. Known-day filters exclude estimates and month/year-only dates. Ordinary classification retains full dates; year changes/removal stay consistent. Manual corrections survive imports/refresh; refresh reads only managed copies, checkpoints and cancels cleanly.
- PASS: calendar leap day/Monday layout, photo ordering and book covers, one/two/four-photo geometry, paper/orientation/margins, saved collection round trips, deleted-photo errors, crop/resolution warnings, invalid bounds and unsupported font-character feedback.
- PASS: synthetic calendar and four-photo book UI journeys, inclusive capture-day filtering, captions rendered as literal text, font loading and normalized photo previews, reusable collections, deletion cancellation and a 700-pixel layout. Export completion polling correctly announces the saved result.
- PASS: generated A4 calendar and landscape Letter book reopened with pypdf; page counts, sizes, extracted text, font embedding and absence of creation/modification timestamps were verified. Every sample page was rendered with Poppler and visually inspected. The SVG preview and PDF use the same Go page model.
- PASS: native Linux Wails/WebKit window on Debian 13 loaded a synthetic saved calendar, rendered photos/fonts/calendar dates and used its actual GTK PDF save dialog. The native-saved PDF reopened successfully. This evidence uses an isolated X11/DBus session and disposable adjacent library, not family media.
- PASS: server rejects missing mutation tokens, renderer-supplied output paths, invalid options before opening a picker, missing native save authority and capture-date writes during active jobs. Picker cancellation starts no job. PDF export refuses existing files, omits source identifiers/metadata and leaves no output after pre-cancelled work.
- PASS: Go race tests, complete purego tests and purego vet; existing tag/selection/photo-edit/video-trim/standalone-gallery journeys.
- BUILT, NOT RUN: Windows amd64, macOS amd64 and macOS arm64. Native PDF picker, print preview, font rendering and optional tools/codecs on those targets remain unqualified. Archives remain unsigned portable previews.
- NOT RUN: printer hardware output, native screen-reader walkthrough and broad multilingual font qualification. The embedded Go fonts cover Latin/Greek/Cyrillic; unsupported characters are rejected before export. Unsupported image formats and sources above 40 megapixels require conversion; PDFs hold up to 120 photos / 36 calendar months and 96 MB of JPEG data.

| Evidence gate | Result |
| --- | --- |
| Task/design/accessibility | Core journeys, keyboard controls and narrow layout pass; native assistive technology remains open. |
| Privacy | Synthetic media only in QA; originals preserved; exported photos/text processed locally and source metadata omitted. |
| Security boundaries | Native destination authority, exclusive creation, parameterized catalog writes, managed-path checks and bounded inputs pass targeted tests. |
| Recoverable delivery | Migration backup, transaction rollback, refresh checkpoints, cancellation, saved collections and app-only archives verified. |

Release verdict: CONDITIONAL for the documented unsigned preview. Linux core task and native PDF save have execution evidence; Windows/macOS artifacts are cross-builds awaiting native qualification. Source review and tests are not a complete security audit or accessibility certification.

## Existing workflow regression evidence

- PASS: automatic tag routing confirms locally known names, moves an older matching custom name into People, preserves unrelated tags and file paths, updates classification counts, and rejects multiple year tags without partial writes.
- PASS: frontend tag/selection journeys cover whole-image and keyboard selection, View/next/close preserving selections, People/custom/Year tag add/remove, and immediate collection/count refresh.
- PASS: typed tag add/remove preserves other tags and file paths, supports unassigned years and tag browsing/counts, persists manual people removal across imports, and rolls back invalid bulk changes.
- PASS: person membership/counts honor confirmed people over filename hints, including older stored hints and repeat imports; explicitly assigned multiple people remain.
- PASS: edit tests cover PNG validation/alpha, new-copy identity and inherited classification, source preservation, deduplication, video durations/audio for trim/cut/split, invalid ranges, non-overwriting gallery exports, cancellation and omission of source metadata / safe captions. Actual local ORMBG inference passed using the bundled runtime and verified optional model in Chromium and the native Linux Wails/WebKit window. Native editing saved a separate PNG while preserving the source.
- PASS: frontend crop/save, video trim and standalone offline gallery playback, configurable timing/autoplay, pause, zoom and phone layout. Native Windows/macOS cutout/codec qualification remains open.
- PASS: deletion tests cover source and survivor preservation, photo/video files and derived assets, face-record cleanup, invalid or duplicate IDs, bounds, cancellation, writer locks, corrupt paths, symlink rejection and restart recovery. HTTP checks reject unconfirmed, forged and active-job deletion requests.
- PASS: Go race tests for library/desktop and purego vet. Synthetic checks cover bounded/stable/diverse album selection, cancellation, face result/vector/crop bounds, transactional rollback, explicit naming, preservation of existing labels, new-match confirmation, splitting and clearing derived analysis without losing confirmed labels.
- PASS: installed pinned YuNet/SFace worker detected a public OpenCV test portrait, saved derived groups and resumed without duplicate faces. This is inference integration evidence, not an accuracy benchmark on the family collection.
- PASS: deletion frontend journeys cover viewer/video deletion, player cleanup, bulk count and deletion, cancellation and Escape, focus on Cancel, empty-state persistence, and narrow enlarged-text confirmation. No frontend console errors were observed.
- PASS: real frontend workflows for the loading cover and inert application shell, thumbnail-first startup, no eager full-library item request, three responsive preview rows (24 maximum), album coverage, stable lightweight polling, selection-safe periodic refresh, full 60-item paging and searches.
- PASS: synthetic face UI scan/review/naming, incorrect-match split, analysis clear, confirmed-label retention and 700px layout. Existing synthetic import/classification/move/bulk/video/playback-cleanup/settings/literal-search journeys pass.
- PASS: native Linux rendering in an isolated X11/DBus session, opening a synthetic adjacent library from another working directory. Cover/preview and face UI were visually inspected in real frontend screenshots. Native assistive-technology walkthrough remains NOT_RUN.
- BUILT, NOT RUN: Windows amd64 and macOS amd64/arm64. Their native optional Python setup, model execution and installer-descendant cancellation still require qualification. Linux runtime/installer use owned process groups for cancellation.
- NOT RUN: native Windows/Mac, TalkBack/screen readers, face-group accuracy across ages/relatives/poses, full cold-cache performance and exhaustive security/model-runtime audit.

Privacy and authority: Go owns file access, grouping and labels. The optional isolated Python worker receives bounded preview bytes, not import-source paths. Installer/model downloads are pinned and hash-verified. No names are guessed or applied until user confirmation. Existing source files remain read-only; zMedia is excluded. Optional components and derived private face data stay outside app-only archives. Clear/remove actions have separate meanings and do not promise forensic erasure of memory, backups or OS copies.

A face scan creates derived analysis and previews. It does not assign people names without confirmation or modify import-source files.
