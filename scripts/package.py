#!/usr/bin/env python3
"""Create an app-only portable ZIP; family data is never added to the archive."""
import argparse,hashlib,json,os,plistlib,shutil,tempfile,zipfile
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser();p.add_argument('--os',choices=['linux','windows','darwin'],required=True);p.add_argument('--arch',choices=['amd64','arm64'],default='amd64');p.add_argument('--binary',type=Path,required=True);p.add_argument('--output',type=Path,default=ROOT/'releases');a=p.parse_args()
if not a.binary.is_file():raise SystemExit('Build the target executable first')
a.output.mkdir(parents=True,exist_ok=True)
name=f'GallerySplat-{a.os}-{a.arch}'
with tempfile.TemporaryDirectory(prefix='gallerysplat-package-') as td:
 folder=Path(td)/name;folder.mkdir();(folder/'data').mkdir()
 if a.os=='darwin':
  contents=folder/'GallerySplat.app/Contents';(contents/'MacOS').mkdir(parents=True);(contents/'Resources').mkdir();dest=contents/'MacOS/GallerySplat';shutil.copyfile(a.binary,dest);dest.chmod(0o755)
  with (contents/'Info.plist').open('wb') as f:plistlib.dump({'CFBundleName':'GallerySplat','CFBundleDisplayName':'GallerySplat','CFBundleIdentifier':'org.gallerysplat.desktop','CFBundleExecutable':'GallerySplat','CFBundlePackageType':'APPL','CFBundleVersion':'0.4.1','CFBundleShortVersionString':'0.4.1','LSMinimumSystemVersion':'12.0','NSHighResolutionCapable':True,'NSAppTransportSecurity':{'NSAllowsLocalNetworking':True}},f)
 else:
  dest=folder/('GallerySplat.exe' if a.os=='windows' else 'GallerySplat');shutil.copyfile(a.binary,dest);dest.chmod(0o755)
 (folder/'START-HERE.txt').write_text('GallerySplat 0.4.1\n\nOpen GallerySplat, choose a folder, then review the library destination before importing.\nThis package contains no photos, videos, catalog, thumbnails, or source paths.\nImports copy originals into the adjacent data folder; keep that folder with the app.\nBack up the whole data folder while the app is closed.\n\nRuntime requirements:\nLinux: GTK4 and WebKitGTK 6.0 (Debian 13: libgtk-4-1, libwebkitgtk-6.0-4).\nWebKit needs sandbox support. On a restricted Linux system, ask your administrator\nto enable WebKit user namespaces for the installed app before running it.\nWindows: Microsoft WebView2 Runtime. macOS: system WebKit.\nNo external browser or internet connection is needed for ordinary use.\nVideo codecs depend on your OS; optional installed FFmpeg adds compatible previews.\n\nPreview release: binaries are unsigned. Native file dialogs and editing still need\nfull device testing. Follow your OS security policies.\nPeople suggestions use names in paths. Optional local face grouping can be installed from Face groups.\nFace models and private face-analysis results are excluded from this app-only package.\n',encoding='utf-8')
 shutil.copyfile(ROOT/'THIRD-PARTY-NOTICES.txt',folder/'THIRD-PARTY-NOTICES.txt')
 out=a.output/(name+'.zip')
 with zipfile.ZipFile(out,'w',zipfile.ZIP_DEFLATED,compresslevel=6) as z:
  for path in sorted(folder.rglob('*')):z.write(path,path.relative_to(td).as_posix())
 with zipfile.ZipFile(out) as z:
  for member in z.namelist():
   rel=member.split('/',1)[1] if '/' in member else ''
   if rel.startswith('data/') and rel!='data/':raise SystemExit('Refusing package with data')
   if any(x in rel.lower() for x in ('catalog.sqlite','import-errors','initial-import','thumbs/','previews/','media/')):raise SystemExit('Unexpected personal data entry')
 print(json.dumps({'package':str(out),'sha256':hashlib.sha256(out.read_bytes()).hexdigest(),'entries':len(z.namelist()),'data':'empty'}))
