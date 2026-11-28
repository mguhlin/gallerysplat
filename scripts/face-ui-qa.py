#!/usr/bin/env python3
"""One-portrait local face workflow fixture. Requires installed optional tools; only synthetic QA hosts are accepted."""
from pathlib import Path
import json,time,sys,urllib.request
from playwright.sync_api import sync_playwright,expect
url=sys.argv[1];out=Path(sys.argv[2]);out.mkdir(exist_ok=True)
assert urllib.request.urlopen(url).headers.get('X-GallerySplat-QA')=='synthetic-only', 'Refusing to change a non-synthetic library'
with sync_playwright() as p:
 b=p.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True);page=b.new_page(viewport={'width':1440,'height':950});errors=[];requests=[]
 page.on('pageerror',lambda e:errors.append(str(e)));page.on('request',lambda r:requests.append(r.url))
 page.add_init_script("""(()=>{const original=window.fetch;window.fetch=async(...args)=>{if(String(args[0]).includes('/api/showcase'))await new Promise(r=>setTimeout(r,1200));return original(...args)}})();""")
 page.goto(url,wait_until='domcontentloaded');expect(page.locator('#loadingCover')).to_be_visible();expect(page.locator('#coverMessage')).to_contain_text('Loading your memories');assert page.locator('#appShell').evaluate('(e)=>e.inert')
 page.locator('#loadingCover img').evaluate('(i)=>i.decode()');page.screenshot(path=str(out/'loading-cover.png'))
 expect(page.locator('#loadingCover')).to_be_hidden();expect(page.locator('.memory')).to_have_count(1);expect(page.locator('#previewControls')).to_be_visible();assert not any('/api/items?' in r for r in requests)
 page.locator('#faceGroupsButton').click();expect(page.locator('#facesDialog')).to_be_visible();page.locator('#faceAnalyze').click();expect(page.locator('.face-group')).to_have_count(1,timeout=30000);page.screenshot(path=str(out/'face-groups.png'))
 page.locator('.face-group').click();expect(page.locator('.face-match')).to_have_count(1);page.locator('#faceName').fill('Test Person');page.locator('#faceApply').click();expect(page.locator('#faceMessage')).to_contain_text('added to 1 memories');expect(page.locator('#peopleNav')).to_contain_text('Test Person');page.screenshot(path=str(out/'name-face-group.png'))
 page.get_by_role('button',name='Not this person',exact=True).click();expect(page.locator('.face-match')).to_have_count(0);expect(page.locator('#faceMessage')).to_contain_text('Moved to a new group')
 page.locator('#faceBack').click();expect(page.locator('.face-group')).to_have_count(1);page.locator('#faceSetupHelp summary').click();page.locator('#faceClear').click();page.locator('#confirmClearFaces').click();expect(page.locator('.face-group')).to_have_count(0);expect(page.locator('#peopleNav')).to_contain_text('Test Person');page.get_by_label('Close face groups',exact=True).click()
 before=len([r for r in requests if '/api/state' in r]);page.wait_for_timeout(5000);after=len([r for r in requests if '/api/state' in r]);assert after-before<=1,(before,after);assert any('/api/progress' in r for r in requests)
 page.set_viewport_size({'width':700,'height':950});page.wait_for_timeout(1600);assert page.evaluate('document.documentElement.scrollWidth <= innerWidth');page.screenshot(path=str(out/'narrow-preview.png'),full_page=True)
 assert not errors,errors
 print('PASS loading cover, bounded sampler, no eager full-library request, local face scan/review/name/split/clear, labels retained, lightweight polling, 700px layout')
 b.close()
