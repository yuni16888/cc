"""Exercise the shipped Chinese Windows panel. Only the local API is mocked."""
import shutil
from pathlib import Path

from playwright.sync_api import sync_playwright

SOURCE = Path(__file__).resolve().parents[1] / 'cmd/a8'
ORIGIN = 'http://127.0.0.1:51433'
PROJECT = r'D:\项目\示例应用'
PROTOCOLS = {
    'dsh': ['chat'],
    'codex': ['responses'],
    'claudecode': ['messages'],
    'opencode': ['chat', 'messages'],
}
state = dict(profiles=[dict(ID='original', Agent='codex', Label='原有配置', Dir=PROJECT,
                            Auth='custom', Base='https://previous.invalid', Model='previous')],
             versions=dict.fromkeys(PROTOCOLS, True), selected='original', user='123456789',
             logs=[], running=True, ready=True, local={})
calls, errors = [], []


def handle(route):
    r = route.request
    if r.url == ORIGIN + '/api':
        x = r.post_data_json
        action, p = x['Action'], x['P']
        calls.append(x)
        if action == 'save':
            new_id = str(len(state['profiles']))
            state['profiles'].append(dict(p, ID=new_id, Key=''))
            state.update(selected=new_id)
        elif action not in ('bridges', 'otherCommands', 'version', 'state', 'login', 'authStatus', 'models'):
            errors.append('Unexpected API action: ' + action)
        obj = dict(state=state, bridges=dict(bundled=state.get('bundles',{})), otherCommands=dict(commands=dict(gemini=True)), models=dict(models=['alpha', 'beta']))
        route.fulfill(json=obj.get(action, dict(message='模拟检测完成')))
    elif r.url == ORIGIN + '/channels.js':
        route.fulfill(content_type='application/javascript',
                      body=(SOURCE / 'channels.js').read_text('utf-8'))
    elif r.url == ORIGIN + '/':
        route.fulfill(content_type='text/html', body=(SOURCE / 'index.html').read_text('utf-8'))
    else:
        errors.append('Unexpected network request: ' + r.url)
        route.abort()


