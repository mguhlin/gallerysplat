#!/usr/bin/env python3
"""Capture-date, calendar and book journeys; only accepts the synthetic QA host."""
import argparse,json,urllib.request,shutil,subprocess,xml.etree.ElementTree as ET
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
from pypdf import PdfReader
p=argparse.ArgumentParser();p.add_argument('url');p.add_argument('pdf',type=Path);p.add_argument('output',type=Path);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
assert urllib.request.urlopen(a.url).headers.get('X-GallerySplat-QA')=='synthetic-only'
def check_pdf(path,pages,size,plan=None):
 r=PdfReader(path);assert len(r.pages)==pages,len(r.pages)
 assert all(abs(float(r.pages[0].mediabox[i])-size[i-2])<1 for i in (2,3)),r.pages[0].mediabox
 assert not any(key in r.metadata for key in ('/CreationDate','/ModDate')),r.metadata
 fonts=[f.get_object() for f in r.pages[0]['/Resources']['/Font'].values()];assert fonts
 for font in fonts:
  for descendant in font.get('/DescendantFonts',[font]):
   descriptor=descendant.get_object()['/FontDescriptor'].get_object();assert '/FontFile2' in descriptor,descriptor
 text='\n'.join(page.extract_text() for page in r.pages);assert 'Example <b>caption</b>' in text,text
 assert 'synthetic.jpg' not in text and '/tmp/' not in text
 if plan:
  bbox=Path(str(path)+'.bbox.html');subprocess.run(['pdftotext','-bbox',str(path),str(bbox)],check=True)
  rendered=ET.parse(bbox).getroot().findall('.//{*}page');assert len(rendered)==len(plan['pages'])
  for actual,expected in zip(rendered,plan['pages']):
   words=actual.findall('.//{*}word')
   for t in expected['texts']:
    if t['size']==10 and t['text'].isdigit():
     assert any(w.text==t['text'] and abs(float(w.attrib['xMin'])-t['x'])<.05 and abs(float(w.attrib['yMax'])-t['y'])<t['size'] for w in words),(t,'calendar day moved from its planned cell')
 return text
