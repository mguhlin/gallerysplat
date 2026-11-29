#!/usr/bin/env python3
"""Classification-queue regression using the disposable synthetic-only host."""
import sys,urllib.request
from playwright.sync_api import sync_playwright,expect
url=sys.argv[1]
assert urllib.request.urlopen(url).headers.get('X-GallerySplat-QA')=='synthetic-only'
with sync_playwright() as p:
 b=p.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True)
 page=b.new_page(viewport={'width':1440,'height':1000});errors=[]
 page.on('pageerror',lambda e:errors.append(str(e)));page.goto(url)
 expect(page.locator('.memory')).to_have_count(4)
 page.locator('#review').click();expect(page.locator('#tagKind')).to_have_value('person')
 for n in [0,1]:page.locator('.photo').nth(n).click()
 page.locator('#tagValue').fill('New person');expect(page.locator('#addTags')).to_have_text('Confirm people')
 page.locator('#addTags').click();expect(page.locator('.memory')).to_have_count(2)
 expect(page.locator('#reviewCount')).to_have_text('2');expect(page.locator('.memory.selected')).to_have_count(0)
 expect(page.locator('#notice')).to_contain_text('People confirmed')
 remaining=page.evaluate("async()=>{const p=await(await fetch('/api/items?review=unclassified')).json();return p.items[0].id}")
 page.locator('#all').click();expect(page.locator('#tagKind')).to_have_value('auto')
 page.locator('[data-id="'+remaining+'"] .photo').click()
 page.locator('#tagValue').fill('ExampleOne, 2022, Holiday');page.locator('#addTags').click()
 expect(page.locator('#tagChips')).to_contain_text('People: ExampleOne')
 expect(page.locator('#tagChips')).to_contain_text('Year: 2022')
 expect(page.locator('#tagChips')).to_contain_text('Tag: Holiday')
 expect(page.locator('#reviewCount')).to_have_text('1')
 page.locator('#review').click();expect(page.locator('.memory')).to_have_count(1);page.locator('.photo').click()
 page.locator('#tagKind').select_option('tag');page.locator('#tagValue').fill('ExampleTwo, Birthday')
 expect(page.locator('#tagTypeHelp')).to_contain_text('They do not identify people')
 page.locator('#addTags').click();expect(page.locator('.memory')).to_have_count(1)
 expect(page.locator('#notice')).to_contain_text('People classification is unchanged')
 page.locator('#tagKind').select_option('person');page.locator('#tagValue').fill('ExampleTwo')
 page.locator('#addTags').click();expect(page.locator('.memory')).to_have_count(0)
 expect(page.locator('#reviewCount')).to_have_text('0')
 page.locator('#peopleNav button').filter(has_text='ExampleTwo').click()
 expect(page.locator('.memory')).to_have_count(1);page.locator('.photo').click()
 expect(page.locator('#tagChips')).to_contain_text('People: ExampleTwo')
 expect(page.locator('#tagChips')).to_contain_text('Tag: Birthday')
 expect(page.locator('#tagChips')).not_to_contain_text('Tag: ExampleTwo')
 assert not errors,errors
 b.close()
print('People-tag queue journeys PASS')
