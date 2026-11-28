#!/usr/bin/env python3
"""Preview/race/loading checks for the synthetic catalog QA host, never personal data."""
import sys,json,urllib.request
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
url=sys.argv[1];out=Path(sys.argv[2]);out.mkdir(parents=True,exist_ok=True)
assert urllib.request.urlopen(url).headers.get('X-GallerySplat-QA')=='synthetic-only'
with sync_playwright() as p:
 b=p.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True);page=b.new_page(viewport={'width':1440,'height':1000});errors=[];requests=[]
 page.on('pageerror',lambda e:errors.append(str(e)));page.on('request',lambda r:requests.append(r.url))
 page.goto(url);expect(page.locator('#loadingCover')).to_be_hidden()
 count=page.locator('.memory').count();columns=page.locator('#gallery').evaluate(r'(e)=>getComputedStyle(e).gridTemplateColumns.trim().split(/\s+/).length')
 assert count==3*columns and count<=24,(count,columns)
 rows=page.locator('.memory').evaluate_all('(items)=>[...new Set(items.map(i=>Math.round(i.getBoundingClientRect().top)))]');assert len(rows)==3,rows
 ids=lambda:page.locator('.memory .name').all_text_contents()
 first=ids();assert len({name.split(' - ')[0]for name in first})==count,'album sampling repeats albums prematurely'
 page.screenshot(path=str(out/'album-preview.png'),full_page=True)
 page.wait_for_timeout(2500);assert first==ids(),'idle polling changed the preview'
 page.locator('.check input').first.check();page.mouse.move(0,0);page.evaluate('Date.now=(()=>{const now=Date.now();return ()=>now+1800001})()');page.wait_for_timeout(2500);assert first==ids(),'automatic refresh moved a selected photo'
 page.locator('#clearSelection').click();page.locator('#settingsButton').focus();page.wait_for_timeout(2500);assert first!=ids(),'idle preview did not rotate after period'
 page.locator('#browseAll').click();expect(page.locator('.memory')).to_have_count(60);expect(page.locator('#backToPreview')).to_be_visible()
 page.locator('#next').click();expect(page.locator('#pageInfo')).to_contain_text('61–120');page.locator('#backToPreview').click();expect(page.locator('#previewControls')).to_be_visible()
 page.locator('#search').fill('Memory 0299');expect(page.locator('.memory')).to_have_count(1);page.locator('#all').click();expect(page.locator('.memory')).to_have_count(count)
 page.set_viewport_size({'width':700,'height':950});page.wait_for_timeout(700);count=page.locator('.memory').count();columns=page.locator('#gallery').evaluate(r'(e)=>getComputedStyle(e).gridTemplateColumns.trim().split(/\s+/).length');assert count==3*columns and count<=24
 assert page.evaluate('document.documentElement.scrollWidth<=innerWidth');page.screenshot(path=str(out/'narrow-preview.png'),full_page=True)
 assert not errors,errors
 print('PASS three rows, 24 maximum, album coverage, stable polling, selection-safe periodic refresh, 60-item full browsing, pagination, search, responsive rows')
 b.close()