with sync_playwright() as pw:
 browser=pw.chromium.launch(executable_path='/usr/bin/google-chrome',headless=True);page=browser.new_page(viewport={'width':1440,'height':1080});errors=[];page.on('pageerror',lambda e:errors.append(str(e)));page.goto(a.url);expect(page.locator('.memory')).to_have_count(3)
 page.locator('.photo').first.click();page.locator('#captureDetails summary').click();page.locator('#capturePrecision').select_option('day');page.locator('#captureValue').fill('2020-02-29');page.locator('#captureEstimated').uncheck();page.locator('#captureForm button').click();expect(page.locator('#captureStatus')).to_have_text('Capture date saved.')
 page.locator('.date-filters summary').click();page.locator('#dateFrom').fill('2020-02-29');page.locator('#dateTo').fill('2020-02-29');page.locator('#applyDateFilter').click();expect(page.locator('.memory')).to_have_count(1)
 page.locator('#clearDateFilter').click();expect(page.locator('.memory')).to_have_count(3);page.locator('#selectPage').click();page.locator('#createPrint').click();expect(page.locator('.print-entry')).to_have_count(3)
 page.locator('#printTitle').fill('Our memories - café');page.locator('#printStart').fill('2020-02');page.locator('#printEnd').fill('2020-03');page.locator('#printWeek').select_option('1');page.locator('.print-entry textarea').first.fill('Example <b>caption</b>');page.locator('#savePrint').click();expect(page.locator('#printStatus')).to_have_text('Collection saved in this library.')
 page.locator('#previewPrint').click();expect(page.locator('#printStatus')).to_contain_text('2 pages ready');expect(page.locator('#printCanvas text').filter(has_text='February 2020')).to_be_visible();assert '29' in page.locator('#printCanvas text').all_text_contents();assert not page.locator('#printCanvas b').count()
 calendar_plan=page.evaluate('printPlan');page.screenshot(path=str(a.output/'calendar-preview.png'));page.locator('#exportPrint').click();expect(page.locator('#printStatus')).to_contain_text('PDF saved',timeout=30000);assert a.pdf.exists();calendar=a.output/'calendar.pdf';shutil.copy2(a.pdf,calendar);text=check_pdf(calendar,2,(595.28,841.89),calendar_plan);assert 'February 2020' in text and '29' in text
 a.pdf.unlink();page.locator('#printKind').select_option('book');page.locator('#printLayout').select_option('4');page.locator('#printPaper').select_option('Letter');page.locator('#printOrientation').select_option('landscape');page.locator('#printFit').select_option('fill');expect(page.locator('#exportPrint')).to_be_disabled();page.locator('.print-entry button').filter(has_text='Move down').first.click();page.locator('#savePrintCopy').click();expect(page.locator('#savedPrint option')).to_have_count(3)
 page.locator('#previewPrint').click();expect(page.locator('#printStatus')).to_contain_text('2 pages ready');page.locator('#printNext').click();expect(page.locator('#printCanvas')).to_have_attribute('aria-busy','false');expect(page.locator('#printCanvas image')).to_have_count(3);expect(page.locator('#printWarnings')).to_contain_text('cropped');page.screenshot(path=str(a.output/'book-preview.png'))
 page.locator('#exportPrint').click();expect(page.locator('#printStatus')).to_contain_text('PDF saved',timeout=30000);book=a.output/'photo-book.pdf';shutil.copy2(a.pdf,book);check_pdf(book,2,(792,612))
 page.locator('#printPage').select_option('0');page.set_viewport_size({'width':700,'height':1000});assert page.locator('#printDialog').evaluate('(e)=>e.scrollWidth<=e.clientWidth+1');page.screenshot(path=str(a.output/'book-narrow.png'));page.locator('#printTitle').fill('Our memories - café edited');page.locator('#savePrint').click();expect(page.locator('#printStatus')).to_have_text('Collection saved in this library.')
 page.locator('#newPrint').click();expect(page.locator('.print-entry')).to_have_count(0);options=page.locator('#savedPrint option').all_text_contents();assert any('edited' in s for s in options)
 saved=page.locator('#savedPrint option').last.get_attribute('value');page.locator('#savedPrint').select_option(saved);page.locator('#loadPrint').click();expect(page.locator('.print-entry')).to_have_count(3);expect(page.locator('#printStatus')).to_contain_text('pages ready')
 page.locator('#deletePrint').click();expect(page.locator('#removePrintConfirm')).to_be_visible();page.keyboard.press('Escape');expect(page.locator('#removePrintConfirm')).not_to_be_visible();page.locator('#deletePrint').click();page.locator('#confirmRemovePrint').click();expect(page.locator('#savedPrint option')).to_have_count(2)
 page.locator('#newPrint').click();expect(page.locator('#discardPrintConfirm')).to_be_visible();page.locator('#keepPrintDraft').click();expect(page.locator('.print-entry')).to_have_count(3)
 # Unsupported glyphs fail visibly rather than silently producing blank text.
 page.locator('#printTitle').fill('Unsupported 😀');page.locator('#previewPrint').click();expect(page.locator('#printStatus')).to_contain_text('cannot display');expect(page.locator('#exportPrint')).to_be_disabled()
 assert not errors,errors;browser.close()
for name in ['calendar','photo-book']:
 subprocess.run(['pdftoppm','-scale-to','1200','-png',str(a.output/(name+'.pdf')),str(a.output/name)],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.PIPE)
(a.output/'results.json').write_text(json.dumps({'result':'PASS','cases':['manual date and precision','exact-day filter excludes estimates','calendar leap day and Monday start','literal captions','calendar PDF with embedded font and no timestamps','photo order and four-photo book','landscape Letter PDF','crop warnings','saved collection round trip','delete confirmation cancellation','unsupported glyph feedback','700px layout'],'consoleErrors':errors},indent=2));print('Print UI and PDF journeys PASS')
