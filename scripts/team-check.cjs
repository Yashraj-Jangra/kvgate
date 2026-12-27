// Launch a temporary team server with synthetic data. No external service required.
const {chromium}=require('playwright-core');
const fs=require('node:fs'),os=require('node:os'),path=require('node:path');
const {execFileSync,spawn}=require('node:child_process');
const {once}=require('node:events');
const assert=require('node:assert/strict');

(async()=>{
  const bin=path.resolve(process.argv[2]);
  const dir=fs.mkdtempSync(path.join(os.tmpdir(),'kvgate-'));
  const file=path.join(dir,'access.json');
  let server,browser;
  try{
    const admin=JSON.parse(execFileSync(bin,['team','init',file],{windowsHide:true}));
    const guest=JSON.parse(execFileSync(bin,['team','key'],{windowsHide:true}));
    const acl=JSON.parse(fs.readFileSync(file));
    acl.members.push({id:'viewer',role:'guest',projects:['inference'],sha256:guest.sha256});
    fs.writeFileSync(file,JSON.stringify(acl));
    server=spawn(bin,['web','--port','0'],{windowsHide:true,env:{...process.env,KVGATE_TEAM_FILE:file,KVGATE_DB:path.join(dir,'team.db')}});
    server.stderr.pipe(process.stderr);
    const url=(await once(server.stdout,'data'))[0].toString().match(/http:[^ ]+/)[0];
    browser=await chromium.launch();
    const errors=[];
    async function open(username,key){
      const page=await browser.newPage({viewport:{width:1440,height:1080},httpCredentials:{username,password:key},colorScheme:'dark'});
      page.setDefaultTimeout(7000);
      page.setDefaultNavigationTimeout(90000);
      page.on('pageerror',e=>errors.push(e.message));
      await page.goto(url);
      await page.locator('#team').click();
      await page.locator('#teamIdentity').getByText(username,{exact:false}).waitFor();
      return page;
    }
    const page=await open('admin',admin.key);
    const el=id=>page.locator('#'+id);
    const settle=()=>page.waitForFunction(()=>!document.querySelector('#_team').hasAttribute('aria-busy'));
    const project=async()=>{
      await el('team').click();
      await settle();
    };
    page.once('dialog',d=>d.accept('inference'));
    await el('teamCreate').click();
    await el('teamSave').waitFor();
    const save=async(kind,name)=>{
      await el('teamKind').selectOption(kind);
      await el('teamName').fill(name);
      await el('teamSubmit').click();
      await settle();
      assert.equal(await el('teamStatus').innerText(),'');
    };
    await save('plan','baseline');
    await el('Concurrency').fill('18');
    await page.waitForFunction(()=>!document.querySelector('#pin').disabled);
    await save('plan','baseline');
    await page.getByRole('button',{name:'History',exact:true}).last().click();
    await settle();
    assert.equal(await page.locator('.teamItem').count(),2);
    await page.locator('.teamItem button').last().click();
    assert.equal(await el('Concurrency').inputValue(),'16');
    await el('advanced').locator('summary').click();
    await el('MaxVRAMPct').fill('88');
    await page.waitForFunction(()=>!document.querySelector('#pin').disabled);
    await project();
    await save('policy','launch-limits');
    await save('plan','a'.repeat(64));
    await page.setViewportSize({width:320,height:844});
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),320);
    await page.setViewportSize({width:1440,height:1080});
    page.once('dialog',d=>d.accept());
    await page.locator('.teamItem').filter({hasText:'a'.repeat(64)}).locator('.removeTeam').click();
    await settle();
    await el('calibration').click();
    await el('demoCalibration').click();
    await el('calReport').waitFor();
    await project();
    await save('profile','staging');
    await el('teamName').fill('');
    await el('teamKind').selectOption('plan');
    await el('advanced').locator('summary').click();
    await page.mouse.move(0,0);
    await page.evaluate(()=>{document.activeElement.blur();scrollTo(0,0);});
    if(process.argv.includes('--capture')) await page.screenshot({path:'docs/projects.png',animations:'disabled'});
    const read=await open('viewer',guest.key);
    await read.locator('.teamItem').first().waitFor();
    for(const sel of ['#teamSave','#teamCreate','#teamLog','#teamDrop']) assert.equal(await read.locator(sel).isVisible(),false);
    assert.equal(await read.locator('.teamItem .removeTeam').count(),0);
    await read.locator('[value=light]').click();
    for(const width of [320,390,768,1024,1440]){
      await read.setViewportSize({width,height:980});
      assert.equal(await read.evaluate(()=>document.documentElement.scrollWidth),width);
    }
    await read.locator('.teamItem').filter({hasText:'launch-limits'}).locator('button').first().click();
    assert.equal(await read.locator('#MaxVRAMPct').inputValue(),'88');
    await read.locator('#team').click();
    await read.locator('.teamItem').filter({hasText:'staging'}).locator('button').first().click();
    assert.match(await read.locator('#calSource').innerText(),/Frozen profile/);
    assert.deepEqual(errors,[]);
    console.log('Team browser checks passed');
  }finally{
    if(browser)await browser.close();
    if(server&&server.exitCode===null){const exit=once(server,'exit');server.kill();await exit;}
    fs.rmSync(dir,{recursive:true,force:true,maxRetries:3});
  }
})().catch(err=>{console.error(err);process.exitCode=1;});
