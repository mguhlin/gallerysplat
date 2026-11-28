# GallerySplat
Local Go/Wails v3 desktop gallery. Never modify import sources. Never inspect zMedia.
Managed files live beneath data/media; all moves are restricted to this library.
Keep source builds and app-only exports free of family media, catalog, source paths and thumbnails.
Use os.Root for managed filesystem operations, parameterized SQL, and ID-based media URLs.
Run go test -race ./internal/library ./internal/desktop and go vet ./... with -tags purego.
Platform binaries are unqualified until executed on the named OS. Never claim cross-builds are native tests.
