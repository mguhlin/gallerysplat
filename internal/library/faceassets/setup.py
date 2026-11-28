# Optional local face tools. No library paths or media are accepted by this installer.
import hashlib,json,os,shutil,subprocess,sys,tempfile,urllib.request,venv
from pathlib import Path
MODELS=[('yunet.onnx','face_detection_yunet/face_detection_yunet_2023mar.onnx','8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4',232589),('sface.onnx','face_recognition_sface/face_recognition_sface_2021dec.onnx','0ba9fbfa01b5270c96627c4ef784da859931e02f04419c829e83484087c34e79',38696353)]
REVISION='48b10fa505aeb51fbd127fc60a5c660040e823b7'
def note(message):print(json.dumps({'message':message}),flush=True)
def main():
 root=Path(sys.argv[1]);assets=Path(sys.argv[2])
 if not (3,10)<=sys.version_info[:2]<=(3,13):raise RuntimeError('Face tools currently need Python 3.10 through 3.13. GallerySplat itself does not need Python.')
 root.mkdir(parents=True,exist_ok=True)
 # Keep the final venv path fixed: venv scripts embed absolute paths.
 env=root/'venv';python=env/('Scripts/python.exe' if os.name=='nt' else 'bin/python')
 note('Preparing the optional Python environment…');venv.EnvBuilder(with_pip=True,clear=False).create(env)
 note('Downloading verified OpenCV and NumPy wheels. Your photos stay on this computer.')
 result=subprocess.run([str(python),'-I','-m','pip','install','--disable-pip-version-check','--no-input','--require-hashes','--only-binary=:all:','--no-deps','-r',str(assets/'requirements.txt')],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True)
 if result.returncode:raise RuntimeError('Could not install the pinned face tools. Check internet access and Python version; no source files were changed.')
 for name,remote,digest,size in MODELS:
  destination=root/name
  if destination.exists() and destination.stat().st_size==size and hashlib.sha256(destination.read_bytes()).hexdigest()==digest:continue
  note('Downloading '+name+' (local face model)…');temp=root/(name+'.download')
  try:
   request=urllib.request.Request('https://media.githubusercontent.com/media/opencv/opencv_zoo/'+REVISION+'/models/'+remote,headers={'User-Agent':'GallerySplat-face-setup'})
   with urllib.request.urlopen(request,timeout=90)as response,temp.open('wb')as out:
    remaining=size
    while True:
     chunk=response.read(min(65536,remaining+1))
     if not chunk:break
     remaining-=len(chunk)
     if remaining<0:raise RuntimeError('Model exceeded its declared size')
     out.write(chunk)
   if temp.stat().st_size!=size or hashlib.sha256(temp.read_bytes()).hexdigest()!=digest:raise RuntimeError('Model checksum did not match; download rejected')
   temp.replace(destination)
  finally:temp.unlink(missing_ok=True)
 for name in ['YUNET-LICENSE.txt','SFACE-LICENSE.txt']:shutil.copyfile(assets/name,root/name)
 subprocess.run([str(python),'-I','-c','import cv2; assert hasattr(cv2,"FaceRecognizerSF") and hasattr(cv2,"FaceDetectorYN")'],check=True)
 (root/'ready.json').write_text(json.dumps({'format':'gallerysplat-face-tools/v1','opencv':'4.12.0.88','models':REVISION}))
 note('Local face tools are ready. You can disconnect from the internet.')
if __name__=='__main__':
 try:main()
 except Exception as e:note(str(e));sys.exit(1)
