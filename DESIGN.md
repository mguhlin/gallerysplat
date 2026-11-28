# GallerySplat design

GallerySplat is a local family photo and video workspace. Browsing years, classifying people and importing media are the primary tasks. The three-column navigation/gallery/inspector layout preserves those tasks.

It shares SplatWorks neutral surfaces (#ffffff, #f8fafc), ink (#0f172a), purple actions (#7c3aed), pale-purple selection (#ede9fe), system typography, compact controls, visible focus and the suite rainbow header band. Photos supply the visual emphasis. No remote fonts or decorative media are required. The reader remains distinct from RSSSplat through its image grid and classification inspector.

Each installation keeps an independent adjacent data library. The app ships without configured names, source folders or example media. Styling does not migrate or rewrite catalog data.

The home view is a stable, bounded three-row album sampler. The full catalog is an explicit paged view. A scenery-only album-cover illustration provides loading feedback with accessible live text; there is no timed animation or slideshow.

Optional local face inference uses pinned YuNet/SFace models through an isolated Python/OpenCV worker. Go owns catalog access, persisted crops/features, grouping and named confirmation. Analysis never assigns names by itself. Optional models/runtime live outside portable data and can be removed. Face suggestions, classifications and source originals remain distinct.

## Permanent media deletion

The viewer and grid selection share an ID-only deletion endpoint with explicit confirmation and a 500-item limit. Only managed media and their viewing assets can be removed. Source files and external backups stay outside this operation. There is no trash copy or undo.

Go validates the complete selection before accepting it, serializes library writes and refuses deletion during face analysis. Accepted deletions are journaled before unlinking files. Files retained by interrupted album moves are included. Each item completes independently; a filesystem error can leave partial cleanup, which is retried on library reopen. Pending cleanup blocks later imports and edits. Thumbnail generation is serialized against deletion in the same library instance. Other open applications can still hold files; errors remain visible and cleanup can be retried.

Derived face records are removed and surviving group prototypes are refreshed. Empty groups are removed. This is ordinary filesystem/database deletion, not forensic erasure of backups, OS caches or storage blocks. A future source scan can import the same media again.

## Editing and standalone albums

Edits are new managed files, identified by a hash of their canonical output bytes. Originals and import provenance are unchanged. PNG uploads are bounded and decoded/re-encoded before insertion. Video filters use validated numeric ranges with installed FFmpeg; staged split outputs are catalogued together. Optional background inference uses bundled, hash-inventoried Apache/MIT runtime assets and an explicitly downloaded pinned ORMBG model. Workers receive pixels, cannot read library paths, and use only native-host local model endpoints.

Standalone galleries require native Save authority and an exclusive new ZIP destination. Exports contain resized metadata-free JPEG copies, titles and captions entered by the user, and local viewer assets. JSON is HTML-escaped before embedding and rendered as text. Album type does not confer access control. Slide timing, auto-start and loop are exported and adjustable in the viewer.

## Planned print exports

Status: planned; not part of the current editing/tag/slideshow release.

- Calendar PDF: select images directly or from People, Year and custom tag collections; choose a start/end date and the calendar period to print. Offer page size, orientation, week start, image placement, captions and a print preview. Preserve user-chosen image order with an optional automatic layout. Allow photo-date filtering where dates are actually known.
- Photo album book PDF: create an ordered collection with a title, cover, captions and configurable one-photo/multi-photo page layouts. Offer paper size, orientation, margins and page numbers, followed by a page-by-page print preview and PDF export.
- Date accuracy: extend the catalog to retain full capture dates and date precision before implementing day/month range filters. The current Year tag alone cannot provide reliable exact-date filtering. Keep unknown/estimated dates explicit and allow corrections.
- Delivery: generate PDFs locally with embedded fonts and printable image resolution. Include resolution/crop warnings in the preview, preserve originals, keep source paths and face-analysis records out of PDFs, and use an OS save dialog. Print collections and settings should be reusable without moving media files.
