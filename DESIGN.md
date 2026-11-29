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

## Capture dates

Schema 2 retains a canonical capture-date value, explicit precision (unknown/year/month/day/second), estimated flag and provenance. EXIF original capture timestamps keep local camera wall time unless a known offset is available. Video timestamps preserve their offset. Non-original EXIF image times and filename/folder/mtime fallbacks are estimates. Exact-day filters require non-estimated day/second precision and use the recorded calendar day. Year tags and capture dates remain consistent; ordinary classification preserves precise dates. Edited copies inherit capture information.

Migration makes a uniquely named private catalog backup under a reserved SQLite writer transaction before additive schema changes. Legacy rows gain only year precision. A resumable, cancellable metadata refresh reads managed copies, preserves manual/edited dates and leaves original sources untouched. Each completed refresh item is checkpointed; unreadable copies remain retryable.

## Print exports

Calendar and photo-book collections persist bounded JSON settings and ordered media IDs in the catalog (100 collections, 120 photos per collection). They do not move media. Missing references are explicit errors. Titles/captions are user-entered; file names and People labels are never filled in automatically. A calendar spans up to 36 months, with Sunday/Monday weeks and a photo above or beside its dates. Books support optional separate covers and one/two/four-photo pages. Paper size, orientation, margins, fit/crop and page numbers are shared controls.

A single Go page model specifies text baselines using embedded font metrics, image frames and calendar lines. The SVG preview and PDF renderer consume that same geometry. Page navigation waits for normalized photo previews; changed settings invalidate export until another preview succeeds. Crop, effective-resolution and text-overflow warnings accompany the preview. Print text uses the embedded Go fonts; unsupported glyphs are rejected explicitly instead of becoming blank boxes.

Go renders printable JPEG copies locally, normalizes orientation, flattens alpha on white, strips source metadata and embeds fonts in PDFs. The renderer is serialized and bounded to 40-megapixel sources, 4000-pixel working edges, 96 MB of embedded JPEG data and a ten-minute export deadline. Native Save authority supplies an exclusive new destination; renderer JSON never accepts paths. Cancellation removes incomplete output. Source paths, face records and catalog identifiers are absent. Only the generated PDF info-dictionary date entries are masked without changing byte offsets, so maintenance timestamps do not appear in export metadata. Existing PDFs and originals are preserved.
