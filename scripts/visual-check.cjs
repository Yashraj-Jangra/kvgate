// Run against the built-in demo, never a server with private inputs.
const assert = require('node:assert/strict');
const browserType = require('playwright-core')[process.env.ENGINE || 'chromium'];
const fs = require('node:fs');
const url = process.argv[2] || 'http://127.0.0.1:8787/';

async function verify(page) {
  const errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  page.setDefaultTimeout(8000);
  const el=id=>page.locator('#'+id);
  const resize=async size=>{
    await page.setViewportSize(size);
    // Let media-query listeners finish moving the toolbar before measuring it.
    await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))));
  };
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
  assert.deepEqual(await page.evaluate(()=>performance.getEntriesByType('resource')
    .filter(r=>/\/team\.(js|css)$/.test(r.name)).map(r=>r.name)),[]);
  await shot('docs/planner');
  await run('help');
  await el('guide').waitFor();
  await resize({width:320,height:568});
  await page.waitForFunction(()=>document.querySelector('.memoryGuide img').naturalWidth===480);
  assert.ok(await el('guide').evaluate(e=>e.scrollWidth<=e.clientWidth));
  await press('Escape');
  for (const [width,height] of [[320,568],[390,844],[568,320],[760,900],[761,900],[820,1024],[1024,768],[1151,768],[1440,900],[1920,1080]]) {
    await resize({width,height});
    const metrics=await page.evaluate(()=>{
      const box=id=>document.getElementById(id).getBoundingClientRect();
      return {width:document.documentElement.scrollWidth,model:box('model').width,
        gpu:box('GPU').bottom,requests:box('Concurrency').bottom,peak:box('total').top};
    });
    assert.equal(metrics.width,width);
    assert.ok(metrics.peak<height && metrics.model>=220,JSON.stringify(metrics));
    if(width===320) assert.ok(metrics.gpu<=height,'GPU must be visible without scrolling');
    if(width===390) {
      assert.ok(metrics.requests<=height,'Workload control below fold');
      await shot('docs/planner-mobile');
    }
    if(width>=650) assert.ok(metrics.model>=320,JSON.stringify(metrics));
    if(process.env.BOUNDS) console.log(width,metrics);
  }
  await resize({width:1440,height:980});
  await run('collapse');
  assert.equal(await el('rail').isVisible(),false);
  await run('collapse');
  await resize({width:390,height:844});
  await el('MaxModelLen').evaluate(e=>e.scrollIntoView({block:'start'}));
  await el('summaryLink').waitFor();
  // Scroll-into-view on a sticky element can scroll it back to its static
  // position in Firefox. Tap its visible hit target as a touch user would.
  const linkBox=await el('summaryLink').boundingBox();
  await page.touchscreen.tap(linkBox.x+linkBox.width/2,linkBox.y+linkBox.height/2);
  await page.waitForFunction(()=>document.activeElement.id==='budget');
  assert.ok(await el('budget').evaluate(e=>e.getBoundingClientRect().top>=0));
  await page.locator('#quick summary').tap();
  await page.locator('[value=dark]').tap();
  await page.locator('#quick [value=light]').focus();
  await press('Escape');
  assert.ok(await page.locator('#quick summary').evaluate(e=>e===document.activeElement));
  await resize({width:1440,height:980});
  await page.locator('[value=light]').click();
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
  await el('Concurrency').fill('');
  await el('error').waitFor();
  assert.ok(await el('export').isDisabled());
  assert.match(await el('verdict').textContent(),/Out of date/);
  await el('Concurrency').fill('16');
  await settle();
  await page.locator('#advanced summary').click();
  await el('MaxVRAMPct').fill('30');
  await settle();
  assert.match(await el('violations').textContent(),/Plan constraints failed/);
  assert.equal(await el('total').textContent(),'33.46');
  await run('reset');
  await settle();
  await page.locator('#advanced summary').click();
  if (process.argv.includes('--capture')) {
    await resize({width:390,height:844});
    await el('Concurrency').fill('80');
    await settle();
    await page.evaluate(()=>window.scrollTo(0,0));
    await shot('docs/planner-overflow');
    await resize({width:1440,height:980});
    await run('reset');
    await settle();
  }
  await run('pin');
  await settle();
  await el('Concurrency').fill('80');
  await settle();
  await resize({width:390,height:844});
  assert.equal(await el('total').textContent(),'97.46');
  assert.equal(await el('Concurrency').inputValue(),'80');
  await run('restore');
  await settle();
  assert.equal(await el('total').textContent(),'33.46');
  assert.equal(await el('Concurrency').inputValue(),'16');
  await resize({width:1440,height:980});
  await run('save');
  await page.keyboard.type('Before scaling');
  await press('Enter');
  await el('library').waitFor();
  assert.equal(await el('setup').isVisible(),false);
  page.once('dialog',d=>d.dismiss());
  await page.locator('[data-remove]').first().click();
  assert.equal(await page.locator('.snapshot').count(),1);
  await run('plan');
  await el('Concurrency').fill('80');
  await settle();
  await el('violations').waitFor();
  assert.match(await el('violations').ariaSnapshot(),/alert/);
  assert.match(await el('verdict').ariaSnapshot(),/Gate failed/);
  assert.equal(await el('total').textContent(),'97.46');
  assert.match(await el('violations').textContent(),/17.46 GiB over total capacity/);
  assert.ok(await el('ring').evaluate(e=>e.classList.contains('over')));
  await shot('dist/failure');
  await run('compare');
  assert.equal(await page.locator('.snapshot').count(),3);
  await page.locator('#violations button').press('Enter');
  await settle();
  assert.equal(await el('Concurrency').inputValue(),'62');
  await shot('docs/compare');
  const sortCapacity=page.locator('[data-order="Capacity ascending"]');
  await sortCapacity.press('Enter');
  await page.locator('[data-order="Capacity descending"]').press('Enter');
  assert.ok(await page.locator('th[aria-sort=descending] button').evaluate(b=>b===document.activeElement));
  const capacities=await page.locator('.options tbody tr td:nth-child(3)').allInnerTexts();
  const budgets=capacities.map(x=>Number(x.replaceAll(',','')));
  assert.ok(budgets.every(Number.isFinite));
  assert.deepEqual(budgets,[...budgets].sort((a,b)=>b-a));
  await press('Enter');
  assert.equal(await page.locator('.options th[aria-sort]').count(),0);
  for(const id of ['precision','hardware']){
    await run(id);
    await resize({width:320,height:750});
    await page.locator('#options .order').selectOption('Peak ascending');
    assert.equal(await page.locator('#options .order').inputValue(),'Peak ascending');
    const options=page.locator('.options');
    assert.ok(await options.evaluate(e=>e.scrollWidth<=e.clientWidth));
    assert.match(await options.locator('tbody tr').first().innerText(),/Peak GiB/);
    await resize({width:1440,height:980});
  }

  await run('export');
  const link=await el('link').inputValue();
  assert.ok(link.startsWith(url+'#plan='));
  assert.doesNotMatch(decodeURIComponent(link),/prompt|tokenizer|filename|password|\.json/i);
  const archive=page.waitForEvent('download');
  await run('zip');
  const bundle=await archive;
  assert.equal(bundle.suggestedFilename(),'kvgate.zip');
  assert.equal(fs.readFileSync(await bundle.path()).subarray(0,2).toString(),'PK');
  await run('export');
  const download=page.waitForEvent('download');
  await run('csv');
  assert.equal((await download).suggestedFilename(),'check.csv');
  await run('export');
  await page.evaluate(()=>{window.print=()=>{};});
  await run('print');
  await page.emulateMedia({media:'print'});
  assert.ok(await el('paper').isVisible());
  assert.equal(await el('budget').isVisible(),false);
  assert.match(await el('paper').textContent(),/1024\^3 bytes/);
  assert.match(await el('paper').textContent(),/79\.46 \/ 80 GiB/);
  await page.emulateMedia({media:'screen'});
  await page.goto('about:blank');
  await page.goto(link);
  await page.waitForFunction(()=>document.querySelector('#total').textContent==='79.46');
  await run('reset');
  await settle();
  await run('calibration');
  await run('demoCalibration');
  await el('calReport').waitFor();
  assert.match(await el('calStats').innerText(),/3 \/ 4/);
  assert.match(await el('calMetrics').innerText(),/0\.25/);
  await el('pairStep').press('Home');
  await page.locator('button[aria-controls="pairStep"][value=next]').tap();
  assert.equal(await el('pairStep').inputValue(),'1');
  await el('pairStep').press('End');
  assert.match(await el('calPoint').innerText(),/Observed 39/);
  const profileDownload=page.waitForEvent('download');
  await run('saveCal');
  const profileFile=await (await profileDownload).path();
  const profile=JSON.parse(fs.readFileSync(profileFile,'utf8'));
  assert.equal(profile.training.mean_residual_gib,2);
  assert.equal(profile.training.coverage_pct,75);
  const invalidTime=JSON.parse(fs.readFileSync('examples/holdout.json','utf8'));
  invalidTime.samples[0].at='2026-12-01 (private)';
  await el('calHoldout').setInputFiles({name:'invalid.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(invalidTime))});
  await page.waitForFunction(()=>document.querySelector('#calMessage').textContent.includes('No new data'));
  assert.equal(await el('newFit').isVisible(),false);
  await run('demoTest');
  await el('calReport').waitFor();
  assert.equal(await el('calMode').innerText(),'Held-out workload');
  assert.match(await el('calStats').innerText(),/0\.5/);
  if (process.argv.includes('--capture')) {
    const size=page.viewportSize();
    const height=await el('calReport').evaluate(node=>Math.ceil(node.getBoundingClientRect().bottom+scrollY)+32);
    await resize({width:size.width,height});
    await shot('docs/calibration');
    await resize(size);
  }
  await run('clearCal');
  await el('calRecording').setInputFiles('examples/holdout.json');
  await el('calReport').waitFor();
  await el('calProfile').setInputFiles({name:'profile.json',mimeType:'application/json',buffer:fs.readFileSync(profileFile)});
  await el('calMode').filter({hasText:'Held-out workload'}).waitFor();
  await el('calRecording').setInputFiles({name:'private.json',mimeType:'application/json',buffer:Buffer.from('{"prompt":"private"}')});
  await page.waitForFunction(()=>document.querySelector('#calMessage').textContent.includes('No new data'));
  for (const width of [320,390,768,1024,1440]){
    await resize({width,height:980});
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
  }
  await run('clearCal');
  await run('simulator');
  await el('simGate').waitFor();
  assert.equal(await el('simPeak').textContent(),'21.721');
  assert.match(await el('simStats').innerText(),/60\/60/);
  await shot('docs/simulator');
  await el('simStep').focus();
  await press('Home');
  assert.match(await el('inspectStep').innerText(),/Step 0\b/);
  await page.locator('button[aria-controls="simStep"][value=next]').tap();
  assert.match(await el('inspectStep').innerText(),/Step 1\b/);
  const report=async()=>{
    const download=page.waitForEvent('download');
    await run('simExport');
    const file=await download;
    assert.equal(file.suggestedFilename(),'kvgate-simulation.json');
    return JSON.parse(fs.readFileSync(await file.path(),'utf8'));
  };
  const initialReport=await report();
  assert.equal(initialReport.replay.timeline.length,96);
  assert.equal(initialReport.costs[0].monthly_rental,null);
  await el('traceFile').setInputFiles('examples/trace.json');
  await page.waitForFunction(()=>document.querySelector('#simStats').innerText.includes('4/4'));
  await run('editCosts');
  const input=name=>page.locator('#costForm [name="'+name+'"]');
  await input('rental_per_hour').fill('2');
  await input('monthly_budget').fill('100');
  await el('simResults').waitFor();
  const unmeasured=await report();
  assert.equal(unmeasured.passed,false);
  assert.equal(unmeasured.costs[0].monthly_rental.estimate,1460);
  assert.equal(unmeasured.costs[0].rental_per_million_output_tokens,null);
  await input('measured_output_tps').fill('100');
  await input('monthly_budget').fill('1500');
  await el('simResults').waitFor();
  const priced=await report();
  assert.ok(priced.passed);
  assert.ok(priced.costs[0].rental_per_million_output_tokens.estimate>0);
  assert.deepEqual(priced.input.trace,JSON.parse(fs.readFileSync('examples/trace.json','utf8')));
  await el('traceFile').setInputFiles({name:'private.json',mimeType:'application/json',buffer:Buffer.from('[{"text":"excluded"}]')});
  assert.match(await el('simMessage').innerText(),/never accepted/);
  await run('seeded');
  await el('simResults').waitFor();
  for (const width of [320,390,768,1024,1440]) {
    await resize({width,height:980});
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
  }
  await run('overview');
  await page.locator('#matrix .miss').first().waitFor();
  const cells=page.locator('#matrix button');
  await cells.first().focus();
  assert.match(await el('detail').innerText(),/tokens × .* requests/);
  await page.locator('#gridList summary').click();
  assert.equal(await page.locator('#gridRows tr').count(),await cells.count());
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
    await resize({width,height:930});
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
    if (width===390) await shot('dist/narrow');
  }
  // 1440 physical pixels at 200% browser zoom expose 720 CSS pixels.
  const zoomed=await page.context().browser().newPage({viewport:{width:720,height:490},deviceScaleFactor:2});
  // A cold second browser context can take longer on a busy host.
  await zoomed.goto(url,{timeout:90000});
  await zoomed.waitForFunction(()=>document.querySelector('#total').textContent==='33.46');
  await zoomed.locator('#verdict').waitFor();
  assert.equal(await zoomed.evaluate(()=>document.documentElement.scrollWidth),720);
  await zoomed.close();
  await resize({width:390,height:930});
  await page.locator('#menu').tap();
  await page.locator('#overview').tap();
  await page.locator('#matrix .miss').first().waitFor();
  await page.locator('#matrix .miss').first().tap();
  await el('violations').waitFor();
  await resize({width:1440,height:980});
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
  const browser=await browserType.launch();
  try {
    fs.mkdirSync('dist',{recursive:true});
    await verify(await browser.newPage({viewport:{width:1440,height:980},colorScheme:'light',hasTouch:true}));
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
