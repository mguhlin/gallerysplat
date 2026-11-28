#!/usr/bin/env python3
"""Collect license notices for every shipped desktop target."""
import json,os,subprocess
from pathlib import Path
root=Path(__file__).resolve().parents[1];dec=json.JSONDecoder();modules={};targets={}
for target in [('linux','amd64'),('windows','amd64'),('darwin','amd64'),('darwin','arm64')]:
 env={**os.environ,'GOOS':target[0],'GOARCH':target[1],'CGO_ENABLED':'0'}
 raw=subprocess.check_output(['go','list','-deps','-json','-tags','purego','./cmd/gallerysplat'],cwd=root,env=env,text=True);pos=0;used=set()
 while pos<len(raw):
  while pos<len(raw) and raw[pos].isspace():pos+=1
  if pos>=len(raw):break
  package,n=dec.raw_decode(raw,pos);pos=n;m=package.get('Module')
  if m and not m.get('Main') and m.get('Dir'):modules[m['Path']]=m;used.add(m['Path'])
 targets['/'.join(target)]=sorted(used)
sums={}
for line in (root/'go.sum').read_text().splitlines():
 fields=line.split()
 if len(fields)==3:sums[(fields[0],fields[1])]=fields[2]
text=['GallerySplat third-party components\n\nGo modules used across the shipped desktop targets.\nSystem GTK/WebKit/WebView runtimes are separately installed and not bundled.\n'];missing=[]
for name,m in sorted(modules.items()):
 text.append('\n'+'='*72+'\n'+name+' '+m.get('Version','')+'\n');base=Path(m['Dir']);files=[p for p in base.iterdir() if p.is_file() and p.name.lower().startswith(('license','copying','notice','copyright','licence'))]
 if not files:missing.append(name);text.append('License notice not found at module root; inspect module source before public distribution.\n')
 for p in sorted(files):text.append('\n'+p.name+'\n'+p.read_text(errors='replace')+'\n')
text.append('\nGo standard library and runtime\n'+(Path(subprocess.check_output(['go','env','GOROOT'],text=True).strip())/'LICENSE').read_text())
text.append('\nOptional local face grouping (downloaded separately)\nYuNet detector: MIT, Shiqi Yu. SFace recognizer: Apache-2.0, OpenCV Zoo contributors.\nPinned OpenCV Zoo revision: 48b10fa505aeb51fbd127fc60a5c660040e823b7.\nOpenCV/NumPy binary wheels and models are optional; runtime licenses remain with their installed packages.\n')
for name in ['YUNET-LICENSE.txt','SFACE-LICENSE.txt']:text.append('\n'+name+'\n'+(root/'internal/library/faceassets'/name).read_text())
text.append('\nBundled local background-cutout runtime (Apache-2.0 / MIT)\nPinned runtime file hashes: internal/desktop/ui/bg-vendor/checksums.json.\nOptional ORMBG model revision: 034e2d884afbab897e10e78fc5bb566b29533fd6. Model weights are downloaded separately; no media is uploaded.\n')
for name in ['LICENSE-transformers.txt','LICENSE-onnxruntime.txt','ThirdPartyNotices-onnxruntime.txt','LICENSE-ORMBG.txt','LICENSE-jinja.txt']:
 text.append('\n'+name+'\n'+(root/'internal/desktop/ui/bg-vendor'/name).read_text())
(root/'THIRD-PARTY-NOTICES.txt').write_text(''.join(text));(root/'internal/desktop/legal/THIRD-PARTY-NOTICES.txt').write_text(''.join(text))
(root/'dependency-inventory.json').write_text(json.dumps({'targets':targets,'modules':[{'path':n,'version':m.get('Version'),'sum':sums.get((n,m.get('Version')))} for n,m in sorted(modules.items())],'missing_root_license':missing,'background_runtime':json.loads((root/'internal/desktop/ui/bg-vendor/checksums.json').read_text()),'optional_background_model':{'bundled':False,'revision':'034e2d884afbab897e10e78fc5bb566b29533fd6','sha256':'ffbcae62a7b675d616e64cb392ee028786c4cf74f83596590fba13733ef00171','bytes':44315205},'optional_face_tools':{'bundled':False,'opencv':'4.12.0.88','numpy':'2.2.6','wheel_hashes':'internal/library/faceassets/requirements.txt','opencv_zoo_revision':'48b10fa505aeb51fbd127fc60a5c660040e823b7','models':['yunet.onnx','sface.onnx']}},indent=2));print(len(modules),'modules across',len(targets),'targets; missing root licenses:',missing)
