# GallerySplat

**Your memories, together.** A local photo and video gallery for Linux, Windows and macOS.

[Website](https://mguhlin.github.io/gallerysplat/) · [Download 0.2.2-preview](https://github.com/mguhlin/gallerysplat/releases/tag/v0.2.2-preview) · [User guide](https://mguhlin.github.io/gallerysplat/guide.html)

![GallerySplat album artwork](docs/gallerysplat-cover.png)

## What you can do

- **Enjoy an album preview.** Open a calm, three-row selection from different albums. It stays still while you work and refreshes occasionally when idle. Choose **Browse all memories** to explore the complete library in pages.
- **Organize photos and videos.** Browse by year or person, search filenames and album paths, and add labels such as holidays, celebrations or projects.
- **Bring in new memories.** Choose a source folder and scan its subfolders. GallerySplat copies unique media into its managed library, skips unchanged files on repeat scans and leaves source files intact.
- **Find familiar faces.** Optional on-device analysis suggests groups of similar faces. Review a group, remove mismatches and enter a name to label matching memories together. New matches still need confirmation.
- **Use your own name hints.** Save names locally in Settings to suggest people from filenames and folder names. Confirmed people can also provide hints.
- **Classify several items together.** Select a page or individual memories, add people and labels, confirm suggestions and correct estimated years.
- **Move media into albums.** GallerySplat handles moving its managed copies. Import-source files stay where they are.
- **Delete unwanted media.** Delete the photo or video you are viewing, or select multiple memories and delete them together. Confirmation permanently removes the managed files, thumbnails, previews and face records from the library and disk. Import-source originals stay intact.
- **Watch and listen locally.** Play supported videos in the app. Optional installed FFmpeg provides additional thumbnails and compatible video previews.
- **Keep a portable library.** The app and its adjacent `data/` folder can travel together. An imported library works independently of its original source folder.
- **Export the app alone.** Create a portable ZIP with an empty data folder from Settings.

## Get started

1. Download the ZIP for your operating system and extract it into a writable folder.
2. Open GallerySplat, then **Settings & import → Choose folder**.
3. Select your photo/video folder and choose **Scan & import**.
4. Browse years, people or the album preview. Select a memory to edit its details, or open it to view the photo or video.

When you add media to your source folder, run **Scan & import** again. New unique files are copied to `data/media/`; unchanged files are skipped. Existing people, labels and corrections are preserved. You can also choose another source folder to add more media to the same gallery.

## Delete media

In the viewer, choose **Delete from disk…**. For bulk deletion, select memories in the grid and choose **Delete selected…**. Review the confirmation, then choose **Delete permanently**. This removes the managed copies from every album and disk, including their viewing assets and face-analysis records. There is no undo or trash copy.

Finish or stop active library jobs before deleting; face analysis can be resumed afterward. Import-source files and external backups remain. Scanning those sources again can re-import deleted files. If cleanup is interrupted, reopen the library to finish it.

## People and face groups

**Name hints** in Settings use names you provide and people already confirmed in the library. Hints are suggestions, not identifications. A repeat scan can update suggestions for unchanged media without copying it again.

For visual matching, open **Face groups → Download local face tools**. This optional setup needs Python 3.10–3.13 and about 100 MB of downloads. Once installed, choose **Find / resume face groups**. Analysis works locally on photo thumbnails and video cover frames; your images and face features are not uploaded.

Open a suggested group, use **Not this person** to separate incorrect matches, then enter a name and choose **Apply name to group**. Existing people and labels remain. You can give several groups the same name when one person appears in separate groups.

Stop analysis whenever you need to; completed memories are checkpointed and skipped on resume. Later matches in a named group need your confirmation. Matching can miss small faces, split one person into several groups or group different people together, so review before bulk naming. Only the cover frame of each video is analyzed.

Use **Optional tools and privacy** to remove the face tools or clear derived face-analysis results. Confirmed People labels remain until you edit them in memory details.

## Your library

- `data/catalog.sqlite`: people, labels, years and source provenance.
- `data/media/`: managed copies of your photos and videos.
- `data/thumbs/` and `data/previews/`: viewing assets.
- `data/faces.sqlite`: optional face groups, face crops, features and checkpoints.

Back up the **whole data folder** with GallerySplat and its jobs stopped. To upgrade, replace the executable and keep your existing data folder. App-only ZIPs start with an empty data folder.

Ordinary browsing works offline without accounts, telemetry or an external browser. The app opens its own window using your operating system's embedded webview. Optional face setup downloads pinned software and verified models; analysis then runs on your computer. Source files are never moved or deleted by imports or album moves.

## Requirements

| Platform | Runtime |
| --- | --- |
| Linux, Intel/AMD 64-bit | GTK4 and WebKitGTK 6.0; Debian 13 packages: `libgtk-4-1`, `libwebkitgtk-6.0-4` |
| Windows, Intel/AMD 64-bit | Microsoft WebView2 Runtime |
| macOS, Intel or Apple silicon | System WebKit |

Video playback depends on system codecs. Install FFmpeg locally for additional thumbnails and compatible previews. Face tools are optional; ordinary browsing needs neither Python nor model downloads.

JPEG, PNG, GIF, WebP, TIFF, BMP and common video containers are indexed. HEIC/AVIF and legacy previews depend on the OS and optional FFmpeg support. ZIP/7z and encrypted files are not expanded. Years use capture metadata when available, followed by filenames, dated folders and modification time. Estimated years are shown in details and can be corrected.

This is an unsigned preview. Linux launch and core workflows have been checked; Windows and macOS packages are cross-built and still need native qualification. Follow your operating system's security policies. [Checks and limitations](VALIDATION.md).

<details>
<summary>Build from source</summary>

Go 1.27.4 and the pinned dependencies in `go.mod` / `go.sum` are used. The frontend needs no Node build.

```sh
CGO_ENABLED=0 go build -buildvcs=false -trimpath -tags purego -o GallerySplat ./cmd/gallerysplat
go build -buildvcs=false -trimpath -o gallerysplat-cli ./cmd/gallerysplat-cli
go test -race ./internal/library ./internal/desktop
CGO_ENABLED=0 go vet -tags purego ./...
python3 scripts/package.py --os linux --arch amd64 --binary GallerySplat
```

Run with `GallerySplat --data /your/library` to override the adjacent data folder. Optional CLI commands: `gallerysplat-cli --data /your/library --setup-faces`, `--faces`, `--import /your/source` and `--verify`.

</details>

[Third-party notices](THIRD-PARTY-NOTICES.txt) · [Dependency inventory](dependency-inventory.json). Engineering guidance: [Go App Builder](https://mguhlin.github.io/vcc/skills/go-app-builder/), by Miguel Guhlin, CC BY 4.0.
