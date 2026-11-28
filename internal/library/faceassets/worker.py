# Fixed, offline JSON-lines worker. It receives bounded thumbnail bytes, never source paths.
import base64,hashlib,json,math,os,sys
from pathlib import Path
import cv2 as cv
import numpy as np
cv.setNumThreads(2)
root=Path(sys.argv[1])
for name,digest in [('yunet.onnx','8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4'),('sface.onnx','0ba9fbfa01b5270c96627c4ef784da859931e02f04419c829e83484087c34e79')]:
 if hashlib.sha256((root/name).read_bytes()).hexdigest()!=digest:raise RuntimeError('Face model integrity check failed')
detector=cv.FaceDetectorYN.create(str(root/'yunet.onnx'),'',(320,320),.85,.3,5000)
recognizer=cv.FaceRecognizerSF.create(str(root/'sface.onnx'),'')
print(json.dumps({'ready':True}),flush=True)
for line in sys.stdin:
 try:
  if len(line)>3*1024*1024:raise ValueError('Preview exceeded limit')
  request=json.loads(line);raw=base64.b64decode(request['image'],validate=True)
  if len(raw)>2*1024*1024:raise ValueError('Preview exceeded limit')
  image=cv.imdecode(np.frombuffer(raw,dtype=np.uint8),cv.IMREAD_COLOR)
  if image is None or image.shape[0]*image.shape[1]>640*640:raise ValueError('Preview dimensions unavailable or too large')
  height,width=image.shape[:2];detector.setInputSize((width,height));_,detected=detector.detect(image);faces=[]
  for face in ([] if detected is None else detected[:32]):
   if min(face[2],face[3])<20:continue
   feature=recognizer.feature(recognizer.alignCrop(image,face)).flatten().astype(np.float32)
   norm=float(np.linalg.norm(feature))
   if feature.size!=128 or not math.isfinite(norm) or norm<1e-8:continue
   feature/=norm
   x,y,w,h=map(float,face[:4]);pad=.2*max(w,h);crop=image[max(0,int(y-pad)):min(height,int(y+h+pad)),max(0,int(x-pad)):min(width,int(x+w+pad))]
   if crop.size==0:continue
   crop=cv.resize(crop,(112,112));ok,encoded=cv.imencode('.jpg',crop,[cv.IMWRITE_JPEG_QUALITY,85])
   if ok:faces.append({'vector':feature.tolist(),'crop':base64.b64encode(encoded.tobytes()).decode()})
  print(json.dumps({'faces':faces},allow_nan=False),flush=True)
 except Exception:
  print(json.dumps({'error':'This preview could not be analyzed; the original is unchanged.'}),flush=True)
