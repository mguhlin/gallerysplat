'use strict';
const data=JSON.parse(document.getElementById('galleryData').textContent), $=id=>document.getElementById(id);
let index=0,zoom=1,x=0,y=0,timer=null,drag=null;
$('albumTitle').textContent=data.title;$('brand').textContent=data.title;$('albumType').textContent=data.type+' album';$('albumCount').textContent=data.photos.length+' photographs';$('coverImage').src=data.photos[0].image;
function stopTour(){clearInterval(timer);timer=null;$('tour').setAttribute('aria-pressed','false');$('tour').textContent='Play slideshow'}
function transform(){const b=$('viewport').getBoundingClientRect();x=Math.max(-b.width*(zoom-1)/2,Math.min(b.width*(zoom-1)/2,x));y=Math.max(-b.height*(zoom-1)/2,Math.min(b.height*(zoom-1)/2,y));$('photo').style.transform=`translate(${x}px,${y}px) scale(${zoom})`;$('zoomValue').value=Math.round(zoom*100)+'%'}
function reset(){zoom=1;x=y=0;transform()}
function show(n,manual=true){if(manual)stopTour();index=Math.max(0,Math.min(data.photos.length-1,n));const p=data.photos[index];$('photo').src=p.image;$('photo').alt=p.title;$('photoTitle').textContent=p.title;$('caption').textContent=p.caption;$('caption').hidden=!p.caption;$('counter').textContent='Photo '+(index+1)+' of '+data.photos.length;$('previous').disabled=index===0;$('next').disabled=index===data.photos.length-1;$('status').textContent=(index+1)+' / '+data.photos.length;[...$('filmstrip').children].forEach((b,i)=>b.setAttribute('aria-current',String(i===index)));reset()}
function open(){ $('cover').hidden=true;$('explorer').hidden=false;show(index);$('viewport').focus() }
data.photos.forEach((p,n)=>{const b=document.createElement('button'),img=document.createElement('img');img.src=p.thumb;img.alt='';img.loading='lazy';b.setAttribute('aria-label','View '+p.title);b.append(img);b.onclick=()=>{open();show(n)};$('filmstrip').append(b)});
$('start').onclick=open;$('brand').onclick=e=>{e.preventDefault();stopTour();$('cover').hidden=false;$('explorer').hidden=true};$('previous').onclick=()=>show(index-1);$('next').onclick=()=>show(index+1);$('zoomIn').onclick=()=>{zoom=Math.min(5,zoom+.25);transform()};$('zoomOut').onclick=()=>{zoom=Math.max(1,zoom-.25);transform()};$('reset').onclick=reset;
function playSlides(){open();$('tour').setAttribute('aria-pressed','true');$('tour').textContent='Pause slideshow';const seconds=Math.max(1,Math.min(3600,Number($('slideSeconds').value)||8));$('slideSeconds').value=seconds;timer=setInterval(()=>{if(index>=data.photos.length-1){if($('loopSlides').checked)show(0,false);else stopTour();return}show(index+1,false)},seconds*1000)}
$('slideSeconds').value=data.slideSeconds||8;$('loopSlides').checked=!!data.loop;
$('tour').onclick=()=>{if(timer)stopTour();else playSlides()};$('slideSeconds').onchange=()=>{if(timer){stopTour();playSlides()}};
$('photoMode').onclick=()=>{const enabled=document.body.classList.toggle('photo-mode');$('photoMode').setAttribute('aria-pressed',String(enabled))};
$('fullscreen').onclick=async()=>{try{if(document.fullscreenElement)await document.exitFullscreen();else await document.documentElement.requestFullscreen()}catch{$('status').textContent='Full screen is unavailable in this viewer.'}};
$('help').onclick=()=>$('helpDialog').showModal();$('closeHelp').onclick=()=>$('helpDialog').close();
window.addEventListener('keydown',e=>{if($('helpDialog').open||$('explorer').hidden)return;if(['ArrowLeft','ArrowRight','+','=','-','r','R'].includes(e.key))e.preventDefault();if(e.key==='ArrowLeft')show(index-1);if(e.key==='ArrowRight')show(index+1);if(e.key==='+'||e.key==='=')$('zoomIn').click();if(e.key==='-')$('zoomOut').click();if(e.key.toLowerCase()==='r')reset()});
$('viewport').onpointerdown=e=>{if(zoom<=1)return;drag={id:e.pointerId,x:e.clientX,y:e.clientY,ox:x,oy:y};$('viewport').setPointerCapture(e.pointerId)};
$('viewport').onpointermove=e=>{if(!drag||drag.id!==e.pointerId)return;x=drag.ox+e.clientX-drag.x;y=drag.oy+e.clientY-drag.y;transform()};$('viewport').onpointerup=$('viewport').onpointercancel=()=>drag=null;
window.addEventListener('blur',stopTour);document.addEventListener('visibilitychange',()=>{if(document.hidden)stopTour()});show(0);

if(data.autoplay)playSlides();
