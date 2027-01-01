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
             logs=[], running=True, ready=True, local={}, bundles={}, evidence={}, localAgents={})
calls, errors = [], []


def handle(route):
    r = route.request
    if r.url == ORIGIN + '/api':
        x = r.post_data_json
        action, p = x['Action'], x.get('P', {})
        calls.append(x)
        if action == 'save':
            new_id = str(len(state['profiles']))
            state['profiles'].append(dict(p, ID=new_id, Key=''))
            state.update(selected=new_id)
        elif action not in ('bridges', 'dshFolder', 'channels', 'otherCommands', 'sessions', 'version', 'state', 'login', 'authStatus', 'models'):
            errors.append('Unexpected API action: ' + action)
        obj = dict(state=state,
                   dshFolder=dict(dsh=state.get('picked')),
                   bridges=dict(dsh=state.get('dsh'), bundled=state['bundles'], evidence=state['evidence'],
                                localAgents=state['localAgents']),
                   channels=dict(channels=[], platforms=['telegram', 'feishu']),
                   otherCommands=dict(commands=dict(gemini=True)),
                   models=dict(models=['alpha', 'beta']))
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

    def advanced():
        assert not page.locator('#advanced').evaluate('el => el.open')
        assert page.is_hidden('#Auth') and page.is_hidden('#Label')
        page.locator('#advanced > summary').click()
        assert page.is_visible('#Label')

    def last(action):
        return next(x for x in reversed(calls) if x['Action'] == action)

    def automatic_only(start, allowed=()):
        unexpected = [x['Action'] for x in calls[start:]
                      if x['Action'] not in ('state', 'bridges', *allowed)]
        assert not unexpected, unexpected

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
    click('go6')
    assert '普通 ChatGPT' in page.inner_text('#view') and '暂时无法读取会话' in page.inner_text('#view')
    state.update(desktopApps=dict.fromkeys(PROTOCOLS, 'installed'),
                 installVersions=dict.fromkeys(PROTOCOLS, '1.2.3'))
    state['versions'] = dict.fromkeys(PROTOCOLS, False)
    click('refresh')
    click('go2')
    assert 'ChatGPT' in page.inner_text('#view')
    page.locator('summary').filter(has_text='其他上游命令').click()
    assert '找到同名命令' in page.inner_text('#view')
    click('new')
    assert page.locator('#steps button').count() == 3
    assert page.is_disabled('[data-act=step2]') and page.is_disabled('[data-act=step3]')
    advanced()
    for k in PROTOCOLS:
        page.select_option('#Agent', k)
        assert page.is_visible('#codexScope') == (k == 'codex')
        if k == 'codex':
            assert '无法读取或续聊普通 ChatGPT' in page.inner_text('#codexScope')
        assert '需要连接组件' in page.inner_text('#quickStatus')
        assert '已检测到' in page.inner_text('#foundApps')
        assert '未找到程序' in page.inner_text('#foundApps')
        assert '1.2.3' in page.inner_text('[data-act=install]')
        click('version')
    assert all(x['Action'] in ('state','otherCommands','bridges','sessions') for x in calls), calls
    page.select_option('#Agent','codex')
    state['bundles'] = dict(codex=True)
    click('refresh')
    assert page.is_checked('#UseDesktop') and page.is_hidden('[data-act=install]')
    assert page.is_visible('#handoff') and page.is_checked('#handoff')
    assert page.is_disabled('#Auth') and page.input_value('#Auth') == 'existing'
    assert '发现桌面内置组件' in page.inner_text('#quickStatus')
    start = len(calls)
    click('next')
    assert page.is_visible('#pairForm') and last('version')['P']['UseDesktop']
    automatic_only(start, ('version',))
    click('prev')
    state['versions']['codex'] = True
    click('refresh')
    assert not page.is_checked('#UseDesktop'), 'both available: prefer local CLI'
    page.check('#UseDesktop')
    click('refresh')
    assert page.is_checked('#UseDesktop'), 'manual desktop selection was lost'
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
    before = len([x for x in calls if x['Action'] == 'version'])
    click('version')
    assert len([x for x in calls if x['Action'] == 'version']) == before + 1
    state['desktopApps']['codex'] = 'missing'
    click('refresh')
    assert '未检测到' in page.inner_text('#foundApps')
    # A custom npm location may be available only to native-first profiles.
    state['managedVersions'] = dict(state['versions'], codex=False)
    click('refresh')
    page.select_option('#Auth', 'custom')
    assert page.is_visible('[data-act=install]') and '需要连接组件' in page.inner_text('#quickStatus')
    page.select_option('#Auth', 'existing')
    assert page.is_hidden('[data-act=install]') and '已找到本机助手' in page.inner_text('#quickStatus')
    del state['managedVersions']
    # Another available assistant with native configuration outranks a bare CLI.
    state['evidence'] = {'claudecode': '发现用户配置文件，未验证'}
    click('refresh')
    click('go2')
    click('new')
    assert page.input_value('#Agent') == 'claudecode'
    assert state['evidence']['claudecode'] in page.inner_text('#quickStatus')
    assert page.is_hidden('#Auth') and page.is_hidden('[data-act=login]')
    start = len(calls)
    click('next')
    assert page.is_visible('#pairForm') and page.is_hidden('#Dir')
    click('next')
    assert page.is_visible('#Dir') and '沿用本机配置' in page.inner_text('#summary')
    click('prev')
    assert page.is_visible('#Token')
    click('prev')
    assert page.is_visible('#Agent') and page.is_hidden('#Auth')
    automatic_only(start)
    print('检测配置、默认折叠、三步向导和跳过登录检测通过')
    state['evidence'] = {}
    click('refresh')
    for index, (agent, choices) in enumerate(PROTOCOLS.items()):
        page.set_viewport_size(dict(width=(1120, 700, 375, 1120)[index], height=800))
        click('go2')
        # The first save creates a DS profile. Reuse it for the reverse DS → GPT flow.
        button = 'addAgent1' if agent == 'codex' else 'addAgent0'
        assert page.inner_text(f'[data-act={button}]') == '同目录添加助手'
        click(button)
        advanced()
        assert page.input_value('#Dir') == PROJECT
        assert not page.input_value('#Label') and not page.input_value('#Base')
        assert page.input_value('#Auth') == 'existing'
        assert page.input_value('#Agent') == ('codex' if agent == 'codex' else 'dsh')
        cleared()
        page.select_option('#Agent', agent)
        label = '项目助手 ' + agent
        page.fill('#Label', label)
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
        page.select_option('#Agent', 'dsh' if agent == 'codex' else 'codex')
        cleared()
        assert not page.input_value('#Base')
        page.select_option('#Agent', agent)
        assert page.input_value('#Label') == label, 'manual name cleared after switching agents'
        auth = dict(dsh='official', codex='existing').get(agent, 'custom')
        page.select_option('#Auth', auth)
        if auth != 'existing':
            page.select_option('#Protocol', choices[-1])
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
        assert p['NativeFirst'] == (auth == 'existing') and not p['UseDesktop']
        assert p['Key'] == ('' if auth == 'existing' else 'mock-' + agent)
        assert p['Base'] == dict(existing='', official='https://api.deepseek.com',
                                 custom='https://relay.invalid/v1')[auth]
        assert label in page.inner_text('#view') and not page.input_value('#Key')
        print(agent, choices, auth, '同目录添加、认证切换、清除密钥、确认保存通过')
    assert {x['P']['Agent'] for x in calls if x['Action'] == 'login'} == set(PROTOCOLS) - {'dsh'}
    assert all('Key' not in x['P'] for x in calls if x['Action'] not in ('models', 'save'))
    state['bundles'] = dict(codex=True)
    state['versions']['codex'] = False
    state['evidence'] = {'codex': '发现凭据文件，未验证'}
    state['localAgents'] = {'gemini': 'Gemini CLI'}
    click('go2')
    click('refresh')
    click('new')
    assert page.input_value('#Agent') == 'codex'
    assert page.is_checked('#UseDesktop') and page.is_hidden('#Auth')
    start = len(calls)
    click('next')
    assert last('version')['P']['UseDesktop']
    assert page.is_visible('#pairForm')
    automatic_only(start, ('version',))
    click('next')
    page.fill('#Dir', PROJECT)
    page.check('#confirm')
    click('next')
    saved = last('save')['P']
    assert saved['UseDesktop'] and saved['Auth'] == 'existing' and saved['Label']
    assert saved['NativeFirst']
    click('edit')
    assert page.is_checked('#UseDesktop')
    print('桌面内置组件、自动命名和保存后编辑通过')

    # Extra local-only adapters can be used without configuring Telegram.
    state['user'] = ''
    click('go2')
    click('refresh')
    click('new')
    assert page.locator('#Agent option[value=gemini]').count() == 1
    page.select_option('#Agent', 'gemini')
    assert '已找到本机助手' in page.inner_text('#quickStatus')
    advanced()
    assert page.is_hidden('#authSettings') and page.is_hidden('#UseDesktop')
    assert page.is_hidden('[data-act=install]') and page.is_hidden('[data-act=version]')
    start = len(calls)
    click('next')
    assert page.is_visible('#pairForm')
    click('next')
    assert page.is_hidden('#Dir') and '配对码' in page.inner_text('#notice')
    page.check('#TelegramOff')
    assert page.is_hidden('#pairForm')
    click('next')
    assert 'Telegram 已停用' in page.inner_text('#summary')
    page.fill('#Dir', PROJECT)
    page.check('#confirm')
    click('next')
    automatic_only(start, ('save', 'channels'))
    req = last('save')
    saved = req['P']
    assert saved['Agent'] == 'gemini' and saved['Auth'] == 'existing'
    assert saved['NativeFirst'] and saved['TelegramOff'] and not saved['UseDesktop']
    assert not req['User'] and not req['Token'] and not saved['Key']
    assert page.inner_text('#title') == '聊天平台' and '飞书' in page.inner_text('#view')
    assert not errors, errors
    print('Gemini 本机助手、未配对拦截、关闭 Telegram、进入聊天平台通过')

    state.update(user='123456789', dsh=dict(path=r'D:\测试\DeepSeek Harness.exe', source='Windows 安装记录',
                 issue='Windows 未能验证程序签名，未启用内置组件。'))
    state['versions']['dsh'] = False
    state['bundles'] = {}
    click('refresh')
    click('go2')
    click('new')
    page.select_option('#Agent', 'dsh')
    assert '电脑会话' in page.inner_text('#dshScope')
    click('dshScan')
    assert '程序签名' in page.inner_text('#dshPath')
    assert not page.is_checked('#UseDesktop')
    click('dshFolder')
    assert not page.is_checked('#UseDesktop')
    state['picked']=dict(path=r'D:\开发工具\DS\DeepSeek Harness.exe',source='手动选择',ticket='mock-ticket')
    click('dshFolder')
    assert page.is_checked('#UseDesktop') and '开发工具' in page.inner_text('#dshPath')
    advanced()
    click('version')
    assert last('version')['DSHTicket']=='mock-ticket'
    assert page.is_checked('#dshHandoff') and page.is_visible('#dshHandoff')
    page.uncheck('#dshHandoff')
    click('next')
    click('next')
    page.fill('#Dir',PROJECT)
    page.check('#confirm')
    click('next')
    req=last('save')
    assert req['DSHTicket']=='mock-ticket' and req['P']['UseDesktop'] and 'DSHDesktopPath' not in req['P']
    assert req['P']['KeepDSHOpen']
    assert not errors, errors
    print('DS 异常原因、取消选择、自选安装目录、版本校验与保存通过')


if __name__ == '__main__':
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=shutil.which('chromium'), headless=True)
        try:
            run(browser.new_page())
        finally:
            browser.close()
