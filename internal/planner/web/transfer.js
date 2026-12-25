'use strict';

// Shares are a projection of built-in choices, never a serialized Config.
function shareFields(input) {
  if (session.Models[0].Name.endsWith(' (local)') || input.Upload) return null;
  const c=input.Config;
  if (!analysis.GPUs.some(g=>g.Name===c.GPU) || c.VRAMGB!=null) return null;
  const values={Model:input.Model,GPU:c.GPU};
  for (const k of ['WeightDtype','KVDtype']) {
    if (![...$(k).options].some(o=>o.value===c[k])) return null;
    values[k]=c[k];
  }
  for (const k of ['TensorParallel','FullKVCache','GPUCount','Concurrency','MaxModelLen','ParamsB','BlockSize','OverheadGB','OverheadPct','OutputTokens','MaxVRAMPct','MinConcurrency']) {
    if (typeof c[k]==='boolean'||Number.isFinite(c[k])) values[k]=c[k];
  }
  return values;
}
function readShare() {
  if (!location.hash.startsWith('#plan=')) return;
  try {
    const fields=JSON.parse(decodeURIComponent(location.hash.slice(6)));
    if (!Number.isInteger(fields.Model) || !session.Models[fields.Model]) throw Error();
    const next=structuredClone(session.Initial);
    next.Model=fields.Model;
    for (const [k,v] of Object.entries(fields)) {
      if (k==='Model') continue;
      if (!Object.hasOwn(next.Config,k)) throw Error();
      if (!['WeightDtype','KVDtype','GPU'].includes(k) &&
          typeof v!==(['TensorParallel','FullKVCache'].includes(k)?'boolean':'number')) throw Error();
      next.Config[k]=v;
    }
    if (JSON.stringify(shareFields(next))!==JSON.stringify(fields)) throw Error();
    loadScenario(next);
  } catch { message('This link is invalid or unavailable for a local model.'); }
}

function printPlan() {
  const r=result, d=analysis.Diff;
  const report=$('paper');
  report.replaceChildren();
  const line=(tag,value)=>{
    const el=document.createElement(tag);
    el.textContent=value;
    report.append(el);
  };
  line('h1','kvgate '+session.Version+' · '+modelName(state));
  line('h2',((d||r).passed?'PASS':'FAIL')+' · '+r.peak_vram_gib.toFixed(2)+' / '+fmt(r.total_vram_gib)+' GiB');
  line('p',r.gpu_count+' × '+r.gpu_label+' · '+r.weight_dtype+' weights / '+r.kv_dtype+' KV · '+fmt(r.max_model_len)+' tokens × '+fmt(r.concurrency)+' requests');
  line('p',$('architecture').textContent+' · '+$('foot').textContent);
  line('p',Array.from($('legend').children,el=>el.childNodes[1].textContent+' '+el.lastChild.textContent).join(' · '));
  if (d) line('p',$('delta').textContent);
  for (const f of (d||r).findings||[]) line('p',f.rule_id+' · '+f.message);
  line('h2','Sources and assumptions');
  for (const input of r.inputs||[]) line('p',Object.entries(input).map(([k,v])=>k+' '+v).join(' · '));
  for (const note of new Set([...r.assumptions,...(d?.assumptions||[])])) line('p',note);
  window.print();
}

async function importFile(file) {
  if (!file) return;
  const rev=pending;
  try {
    if (file.size>49152) throw Error('Choose a model config.json up to 48 KiB.');
    const raw=await file.text();
    const spec=JSON.parse(raw);
    const next=structuredClone(state);
    next.Model=session.Models.length;
    next.Upload=raw;
    next.Config.ParamsB=null;
    const max=spec?.max_position_embeddings || spec?.n_positions;
    if (Number.isInteger(max) && max>0) next.Config.MaxModelLen=Math.min(max,8192);
    await post('analyze',{Scenario:next});
    if (rev!==pending) return;
    await loadScenario(next);
  } catch (e) { if (rev===pending) message('Import failed. '+e.message); }
}

function setupTransfer() {
  $('import').onclick=()=>$('file').click();
  $('file').onchange=e=>{importFile(e.target.files[0]); e.target.value='';};
  document.addEventListener('dragover',e=>{
    e.preventDefault();
    if (e.dataTransfer.types.includes('Files')) $('setup').classList.add('drop');
  });
  document.addEventListener('dragleave',e=>{if (!e.relatedTarget) $('setup').classList.remove('drop');});
  document.addEventListener('drop',e=>{
    e.preventDefault();
    $('setup').classList.remove('drop');
    importFile(e.dataTransfer.files[0]);
  });
  $('export').onclick=()=>{
    const fields=shareFields(state);
    $('link').value=fields?location.origin+location.pathname+'#plan='+encodeURIComponent(JSON.stringify(fields)):'';
    $('link').hidden=!fields;
    $('copy').disabled=!fields;
    $('copy').textContent=fields?'Copy link':'Requires a built-in model and GPU in a demo session';
    $('downloads').showModal();
  };
  $('copy').onclick=async()=>{
    $('link').select();
    try { await navigator.clipboard.writeText($('link').value); $('copy').textContent='Copied'; }
    catch { $('copy').textContent='Press Ctrl+C or ⌘C to copy'; }
  };
  $('zip').onclick=()=>download('export','kvgate.zip');
  $('csv').onclick=()=>download('csv','check.csv');
  $('print').onclick=()=>{ $('downloads').close(); printPlan(); };
}

async function download(path,name) {
  $('downloads').close();
  try {
    const a=document.createElement('a');
    a.href=URL.createObjectURL(await (await post(path)).blob());
    a.download=name;
    a.click();
    setTimeout(()=>URL.revokeObjectURL(a.href),5000);
  } catch (e) { message(e.message); }
}
