const assert = require('node:assert/strict');
const {spawn} = require('node:child_process');
const {once} = require('node:events');
const {chromium} = require('playwright-core');
const axe = require('axe-core');

async function audit() {
  const env = Object.fromEntries(Object.entries(process.env).filter(([key])=>!key.startsWith('KVGATE_')));
  const server = spawn(process.argv[2], ['web','--port','0'], {env, windowsHide:true});
  let browser;
  try {
    const [line] = await Promise.race([once(server.stdout,'data'), once(server,'exit').then(()=>{throw Error('demo exited')})]);
    const url = line.toString().match(/http:\/\/127\.0\.0\.1:\d+\//)[0];
    browser = await chromium.launch();
    let count = 0;
    for (const theme of ['light','dark']) {
      const page = await browser.newPage({colorScheme:theme, reducedMotion:'reduce', viewport:{width:1440,height:980}});
      await page.route('**/*', route=>route.request().url().startsWith(url) ? route.continue() : route.abort());
      await page.goto(url);
      await page.waitForFunction(()=>document.querySelector('#total').textContent==='33.46');
      await page.evaluate(axe.source);
      for (const view of ['plan','compare','calibration','simulator','optimize','devices','explorer','overview','saved','history','settings','mobile']) {
        if (view==='mobile') {
          await page.locator('#plan').click();
          await page.setViewportSize({width:390,height:844});
          const key = k => page.keyboard.press(k);
          const focused = async id => assert.equal(await page.evaluate(()=>document.activeElement.id),id);
          await page.locator('#menu').focus();
          await key('Enter');
          await focused('plan');
          await key('ArrowDown');
          await focused('compare');
          await key('End');
          await focused('help');
          await key('Tab');
          await focused('plan');
          await key('Shift+Tab');
          await focused('help');
          await key('Escape');
          await focused('menu');
          await key('Enter');
          await key('ArrowDown');
          await key('Enter');
          await focused('title');
          assert.equal(await page.locator('#compare').getAttribute('aria-current'),'page');
          await page.locator('#menu').click();
          await page.locator('#plan').click();
        } else if(view!=='plan') {
          await page.locator('#'+view).focus();
          await page.keyboard.press('Enter');
        }
        await page.evaluate(()=>document.fonts.ready);
        const issues = await page.evaluate(async()=>{
          const result = await window.axe.run({runOnly:{type:'tag',values:['wcag2a','wcag2aa','wcag21a','wcag21aa']}});
          return result.violations.map(v=>[v.id,v.nodes.length,v.nodes.slice(0,4).map(n=>n.target.join(' '))]);
        });
        if (issues.length) console.log(theme,view,JSON.stringify(issues));
        count += issues.length;
      }
      await page.emulateMedia({forcedColors:'active'});
      await page.locator('#model').focus();
      assert.ok(await page.locator('.modelChoice label').evaluate(el=>getComputedStyle(el).outlineStyle!=='none'));
      const slider=page.locator('input[type=range]:visible').first();
      assert.equal(await slider.evaluate(el=>getComputedStyle(el).appearance),'auto');
      await slider.press('ArrowRight');
      await page.waitForFunction(()=>document.querySelector('#total').textContent==='34.46');
      await page.close();
    }
    assert.equal(count,0,'WCAG A/AA violations in browser checks');
    console.log('Accessibility checks passed in both themes');
  } finally {
    server.kill();
    await browser?.close();
  }
}
audit().catch(err=>{console.error(err); process.exitCode=1});