def run(page):
    def click(action):
        page.locator(f'[data-act="{action}"]').click()
        page.wait_for_function('!busy')
        assert not errors, errors
        assert page.evaluate('document.body.scrollWidth <= innerWidth'), action

    def cleared():
        for field in ('Key', 'Model', 'Models'):
            assert not page.input_value('#' + field), (agent, field)
        assert not page.locator('#catalog option').count()
        assert not page.inner_text('#authResult')

    page.set_default_timeout(6000)
    page.on('pageerror', lambda err: errors.append(str(err)))
    page.route('**/*', handle)
    page.on('dialog', lambda dialog: dialog.accept())
    page.goto(ORIGIN + '/#test')
    page.wait_for_selector('[data-act=edit]')
    state.update(desktopApps=dict.fromkeys(PROTOCOLS, 'installed'),
                 installVersions=dict.fromkeys(PROTOCOLS, '1.2.3'))
    state['versions'] = dict.fromkeys(PROTOCOLS, False)
    click('refresh')
    click('go2')
    assert 'ChatGPT' in page.inner_text('#view')
    page.locator('summary').filter(has_text='其他上游命令').click()
    assert '找到同名命令' in page.inner_text('#view')
    click('new')
    for k in PROTOCOLS:
        page.select_option('#Agent', k)
        assert '已检测到' in page.inner_text('#foundApps')
        assert '未找到程序' in page.inner_text('#foundApps')
        assert '1.2.3' in page.inner_text('[data-act=install]')
        click('version')
    assert all(x['Action'] in ('state','otherCommands','bridges') for x in calls), calls
    page.select_option('#Agent','codex')
    state['bundles'] = dict(codex=True)
    click('refresh')
    assert page.is_checked('#UseDesktop') and page.is_hidden('[data-act=install]')
    click('next')
    assert calls[-1]['Action']=='version' and calls[-1]['P']['UseDesktop']
    assert page.is_disabled('#Auth') and page.input_value('#Auth')=='existing'
    click('prev')
    state['versions']['codex'] = True
    click('refresh')
    assert page.is_checked('#UseDesktop')
    page.uncheck('#UseDesktop')
    state['versions']['codex'] = False
    click('refresh')
    assert not page.is_checked('#UseDesktop')
    state['bundles'] = {}
    state['desktopApps']['codex'] = 'unknown'
    state['versions'] = dict.fromkeys(PROTOCOLS, True)
    click('version')
    assert '无法确认' in page.inner_text('#foundApps')
    assert '已找到程序' in page.inner_text('#foundApps')
    assert page.is_hidden('[data-act=install]')
    assert calls[-1]['Action'] == 'state'
    click('version')
    assert calls[-1]['Action'] == 'version'
    state['desktopApps']['codex'] = 'missing'
    click('refresh')
    assert '未检测到' in page.inner_text('#foundApps')
    for index, (agent, choices) in enumerate(PROTOCOLS.items()):
        page.set_viewport_size(dict(width=(1120, 700, 375, 1120)[index], height=800))
        click('go2')
        # The first save creates a DS profile. Reuse it for the reverse DS → GPT flow.
        button = 'addAgent1' if agent == 'codex' else 'addAgent0'
        assert page.inner_text(f'[data-act={button}]') == '同目录添加助手'
        click(button)
        assert page.input_value('#Dir') == PROJECT
        assert not page.input_value('#Label') and not page.input_value('#Base')
        assert page.input_value('#Auth') == 'existing'
        assert page.input_value('#Agent') == ('codex' if agent == 'codex' else 'dsh')
        cleared()
        page.select_option('#Agent', agent)
        label = '项目助手 ' + agent
        page.fill('#Label', label)
        click('next')
        assert not page.is_visible('#Base') and not page.is_visible('#Key')
        assert page.is_visible('[data-act=login]') == (agent != 'dsh')
        if agent == 'dsh':
            assert page.inner_text('[data-act=authStatus]') == '检查环境变量'
        else:
            click('login')
        click('authStatus')
        assert page.inner_text('#authResult') == '模拟检测完成'
        enabled = page.locator('#Protocol option:enabled').evaluate_all('os=>os.map(o=>o.value)')
        assert enabled == choices, (agent, enabled)
        page.select_option('#Auth', 'official')
        cleared()
        for protocol in choices:
            page.select_option('#Protocol', protocol)
            cleared()
            expected = ('https://api.deepseek.com' if agent == 'dsh' else
                        'https://api.anthropic.com/v1' if protocol == 'messages' else
                        'https://api.openai.com/v1')
            assert page.input_value('#Base') == expected and page.is_disabled('#Base')
            assert page.is_visible('#Models') == (agent != 'dsh')
            page.fill('#Key', 'discard-on-switch')
            click('models')
            assert page.input_value('#Model') == 'alpha'
        page.select_option('#Auth', 'custom')
        cleared()
        assert not page.input_value('#Base') and page.is_enabled('#Base')
        page.fill('#Base', 'https://relay.invalid/v1')
        page.fill('#Key', 'discard-on-agent-change')
        click('models')
        click('prev')
        page.select_option('#Agent', 'dsh' if agent == 'codex' else 'codex')
        cleared()
        assert not page.input_value('#Base')
        page.select_option('#Agent', agent)
        click('next')
        page.select_option('#Protocol', choices[-1])
        auth = dict(dsh='official', codex='existing').get(agent, 'custom')
        page.select_option('#Auth', auth)
        if auth == 'custom':
            page.fill('#Base', 'https://relay.invalid/v1')
        if auth != 'existing':
            page.fill('#Key', 'mock-' + agent)
            click('models')
        click('next')
        assert state['user'] in page.inner_text('#user')
        click('next')
        assert page.input_value('#Dir') == PROJECT and not page.is_checked('#confirm')
        click('next')
        assert len(state['profiles']) == index + 1, 'saved without local confirmation'
        page.check('#confirm')
        click('next')
        saved = [x for x in calls if x['Action'] == 'save']
        assert len(saved) == index + 1
        req = saved[-1]
        assert req['User'] == state['user'] and not req['Token']
        p = req['P']
        assert (p['ID'], p['Label'], p['Agent'], p['Dir']) == ('', label, agent, PROJECT)
        assert (p['Auth'], p['Protocol']) == (auth, choices[-1])
        assert p['Key'] == ('' if auth == 'existing' else 'mock-' + agent)
        assert p['Base'] == dict(existing='', official='https://api.deepseek.com',
                                 custom='https://relay.invalid/v1')[auth]
        assert label in page.inner_text('#view') and not page.input_value('#Key')
        print(agent, choices, auth, '同目录添加、认证切换、清除密钥、确认保存通过')
    assert {x['P']['Agent'] for x in calls if x['Action'] == 'login'} == set(PROTOCOLS) - {'dsh'}
    assert all('Key' not in x['P'] for x in calls if x['Action'] not in ('models', 'save'))
    state['bundles']=dict(codex=True)
    click('go2')
    click('refresh')
    click('new')
    assert page.is_checked('#UseDesktop')
    click('next')
    click('next')
    assert calls[-1]['Action']=='authStatus' and calls[-1]['P']['UseDesktop']
    click('next')
    page.fill('#Dir', PROJECT)
    page.check('#confirm')
    click('next')
    saved=[x for x in calls if x['Action']=='save'][-1]['P']
    assert saved['UseDesktop'] and saved['Auth']=='existing' and saved['Label']
    click('edit')
    assert page.is_checked('#UseDesktop')
    assert not errors, errors


if __name__ == '__main__':
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=shutil.which('chromium'), headless=True)
        try:
            run(browser.new_page())
        finally:
            browser.close()
