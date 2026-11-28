#!/usr/bin/env python3
"""Permanent-deletion UI checks against a disposable synthetic-only host."""
import json, sys, urllib.request
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

url, output = sys.argv[1], Path(sys.argv[2])
output.mkdir(parents=True, exist_ok=True)
assert urllib.request.urlopen(url).headers.get('X-GallerySplat-QA') == 'synthetic-only'
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path='/usr/bin/google-chrome', headless=True)
    page = browser.new_page(viewport={'width': 1440, 'height': 1000})
    errors = []
    page.on('pageerror', lambda e: errors.append(str(e)))
    page.goto(url)
    expect(page.locator('.memory')).to_have_count(4)
    # Cancelling (including Escape) must preserve the video and all four items.
    page.locator('.memory').filter(has=page.locator('.badge')).locator('button.view-memory').click()
    expect(page.locator('#viewer video')).to_have_count(1)
    page.locator('#viewerDelete').click()
    expect(page.locator('#deleteConfirm')).to_be_visible()
    expect(page.locator('#cancelDelete')).to_be_focused()
    expect(page.locator('#deleteExplanation')).to_contain_text('permanently deletes them from disk')
    page.keyboard.press('Escape')
    expect(page.locator('#deleteConfirm')).not_to_be_visible()
    expect(page.locator('#viewer')).to_be_visible()
    expect(page.locator('.memory')).to_have_count(4)
    page.locator('#viewerDelete').click()
    page.screenshot(path=str(output / 'viewer-delete-confirmation.png'))
    page.locator('#confirmDelete').click()
    expect(page.locator('#deleteConfirm')).not_to_be_visible()
    expect(page.locator('#viewer')).not_to_be_visible()
    expect(page.locator('#viewer video')).to_have_count(0)
    expect(page.locator('.memory')).to_have_count(3)
    expect(page.locator('#total')).to_have_text('3')
    page.reload()
    expect(page.locator('.memory')).to_have_count(3)
    page.locator('#selectPage').click()
    page.locator('#deleteSelected').click()
    expect(page.locator('#deleteSummary')).to_have_text('Delete 3 selected memories?')
    page.locator('#cancelDelete').click()
    expect(page.locator('.memory')).to_have_count(3)
    # Bulk confirmation remains readable with a narrow window and enlarged text.
    page.set_viewport_size({'width': 700, 'height': 950})
    page.locator('#deleteSelected').click()
    page.locator('#deleteConfirm').evaluate('(e)=>e.style.fontSize="22px"')
    assert page.locator('#deleteConfirm').evaluate('(e)=>e.scrollWidth<=e.clientWidth')
    page.screenshot(path=str(output / 'bulk-delete-confirmation.png'))
    page.locator('#confirmDelete').click()
    expect(page.locator('.memory')).to_have_count(0)
    expect(page.locator('#total')).to_have_text('0')
    expect(page.locator('#deleteSelected')).to_be_hidden()
    expect(page.locator('#selection')).to_be_hidden()
    page.reload()
    expect(page.locator('.memory')).to_have_count(0)
    expect(page.locator('#total')).to_have_text('0')
    assert not errors, errors
    (output / 'results.json').write_text(json.dumps({'result': 'PASS', 'cases': [
        'viewer video deletion', 'cancel and Escape preserve files', 'focus on Cancel',
        'video player released', 'bulk confirmation count', 'bulk cancellation',
        'bulk deletion persists after reopen', 'empty library and cleared selection',
        'narrow enlarged-text confirmation'], 'consoleErrors': errors}, indent=2))
    browser.close()
print('Deletion UI journeys PASS')
