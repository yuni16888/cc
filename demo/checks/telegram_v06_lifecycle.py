from playwright.sync_api import sync_playwright
import os
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox','--disable-dev-shm-usage'])
 page=b.new_page(viewport={'width':390,'height':844},has_touch=True,is_mobile=True)
 errors=[]
 page.on('pageerror',lambda exc:errors.append(str(exc)))
 page.set_default_timeout(2500)
 page.clock.install()
 page.goto(os.getenv("A8_PREVIEW_URL", "http://127.0.0.1:3000/v06/"))
 def click(name):
  page.get_by_role('button',name=name,exact=True).last.tap()
 def level(x):assert page.evaluate('access')==x
 def choose(mode,scope,local=False):
  click('🔐 权限');click(mode)
  if local:click('模拟在电脑上允许')
  click(scope);click('确认启用')
 def run(): page.locator('#example').tap()
 def finish():page.clock.run_for(14500);assert page.evaluate("task.status==='已完成'")
 level(0)
 click('协作方式');click('请求并行')
 choose('项目自动','仅下个任务');level(1);click('试跑示例');page.clock.run_for(1900)
 click('查看分工');assert '测试助手' in page.locator('#chat').inner_text()
 finish();level(0);print('project auto expiry verified',flush=True)
 choose('完全访问','当前会话',True);level(2);run();finish();level(2)
 run();finish();level(2)
 click('💬 新建');level(0);print('session expiry verified',flush=True)
 choose('完全访问','仅下个任务');run();page.clock.run_for(2000)
 click('停止任务');level(0)
 click('🔐 权限');click('按需审批');run();page.clock.run_for(6000)
 click('查看详情');click('允许本次');finish();level(0)
 click('••• 更多');click('协作方式');click('单助手');run();page.clock.run_for(5000);assert not page.evaluate('task.team');click('拒绝');level(0)
 assert not errors,errors
 print('stop, full, approval, single, decline verified',flush=True)
