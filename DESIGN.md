# GallerySplat design

GallerySplat is a local family photo and video workspace. Browsing years, classifying people and importing media are the primary tasks. The three-column navigation/gallery/inspector layout preserves those tasks.

It shares SplatWorks neutral surfaces (#ffffff, #f8fafc), ink (#0f172a), purple actions (#7c3aed), pale-purple selection (#ede9fe), system typography, compact controls, visible focus and the suite rainbow header band. Photos supply the visual emphasis. No remote fonts or decorative media are required. The reader remains distinct from RSSSplat through its image grid and classification inspector.

Each installation keeps an independent adjacent data library. The app ships without configured names, source folders or example media. Styling does not migrate or rewrite catalog data.

The home view is a stable, bounded three-row album sampler. The full catalog is an explicit paged view. A scenery-only album-cover illustration provides loading feedback with accessible live text; there is no timed animation or slideshow.

Optional local face inference uses pinned YuNet/SFace models through an isolated Python/OpenCV worker. Go owns catalog access, persisted crops/features, grouping and named confirmation. Analysis never assigns names by itself. Optional models/runtime live outside portable data and can be removed. Face suggestions, classifications and source originals remain distinct.
