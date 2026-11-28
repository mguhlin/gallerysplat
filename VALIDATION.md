# GallerySplat 0.2.1-preview validation

This release adds the loading cover, bounded album sampler and optional local face grouping. Source builds and portable archives contain no family data. Each portable ZIP has an explicit empty data folder, and only approved executable/instruction/license entries. Release hashes are in `qa/release-manifest.json` and `releases/SHA256SUMS.txt`.

- PASS: Go race tests for library/desktop and purego vet. Synthetic checks cover bounded/stable/diverse album selection, cancellation, face result/vector/crop bounds, transactional rollback, explicit naming, preservation of existing labels, new-match confirmation, splitting and clearing derived analysis without losing confirmed labels.
- PASS: installed pinned YuNet/SFace worker detected a public OpenCV test portrait, saved derived groups and resumed without duplicate faces. This is inference integration evidence, not an accuracy benchmark on the family collection.
- PASS: real frontend workflows for the loading cover and inert application shell, thumbnail-first startup, no eager full-library item request, three responsive preview rows (24 maximum), album coverage, stable lightweight polling, selection-safe periodic refresh, full 60-item paging and searches.
- PASS: synthetic face UI scan/review/naming, incorrect-match split, analysis clear, confirmed-label retention and 700px layout. Existing synthetic import/classification/move/bulk/video/playback-cleanup/settings/literal-search journeys pass.
- PASS: native Linux rendering in an isolated X11/DBus session, opening a synthetic adjacent library from another working directory. Cover/preview and face UI were visually inspected in real frontend screenshots. Native assistive-technology walkthrough remains NOT_RUN.
- BUILT, NOT RUN: Windows amd64 and macOS amd64/arm64. Their native optional Python setup, model execution and installer-descendant cancellation still require qualification. Linux runtime/installer use owned process groups for cancellation.
- NOT RUN: native Windows/Mac, TalkBack/screen readers, face-group accuracy across ages/relatives/poses, full cold-cache performance and exhaustive security/model-runtime audit.

Privacy and authority: Go owns file access, grouping and labels. The optional isolated Python worker receives bounded preview bytes, not import-source paths. Installer/model downloads are pinned and hash-verified. No names are guessed or applied until user confirmation. Existing source files remain read-only; zMedia is excluded. Optional components and derived private face data stay outside app-only archives. Clear/remove actions have separate meanings and do not promise forensic erasure of memory, backups or OS copies.

A face scan creates derived analysis and previews. It does not assign people names without confirmation or modify import-source files.
