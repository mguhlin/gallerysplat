#!/usr/bin/env python3
"""Run against the synthetic-only host started by ui-qa-server.go."""
import json,sys,time
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
url=sys.argv[1];out=Path(sys.argv[2]);out.mkdir(parents=True,exist_ok=True)
with sync_playwright() as p:
 browser=p.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True)
 page=browser.new_page(viewport={'width':1440,'height':1000});errors=[]
 page.on('pageerror',lambda e:errors.append(str(e)))
 page.goto(url);expect(page.locator('.memory')).to_have_count(4)
 page.locator('#peopleNav button').filter(has_text='ExampleOne').click();expect(page.locator('.memory')).to_have_count(1)
 page.locator('#all').click();expect(page.locator('.memory')).to_have_count(4)
 page.get_by_label('Select ExampleOne_sample.jpg',exact=True).check();expect(page.locator('#selectionTitle')).to_have_text('Selected memory')
 page.get_by_role('button',name='Confirm suggested people',exact=True).click();expect(page.locator('#editPeople')).to_have_value('ExampleOne')
 page.locator('#advancedMetadata').evaluate('(e)=>e.open=true');page.locator('#editLabels').fill('Birthday, family');page.locator('#editYear').fill('2019');page.get_by_role('button',name='Save classification',exact=True).click();expect(page.locator('#fileInfo')).to_contain_text('2019 · user')
 page.locator('#fileStorage').evaluate('(e)=>e.open=true');page.locator('#moveFolder').fill('2019/Birthday');page.get_by_role('button',name='Move selected memories',exact=True).click();expect(page.locator('#progressText')).to_be_hidden(timeout=20000)
 page.locator('#openViewer').click();expect(page.locator('#viewer')).to_be_visible();page.locator('#viewerClose').click()
 page.locator('#selection details').evaluate('(e)=>e.open=true');expect(page.locator('#sourceDetails')).to_contain_text('media/2019/Birthday')
 page.reload();expect(page.locator('.memory')).to_have_count(4);page.get_by_label('Select ExampleOne_sample.jpg',exact=True).check();expect(page.locator('#editLabels')).to_have_value('Birthday, family')
 page.locator('#selectPage').click();expect(page.locator('#selectionTitle')).to_have_text('4 memories');page.locator('#editPeople').fill('Cousin Ray');page.locator('#advancedMetadata').evaluate('(e)=>e.open=true');page.locator('#editLabels').fill('Holiday');page.get_by_role('button',name='Save classification',exact=True).click();expect(page.locator('#peopleNav')).to_contain_text('Cousin Ray')
 page.locator('#clearSelection').click();page.get_by_role('button',name='View ExampleFour_sample.mp4',exact=True).click();video=page.locator('#viewer video');expect(video).to_have_count(1);
 for _ in range(100):
  if video.evaluate('(v)=>v.readyState')>=2:break
  time.sleep(0.1)
 assert video.evaluate('(v)=>v.readyState')>=2
 video.evaluate('(v)=>v.play()');time.sleep(0.3);assert video.evaluate('(v)=>v.currentTime')>0.1
 page.locator('#viewerClose').click();expect(page.locator('#viewer video')).to_have_count(0)
 page.locator('#settingsButton').click();expect(page.locator('#settings')).to_be_visible();page.locator('#settings button[aria-label="Close settings"]').click()
 page.locator('#search').fill("' OR 1=1 --");expect(page.locator('.memory')).to_have_count(0);page.locator('#search').fill('Birthday');expect(page.locator('.memory')).to_have_count(1)
 page.locator('#all').click();page.screenshot(path=str(out/'desktop.png'),full_page=True)
 page.set_viewport_size({'width':700,'height':950});page.screenshot(path=str(out/'narrow.png'),full_page=True)
 assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'horizontal overflow'
 assert not errors,errors
 (out/'ui-results.json').write_text(json.dumps({'result':'PASS','cases':['person suggestions filter','classify suggestion','persist labels/year','managed move','bulk additive labels/people','video playback','player cleanup','settings dialog','literal SQL-like search','700px layout'],'consoleErrors':errors},indent=2))
 browser.close();print('UI journeys PASS')
