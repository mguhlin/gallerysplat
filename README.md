# GallerySplat

**Your memories, together.** A local photo and video gallery for Linux, Windows and macOS.

[Website](https://mguhlin.github.io/gallerysplat/) · [Download 0.4.1-preview](https://github.com/mguhlin/gallerysplat/releases/tag/v0.4.1-preview) · [User guide](https://mguhlin.github.io/gallerysplat/guide.html)

![GallerySplat album artwork](docs/gallerysplat-cover.png)

## What you can do

- **Enjoy an album preview.** Open a calm, three-row selection from different albums. It stays still while you work and refreshes occasionally when idle. Choose **Browse all memories** to explore the complete library in pages.
- **Organize with tags.** Add/remove People, Year and custom tags such as Family, Work, Vacation or a project name, individually or in bulk. Browse those tag collections, or search filenames and paths. Files stay in place.
- **Bring in new memories.** Choose a source folder and scan its subfolders. GallerySplat copies unique media into its managed library, skips unchanged files on repeat scans and leaves source files intact.
- **Find familiar faces.** Optional on-device analysis suggests groups of similar faces. Review a group, remove mismatches and enter a name to label matching memories together. New matches still need confirmation.
- **Use your own name hints.** Save names locally in Settings to suggest people from filenames and folder names. Confirmed people can also provide hints.
- **Keep your selection while viewing.** Click a photo card to select/deselect it; use its separate **View** button to enlarge it. Viewing or navigating memories preserves your other selections.
- **Classify several items together.** Select a page or individual memories, add people and labels, confirm suggestions and correct estimated years.
- **Move media into albums.** GallerySplat handles moving its managed copies. Import-source files stay where they are.
- **Edit a copy.** Crop, rotate, adjust brightness/contrast/saturation/warmth, erase or restore background pixels, and remove white or colored backgrounds. Optional automatic subject cutouts use a local model. Save a new PNG while keeping the original.
- **Trim and split videos.** Keep a section, remove a section and join the remainder, or split into two MP4 clips. Installed FFmpeg and ffprobe handle processing locally, including audio when present.
- **Print calendars and photo books.** Arrange up to 120 photos with captions, save reusable collections, preview each page and export a PDF locally. Calendars support up to 36 months and Sunday/Monday week starts; books offer covers and one/two/four-photo layouts.
- **Keep accurate capture dates.** Retain unknown, year, month, day or second precision, with estimates marked separately. Correct individual or bulk dates, refresh metadata in existing managed copies, and filter by known capture days.
- **Create standalone photo galleries.** Select photos, choose Family/Work/Travel or a custom album type, add a title and captions, and reorder the cover and photos. Export an offline website ZIP with adjustable slideshow timing, optional auto-start/loop, thumbnails, zoom/pan and full-screen viewing.
- **Delete unwanted media.** Delete the photo or video you are viewing, or select multiple memories and delete them together. Confirmation permanently removes the managed files, thumbnails, previews and face records from the library and disk. Import-source originals stay intact.
- **Watch and listen locally.** Play supported videos in the app. Optional installed FFmpeg provides additional thumbnails and compatible video previews.
- **Keep a portable library.** The app and its adjacent `data/` folder can travel together. An imported library works independently of its original source folder.
- **Export the app alone.** Create a portable ZIP with an empty data folder from Settings.

## People, years and folders

Organize primarily with **People**, **Year** and **custom tags**. Add or remove tags from one memory or a selection using the tag controls and removable tag chips. Browse the corresponding collections in the sidebar. In **People to classify**, the tag type defaults to **People**: enter a name and choose **Confirm people**. Those memories leave the queue immediately. Elsewhere, **Automatic** recognizes locally known people and four-digit years; other text becomes a custom tag. Choose People explicitly for a new name. Custom tags describe events/albums and do not confirm a person. A memory can have several People/custom tags and one Year tag; removing a Year leaves it unassigned. Tag changes leave files in place.

**Advanced file storage → Move files to a folder** changes its location on disk beneath the managed library. Destination folders can have any supported name and do not have to begin with a year. Classifying people does not move files. Standalone slideshow galleries are curated selections with a title and album type; exporting them also leaves library files in place.

## Get started

1. Download the ZIP for your operating system and extract it into a writable folder.
2. Select **Choose a folder** in the empty library, or use **Settings & import** in an existing library.
3. Review both paths and choose **Estimate space**. Allow extra space for previews. Choose **Scan & import** to copy your media.
4. Browse years, people or the album preview. Select a memory to edit its details, or open it to view the photo or video.

When you add media to your source folder, run **Scan & import** again. New unique files are copied to `data/media/`; unchanged files are skipped. Existing people, labels and corrections are preserved. You can also choose another source folder to add more media to the same gallery.

## Edit photos and videos

Open a memory and choose **Edit a copy…**. The photo editor offers a drag crop or keyboard-editable crop coordinates, rotation, color adjustments, before/after, Undo, white/color background removal, and erase/restore brushes. Save creates a new PNG with the original's year, people and labels. Original media and import sources remain intact. Photo editing uses a working copy up to 4000 pixels per edge / 16 megapixels; source images up to 40 megapixels are supported. Animated images edit one still frame. Convert unsupported formats to PNG/JPEG first.

For **Automatic subject cutout**, explicitly download the optional 44 MB ORMBG model. The inference runtime is bundled and model files are pinned and hash-verified. No Python or account is needed. Processing runs locally with no image upload; inspect edges before saving. Stop cancels the worker. The model can be removed from the editor; saved edits remain. Browsing and white/color removal need no model.

For video, choose **Keep only the selected section**, **Delete the selected section and join the rest**, or **Split into two clips**. Enter seconds or use the playhead to set the start/end. New clips are H.264/AAC MP4, with audio when present. Install FFmpeg and ffprobe; finish or stop active library jobs before rendering. Originals are kept. Limits: 24-hour source duration, two-hour processing deadline and 8 GB per output. Windows/macOS native runtime qualification remains open.

## Export a standalone gallery

Filter to Photos, select the memories and choose **Export photo gallery…**. Enter a title, choose **Family**, **Work**, **Travel** or **Other**, and arrange the photos. The first photo becomes the cover. Titles and captions are optional and do not automatically include filenames or people labels.

Set **Seconds per photo** (1–3600), **Start slideshow automatically**, and **Loop the slideshow**. Viewers can change timing, pause/resume, choose thumbnails, zoom/pan or view full screen. Export up to 500 photos as a ZIP, extract it and open `index.html`. The same files can be hosted as a static website; GallerySplat does not publish them for you.

Exports contain 2048-pixel JPEG viewing copies with transparency flattened on white. They omit EXIF, catalog data, source paths and face labels. Album type is a display label, not an access restriction: anyone with the exported files can view them. These exports are photo galleries; video editing is available separately.

## Capture dates and precision

New imports retain full EXIF original capture dates and video creation dates when available. Camera times without a known offset stay local; video offsets are preserved. Filename/folder dates, EXIF image-modification times and filesystem modification times remain estimates. Choose **Capture date & precision** in memory details to correct dates for one item or a selection. Precision can be Unknown, Year, Month, Day or Second. Changing a date updates the Year tag without moving media. Changing a Year to a different year reduces date precision to that year; removing its Year clears its date.

**Filter by capture date** includes only non-estimated Day/Second dates within the inclusive range, using each photo's recorded calendar day rather than converting timezones. Year/month-only and estimated dates stay excluded until corrected. Ordinary people/label edits and re-imports preserve capture dates.

For an existing library, **Settings → Refresh existing capture dates** reads only managed copies, checkpoints each item and resumes after stopping. It preserves manual corrections and edited-copy dates. Legacy dates initially retain year precision; the app never invents January 1 dates. Before upgrading a nonempty schema-1 catalog, the app saves a uniquely named `catalog-before-capture-dates-*.sqlite` backup inside `data/`, then applies a transactional schema-2 migration. Keep the entire data folder backed up; older app versions cannot open schema 2. Restore a pre-upgrade whole-library backup to downgrade.

## Calendars and photo books

1. Select photos from the library, People, Year or custom-tag collections, optionally using capture-date filters. Choose **Create calendar / book…**, or open **Calendars & photo books** in the sidebar.
2. Add selected photos or all photos from the current view (up to 120), reorder with Move up/down, and add optional photo titles and captions. Sort by capture date puts known dates first. The first photo supplies a book cover. Photos are referenced, never moved.
3. Choose **Calendar** or **Photo book**, A4/Letter/8.5-inch square paper, portrait/landscape orientation, 5–30 mm margins, whole-photo fitting or cropped frames, and optional page numbers.
4. For calendars, choose the first/last month (up to 36), Sunday/Monday week start, and photos above or beside dates. One photo is used per month, repeating the sequence when necessary. Calendar months are independent of photo capture dates. Books use one, two or four photos per page and an optional separate cover; the cover photo is also included in the book sequence.
5. **Save collection** keeps its order, captions and settings in this library; **Save as new collection** makes a separate copy. Saved collections remain available when photos are later deleted, with missing photos reported during preview. Removing a saved collection leaves media and PDFs intact.
6. Choose **Refresh print preview**, inspect each page and its crop, resolution and text-shortening warnings, then **Save PDF…**. Choose a new filename in the native dialog. Stop cancels processing; existing files are never overwritten. Open the finished PDF in a PDF viewer to print.

PDFs use locally embedded Go fonts and JPEG copies up to 4000 pixels per edge from source images up to 40 megapixels. Images below 150 DPI at their chosen size produce a warning. Captions allow 600 characters; long text is shortened with an explicit warning. Unsupported font characters produce an actionable error before export. Animated images use a still frame; convert unsupported image formats to PNG/JPEG first. Photo data per PDF is limited to 96 MB. Sources, EXIF, catalog paths, People labels and maintenance timestamps are excluded. Anyone with a PDF can view its photos and the titles/captions you enter. No Python, model download, account, browser-print support or network connection is required for print export.

## Delete media

In the viewer, choose **Delete from disk…**. For bulk deletion, select memories in the grid and choose **Delete selected…**. Review the confirmation, then choose **Delete permanently**. This removes the managed copies from every album and disk, including their viewing assets and face-analysis records. There is no undo or trash copy.

Finish or stop active library jobs before deleting; face analysis can be resumed afterward. Import-source files and external backups remain. Scanning those sources again can re-import deleted files. If cleanup is interrupted, reopen the library to finish it.

## People and face groups

**Name hints** in Settings use names you provide and people already confirmed in the library. Hints apply to memories without confirmed people. Once you assign people, confirmed names determine Person views and counts; older filename suggestions no longer keep the image under another person. Choose Replace people and labels when you intend to replace existing confirmed names, or Add to keep other confirmed people. A repeat scan can update suggestions for unchanged media without copying it again.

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

This is an unsigned preview. Extracted packages passed startup checks on Linux, Windows and both Mac architectures. File dialogs, printing, editing and codecs still need full device testing. Follow your operating system's security policies. [Checks and limitations](VALIDATION.md).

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

[About the Developer](https://splatworks.org/wiki/about-developer) · [Buy Me a Coffee](https://buymeacoffee.com/drawsplat). These links are also available in Settings.

Print exports are available locally: see [Calendars and photo books](#calendars-and-photo-books) and the [print design](DESIGN.md#print-exports).
