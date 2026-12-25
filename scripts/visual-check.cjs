// Run against the built-in demo, never a server with private inputs.
const assert = require('node:assert/strict');
const {chromium} = require('playwright-core');
const fs = require('node:fs');
const url = process.argv[2] || 'http://127.0.0.1:8787/';

async function verify(page) {
  const errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.setDefaultTimeout(8000);
  const el=id=>page.locator('#'+id);
  const press=k=>page.keyboard.press(k);
  const run=async id=>{
    await el(id).focus();
    await press('Enter');
  };
  const settle=()=>page.waitForFunction(()=>!document.querySelector('#export').disabled && !document.querySelector('.starting'));
  const shot=async name=>{
    if (!process.argv.includes('--capture')) return;
    await page.mouse.move(0,0);
    await page.evaluate(()=>document.activeElement.blur());
    await page.screenshot({path:name+'.png',animations:'disabled'});
  };
  const start=Date.now();
  await page.goto(url);
  await page.waitForFunction(()=>document.querySelector('#total').textContent==='33.46');
  console.log('Startup ms',Date.now()-start,'decoded bytes',await page.evaluate(()=>performance.getEntriesByType('resource').filter(x=>!x.name.includes('/api')).reduce((a,x)=>a+x.decodedBodySize,0)));
  assert.equal(await el('model').locator('option').count(),18);
  await shot('docs/planner');
  const edit=Date.now();
  await el('Concurrency').fill('17');
  await settle();
  assert.equal(await el('total').textContent(),'34.46');
  console.log('Edit ms',Date.now()-edit);
  await run('undo');
  await settle();
  assert.equal(await el('total').textContent(),'33.46');
  await page.locator('[value=dark]').click();
  await shot('docs/planner-dark');
  await el('graph').focus();
  await press('ArrowRight');
  await settle();
  assert.equal(await el('graph').getAttribute('aria-valuenow'),'17');
  await run('reset');
  await settle();
  await press('Control+k');
  await page.keyboard.type('Llama 3 8B');
  await press('Enter');
  await settle();
  await run('pin');
  await settle();
  await run('save');
  await page.keyboard.type('Before scaling');
  await press('Enter');
  await el('library').waitFor();
  await run('plan');
  await el('Concurrency').fill('80');
  await settle();
  await el('violations').waitFor();
  assert.match(await el('violations').ariaSnapshot(),/alert/);
  assert.match(await el('verdict').ariaSnapshot(),/Gate failed/);
  await shot('dist/failure');
  await run('compare');
  assert.equal(await page.locator('.snapshot').count(),3);
  await page.locator('#violations button').press('Enter');
  await settle();
  assert.equal(await el('Concurrency').inputValue(),'62');
  await shot('docs/compare');

  await run('export');
  const link=await el('link').inputValue();
  assert.ok(link.startsWith(url+'#plan='));
  assert.doesNotMatch(decodeURIComponent(link),/prompt|tokenizer|filename|password|\.json/i);
  const download=page.waitForEvent('download');
  await run('csv');
  assert.equal((await download).suggestedFilename(),'check.csv');
  await run('export');
  await page.evaluate(()=>{window.print=()=>{};});
  await run('print');
  assert.match(await el('paper').textContent(),/1024\^3 bytes/);
  await page.goto('about:blank');
  await page.goto(link);
  await page.waitForFunction(()=>document.querySelector('#total').textContent==='79.46');
  await run('reset');
  await settle();
  await run('overview');
  await page.locator('#matrix .miss').first().waitFor();
  await run('optimize');
  await page.locator('[data-choice]').first().press('Enter');
  await settle();
  assert.equal(await el('GPUCount').inputValue(),'2');
  await run('explorer');
  assert.match(await el('dimensions').innerText(),/32 query heads/);
  await run('settings');
  for (const pose of ['empty','error','loading','success']) {
    await el('pose').selectOption(pose);
    await page.waitForFunction(()=>document.querySelector('#sample').naturalWidth>0);
  }
  await run('plan');
  await el('file').setInputFiles('testdata/qwen2.5-7b.json');
  await page.waitForFunction(()=>document.querySelector('#model').value==='18');
  await settle();
  await run('export');
  assert.equal(await el('link').inputValue(),'');
  await press('Escape');
  // Dropped bytes are parsed as JSON, never as a local path.
  const data=await page.evaluateHandle(text=>{
    const d=new DataTransfer();
    d.items.add(new File([text],'config.json',{type:'application/json'}));
    return d;
  },fs.readFileSync('testdata/llama3-8b.json','utf8'));
  await page.dispatchEvent('#setup','drop',{dataTransfer:data});
  await page.waitForFunction(()=>document.querySelector('#total').textContent==='33.46');
  await run('reset');
  await settle();
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.evaluate(()=>{
    document.querySelector('#model').selectedOptions[0].textContent='Long model name '.repeat(14);
    document.querySelector('#perUnit').textContent='Gibibytes par requête';
  });
  for (const width of [1440,1024,768,720,390,320]) {
    await page.setViewportSize({width,height:930});
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
    if (width===390) await shot('dist/narrow');
  }
  // 1440 physical pixels at 200% browser zoom expose 720 CSS pixels.
  const zoomed=await page.context().browser().newPage({viewport:{width:720,height:490},deviceScaleFactor:2});
  await zoomed.goto(url);
  await zoomed.locator('#verdict').waitFor();
  assert.equal(await zoomed.evaluate(()=>document.documentElement.scrollWidth),720);
  await zoomed.close();
  await page.setViewportSize({width:390,height:930});
  await page.locator('#menu').tap();
  await page.locator('#overview').tap();
  await page.locator('#matrix .miss').first().waitFor();
  await page.locator('#matrix .miss').first().tap();
  await el('violations').waitFor();
  await page.setViewportSize({width:1440,height:980});
  let resume;
  const blocked=new Promise(resolve=>{resume=resolve;});
  await page.route('**/api/analyze',async route=>{await blocked;await route.continue();},{times:1});
  await run('reset');
  await el('activity').waitFor();
  assert.match(await el('activity').ariaSnapshot(),/Updating estimates/);
  await shot('dist/loading');
  resume();
  await settle();
  assert.equal(await el('activity').isVisible(),false);
  assert.deepEqual(errors,[]);
  console.log('Browser checks passed');
}

(async()=>{
  const browser=await chromium.launch();
  try {
    fs.mkdirSync('dist',{recursive:true});
    await verify(await browser.newPage({viewport:{width:1440,height:980},colorScheme:'light',hasTouch:true}));
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
