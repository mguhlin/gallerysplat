#!/usr/bin/env python3
"""Tag/selection/edit/export journeys on a disposable synthetic-only host."""
import argparse,json,urllib.request,zipfile,tempfile
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
p=argparse.ArgumentParser();p.add_argument('url');p.add_argument('gallery_zip',type=Path);p.add_argument('output',type=Path);p.add_argument('--cutout',action='store_true');a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
assert urllib.request.urlopen(a.url).headers.get('X-GallerySplat-QA')=='synthetic-only'
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True);page=b.new_page(viewport={'width':1440,'height':1000});errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
 page.goto(a.url);expect(page.locator('.memory')).to_have_count(4)
 page.evaluate("""async()=>{const boot=await(await fetch('/api/bootstrap')).json(),p=await(await fetch('/api/items')).json();const r=await fetch('/api/tags',{method:'POST',headers:{'X-GallerySplat':boot.token,'Content-Type':'application/json'},body:JSON.stringify({ids:p.items.map(i=>i.id),kind:'person',tags:['Example Group'],remove:false})});if(!r.ok)throw Error(await r.text())}""")
 page.reload();page.locator('#peopleNav button').filter(has_text='Example Group').click();expect(page.locator('.memory')).to_have_count(4)
 for n in [0,1]:page.locator('.photo').nth(n).click()
 expect(page.locator('.memory.selected')).to_have_count(2)
 page.locator('.photo').first.focus();page.keyboard.press('Space');expect(page.locator('.memory.selected')).to_have_count(1);page.keyboard.press('Space');expect(page.locator('.memory.selected')).to_have_count(2)
 page.locator('.view-memory').nth(2).click();expect(page.locator('#viewer')).to_be_visible();page.locator('#viewerNext').click();page.locator('#viewerClose').click();expect(page.locator('.memory.selected')).to_have_count(2);expect(page.locator('#heading')).to_have_text('Example Group')
 page.get_by_role('button',name='Remove People tag Example Group from selected memories',exact=True).click();expect(page.locator('.memory')).to_have_count(2);expect(page.locator('.memory.selected')).to_have_count(0)
 for n in [0,1]:page.locator('.photo').nth(n).click()
 page.locator('#tagKind').select_option('tag');page.locator('#tagValue').fill('Family, Vacation');page.locator('#addTags').click();expect(page.locator('#tagsNav')).to_contain_text('Family')
 page.locator('#tagsNav button').filter(has_text='Family').click();expect(page.locator('.memory')).to_have_count(2);page.locator('.photo').first.click();page.get_by_role('button',name='Remove custom tag Family from selected memories',exact=True).click();expect(page.locator('.memory')).to_have_count(1)
 page.locator('.photo').click();page.locator('#tagKind').select_option('year');page.locator('#tagValue').fill('1999');page.locator('#addTags').click();expect(page.locator('#tagChips')).to_contain_text('Year: 1999');page.get_by_role('button',name='Remove Year tag 1999 from selected memories',exact=True).click();expect(page.locator('#tagChips')).not_to_contain_text('Year: 1999')
 page.locator('#all').click();page.locator('#kind').select_option('photo');expect(page.locator('.memory')).to_have_count(3);page.locator('.view-memory').first.click();page.locator('#editMemory').click();expect(page.locator('#photoEditStatus')).to_contain_text('Drag a crop',timeout=20000)
 for key,value in [('x','2'),('y','2'),('w','20'),('h','12')]:page.locator('#crop-'+key).fill(value)
 page.locator('#cropApply').click();assert page.locator('#editCanvas').evaluate('(c)=>[c.width,c.height]')==[20,12]
 page.locator('#undoPhoto').click();assert page.locator('#editCanvas').evaluate('(c)=>c.width')>20
 for key,value in [('x','2'),('y','2'),('w','20'),('h','12')]:page.locator('#crop-'+key).fill(value)
 page.locator('#cropApply').click();page.locator('#savePhotoCopy').click();expect(page.locator('#photoEditor')).not_to_be_visible(timeout=20000);expect(page.locator('.memory')).to_have_count(4)
 if a.cutout:
  page.locator('.view-memory').first.click();page.locator('#editMemory').click();expect(page.locator('#photoEditStatus')).to_contain_text('Drag a crop',timeout=20000)
  page.locator('#backgroundMode').select_option('subject');page.locator('#removeBackground').click();expect(page.locator('#photoEditStatus')).to_contain_text('Cutout ready',timeout=180000);page.screenshot(path=str(a.output/'cutout.png'));page.locator('#closePhotoEditor').click()
 page.locator('#selectPage').click();page.locator('#exportGallery').click();page.locator('#galleryTitle').fill('Synthetic album');page.locator('#galleryType').select_option('Work');page.locator('#gallerySlideSeconds').fill('1');page.locator('#galleryAutoplay').check();page.locator('#saveGalleryExport').click();expect(page.locator('#galleryExportDialog')).not_to_be_visible();expect(page.locator('#operation')).to_be_hidden(timeout=30000)
 page.locator('#all').click();page.locator('#kind').select_option('video');expect(page.locator('.memory')).to_have_count(1);page.locator('.view-memory').click();page.locator('#editMemory').click();expect(page.locator('#saveVideoEdit')).to_be_enabled(timeout=20000);page.locator('#videoEnd').fill('0.5');page.locator('#saveVideoEdit').click();expect(page.locator('#videoEditor')).not_to_be_visible();expect(page.locator('#operation')).to_be_hidden(timeout=30000);expect(page.locator('.memory')).to_have_count(2)
 page.locator('#settingsButton').click();page.get_by_role('button',name='About the Developer',exact=True).click();page.get_by_role('button',name='Buy Me a Coffee',exact=True).click();page.get_by_role('button',name='Close settings',exact=True).click();assert not errors,errors
 out=Path(tempfile.mkdtemp(prefix='gallerysplat-offline-qa-'))
 with zipfile.ZipFile(a.gallery_zip) as z:z.extractall(out)
 page.goto((out/'index.html').as_uri());expect(page.locator('#explorer')).to_be_visible();expect(page.locator('#slideSeconds')).to_have_value('1');expect(page.locator('#tour')).to_have_text('Pause slideshow');before=page.locator('#counter').inner_text();page.wait_for_timeout(1200);assert before!=page.locator('#counter').inner_text();page.locator('#tour').click();page.locator('#slideSeconds').fill('2');page.locator('#zoomIn').click();expect(page.locator('#zoomValue')).to_have_text('125%');page.screenshot(path=str(a.output/'offline-desktop.png'));page.set_viewport_size({'width':390,'height':844});assert page.evaluate('document.documentElement.scrollWidth<=innerWidth');page.screenshot(path=str(a.output/'offline-phone.png'));assert not errors,errors
 (a.output/'results.json').write_text(json.dumps({'result':'PASS','cases':['whole-image selection','viewer navigation preserves selection','person tag removal refreshes view','custom tag add/remove and browsing','year tag add/remove','crop/undo/save copy','optional local cutout' if a.cutout else 'cutout not requested','standalone export','offline slideshow timing/autoplay/pause/zoom','phone layout','video trim copy','developer links'],'consoleErrors':errors},indent=2));b.close()
print('Feature UI journeys PASS')
