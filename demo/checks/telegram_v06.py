"""Smoke-test the v0.6 interactive phone prototype. No artifacts or external login."""
import os
import re
import sys
from playwright.sync_api import sync_playwright, expect

URL = os.getenv("A8_PREVIEW_URL", "http://127.0.0.1:3000/v06/")
SIZES = [(320, 640), (375, 812), (390, 844), (430, 932)]
KEYS = ("新建", "会话", "模型", "权限", "任务", "更多")


def verify_viewport(browser, width, height):
    context = browser.new_context(viewport={"width": width, "height": height},
                                  is_mobile=True, has_touch=True, locale="zh-CN")
    page = context.new_page()
    page.set_default_timeout(3500)
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.clock.install()
    chat = page.locator("#chat")
    keyboard = page.locator("#keyboard button")
    newest = chat.locator(":scope > :last-child")

    def layout():
        page.wait_for_timeout(15)
        problems = page.evaluate("""() => {
            const bad=[];
            if(document.body.scrollWidth>innerWidth||document.documentElement.scrollWidth>innerWidth)bad.push('page');
            for(const el of document.querySelectorAll('#chat,#keyboard,#keyboard button,#chat button')) {
                const r=el.getBoundingClientRect();
                if(!r.width||!r.height)continue;
                if(r.left<-.5||r.right>innerWidth+.5||el.scrollWidth>el.clientWidth+1)bad.push(el.textContent.slice(0,50));
                if(el.matches('#keyboard button')&&(r.top<0||r.bottom>innerHeight+.5))bad.push('offscreen '+el.textContent);
            }
            return bad;
        }""")
        assert not problems, (width, "clipping", problems)
        assert not errors, errors

    def key(name):
        button = keyboard.filter(has_text=name)
        expect(button).to_have_count(1)
        button.tap()
        layout()

    def inline(pattern):
        button = chat.get_by_role("button",name=re.compile(pattern)).last
        button.tap()
        layout()

    def reset():
        response = page.goto(URL,wait_until="domcontentloaded")
        assert response.ok and page.locator("#keyboard").count()==1, "v06 prototype not yet available"
        expect(keyboard).to_have_count(6)
        for name in KEYS:
            expect(keyboard.filter(has_text=name)).to_have_count(1)
        expect(page.locator("#example")).to_be_visible()
        layout()

    try:
        reset()
        for k,pattern in (("新建","新建|新聊天"),("会话","会话"),("模型","模型"),("任务","任务"),("更多","历史|助手|项目|设置")):
            before = chat.inner_text()
            key(k)
            assert before != chat.inner_text(), (k,"no action")
            expect(newest).to_contain_text(re.compile(pattern))
        print(width,"six keys and more menu OK",flush=True)
        for label in ("历史记录","项目管理","切换助手","协作方式","用量统计","显示设置"):
            expect(newest.get_by_role("button",name=label,exact=True)).to_be_visible()
        reset()
        expect(newest).to_contain_text(re.compile(r"权限\s*按需审批"))
        for mode,scope in (("项目自动","仅下个任务"),("完全访问","当前会话")):
            key("权限")
            expect(newest).to_contain_text("执行权限 · 按需审批")
            inline(mode)
            if mode=="完全访问":
                expect(page.locator("#pc")).to_be_visible()
                page.locator("#cancelpc").tap()
                expect(newest).to_contain_text("执行权限 · 按需审批")
                inline(mode)
                page.locator("#local").tap()
            expect(newest).to_contain_text(mode+" · 选择有效期")
            inline("^"+scope+"$")
            expect(newest).to_contain_text("确认启用"+mode)
            inline("取消")
            expect(newest).to_contain_text("执行权限 · 按需审批")
            inline(mode)
            inline("^"+scope+"$")
            inline("确认启用")
            expect(newest).to_contain_text("已选择 · "+mode+" · "+scope)
            inline("恢复默认")
            expect(newest).to_contain_text("已恢复按需审批")
        print(width,"authorization confirmations OK",flush=True)
        reset()
        page.locator("#example").tap()
        page.clock.run_for(12000)
        layout()
        inline("^拒绝")
        page.clock.run_for(2500)
        expect(chat).to_contain_text(re.compile("保持原样|已拒绝|拒绝了"))
        layout()
        print(width,"default approval and rejection OK",flush=True)
    except Exception:
        if chat.count():
            print(width,"current messages:",chat.inner_text()[-1050:],flush=True)
        if errors: print("page errors:",errors)
        raise
    finally:
        context.close()


if __name__ == "__main__":
    with sync_playwright() as pw:
        browser=pw.chromium.launch(executable_path="/usr/bin/chromium",headless=True,args=["--no-sandbox","--disable-dev-shm-usage"])
        try:
            for w,h in SIZES:
                if len(sys.argv)>1 and str(w) not in sys.argv[1:]:
                    continue
                verify_viewport(browser,w,h)
        finally:
            browser.close()
