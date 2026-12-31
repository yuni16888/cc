"""Local UI exercise. Chromium and Playwright only. Does not run the Windows worker."""
from pathlib import Path
from playwright.sync_api import sync_playwright

source = Path(__file__).resolve().parents[1] / 'cmd/a8'
state = dict(profiles=[dict(ID='first', Agent='codex', Label='测试项目')],
             versions=dict(codex=True), user='1234567', logs=[], selected='first',
             local=dict(grantable=True))
history = []
errors = []


def handle(route):
    r = route.request
    if r.url.endswith('/api'):
        x = r.post_data_json
        a = x['Action']
        history.append(a)
        flags = state['local']
        if a == 'localSave':
            assert x['APIID'] == '123' and x['APIHash'] == 'a'*32
            flags.update(configured=True)
        elif a in ('grantFull', 'revokeFull'):
            assert x['ProfileID'] == 'first'
            flags.update(granted=a == 'grantFull')
        elif a == 'localInstall':
            flags.update(installed=True)
        elif a in ('localOn', 'localOff'):
            flags.update(enabled=a == 'localOn', active=a == 'localOn')
        elif a == 'localForget':
            flags.update(configured=False)
        if a != 'localSave':
            assert 'APIHash' not in x
        route.fulfill(json=state if a == 'state' else {})
    elif r.url.endswith('/channels.js'):
        route.fulfill(content_type='application/javascript', body=(source/'channels.js').read_text('utf-8'))
    else:
        route.fulfill(content_type='text/html', body=(source/'index.html').read_text('utf-8'))


with sync_playwright() as pw:
    import shutil
    browser = pw.chromium.launch(executable_path=shutil.which('chromium'), headless=True)
    page = browser.new_page(viewport=dict(width=375, height=800))
    page.set_default_timeout(8000)
    page.on('pageerror', lambda err: errors.append(str(err)))
    page.route('http://127.0.0.1:51433/**', handle)
    page.goto('http://127.0.0.1:51433/#localtest')
    page.on('dialog', lambda dialog: dialog.accept())

    def click(action):
        page.locator('[data-act='+action+']').click()
        page.wait_for_function('!busy')
        assert page.evaluate('document.body.scrollWidth <= window.innerWidth'), action

    page.wait_for_selector('[data-act=edit]')
    click('go1')
    assert not page.locator('[data-act=localOn]').count()
    click('localInstall')
    page.fill('#tgID', '123')
    page.fill('#tgHash', 'a'*32)
    click('localSave')
    assert page.input_value('#tgHash') == ''
    click('localOn')
    assert not page.locator('#tgHash').count()
    click('localOff')
    click('localForget')
    click('go10')
    click('grantFull')
    click('revokeFull')
    assert not errors, errors
    print('Simulated controls OK', history)
    browser.close()
