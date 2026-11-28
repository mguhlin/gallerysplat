// Local-only ORMBG inference. Runtime assets are bundled; model assets are served
// by the native host only after explicit, hash-verified optional setup.
self.onmessage=async({data})=>{
 try{
  const t=await import('./bg-vendor/transformers.min.js');
  t.env.allowRemoteModels=false;t.env.allowLocalModels=true;t.env.useBrowserCache=false;t.env.localModelPath='/background-model/';
  t.env.backends.onnx.wasm.numThreads=1;t.env.backends.onnx.wasm.proxy=false;t.env.backends.onnx.wasm.wasmPaths=new URL('./bg-vendor/',self.location.href).href;
  const engine=await t.pipeline('background-removal','onnx-community/ormbg-ONNX',{local_files_only:true,device:'wasm',dtype:'q8'});
  const original=new Uint8ClampedArray(data.pixels);
  const [result]=await engine(new t.RawImage(original,data.width,data.height,4));
  if(result.width!==data.width||result.height!==data.height||result.channels!==4)throw Error('The cutout engine returned unexpected dimensions.');
  for(let i=3;i<original.length;i+=4)original[i]=Math.round(original[i]*result.data[i]/255);
  await engine.dispose();
  self.postMessage({pixels:original.buffer,width:data.width,height:data.height},[original.buffer]);
 }catch(error){self.postMessage({error:error.message||'Automatic cutout failed. Try white/color removal or a smaller image.'})}
};
