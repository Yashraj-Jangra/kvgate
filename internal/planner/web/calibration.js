'use strict';

// Isolate panel state from the planner's comparison renderer.
(() => {

// These numeric fixtures mirror examples/staging.json and holdout.json.
const demoRecording={"scope":{"model":"llama3-8b","revision":"demo-r1","engine":"vllm-0.10.0","hardware":"h100-80gb","workload":"short-turns"},"samples":[{"at":"2026-12-01T00:00:00Z","memory_gib":33,"predicted_gib":32,"cache_pct":48,"waiting":0,"running":8,"preemptions_total":1,"output_tokens_total":500,"ttft_seconds_sum":1,"ttft_seconds_count":5},{"at":"2026-12-01T00:00:02Z","memory_gib":36,"predicted_gib":34,"cache_pct":65,"waiting":2,"running":12,"preemptions_total":2,"output_tokens_total":700,"ttft_seconds_sum":1.5,"ttft_seconds_count":7},{"at":"2026-12-01T00:00:04Z","reset":true,"cache_pct":0,"running":0,"waiting":0,"preemptions_total":0,"output_tokens_total":0},{"at":"2026-12-01T00:00:06Z","memory_gib":39,"predicted_gib":36,"cache_pct":72,"waiting":3,"running":14,"preemptions_total":1,"output_tokens_total":240,"ttft_seconds":0.22}]};
const demoHoldout={"scope":{"model":"llama3-8b","revision":"demo-r1","engine":"vllm-0.10.0","hardware":"h100-80gb","workload":"long-turns"},"samples":[{"at":"2026-12-02T00:00:00Z","memory_gib":42.5,"predicted_gib":40},{"at":"2026-12-02T00:00:05Z","memory_gib":45.5,"predicted_gib":44}]};
let recording=null,frozenProfile=null,comparison=null,calRevision=0;
const calKeys=['started_unix_seconds','memory_gib','cache_pct','waiting','running','preemptions_total','output_tokens_total','output_tokens_per_second','ttft_seconds','ttft_seconds_sum','ttft_seconds_count','predicted_gib'];
function calScopeValid(s) {
  const names=['model','revision','engine','hardware','workload'];
  return s&&Object.keys(s).length===names.length&&names.every(k=>typeof s[k]==='string'&&/^[a-zA-Z0-9][a-zA-Z0-9_.:+-]{0,95}$/.test(s[k]));
}
function validTime(s) {
  return typeof s==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(s)&&Number.isFinite(Date.parse(s));
}
function calFileValid(data,profile) {
  if (!calScopeValid(data?.scope)) return false;
  if (profile) {
    const keys=['samples','paired','coverage_pct','mean_residual_gib','mae_gib','rmse_gib','max_absolute_gib'];
    return data.schema===1&&Object.keys(data).length===4&&validTime(data.last_observation)&&
      data.training&&Object.keys(data.training).length===keys.length&&keys.every(k=>Number.isFinite(data.training[k]));
  }
  return Object.keys(data).length===2&&Array.isArray(data.samples)&&data.samples.length>0&&data.samples.length<=1024&&
    data.samples.every(row=>row&&validTime(row.at)&&Object.entries(row).every(([k,v])=>
      k==='at'||(k==='reset'?typeof v==='boolean':calKeys.includes(k)&&(v===null||Number.isFinite(v)))));
}

function calStatus(text,error=false) {
  $('calMessage').className=error?'problem':'';
  $('calMessage').textContent=text;
}
window.currentTeamProfile=()=>frozenProfile||(!$('calReport').hidden&&comparison?.profile);
window.useTeamProfile=profile=>{frozenProfile=profile;};
window.setupCalibration=function(){
  $('usePlan').onchange=refreshCalibration;
  $('demoCalibration').onclick=()=>{
    recording=demoRecording;
    frozenProfile=null;
    $('usePlan').checked=false;
    refreshCalibration();
  };
  $('demoTest').onclick=()=>{
    frozenProfile=comparison.profile;
    recording=demoHoldout;
    refreshCalibration();
  };
  $('newFit').onclick=()=>{frozenProfile=null;refreshCalibration();};
  $('clearCal').onclick=()=>{
    recording=frozenProfile=comparison=null;
    $('usePlan').checked=false;
    $('calScope').textContent='';
    $('calAge').textContent='';
    $('calPoint').replaceChildren();
    $('calWarnings').replaceChildren();
    $('calPlot').replaceChildren();
    $('calStats').replaceChildren();
    $('calPairs').replaceChildren();
    $('calMetrics').replaceChildren();
    refreshCalibration();
  };
  for (const [button,file,profile] of [['chooseRecording','calRecording',false],['chooseProfile','calProfile',true],['testCal','calHoldout',false]]) {
    $(button).onclick=()=>$(file).click();
    $(file).onchange=async()=>{
      const f=$(file).files[0];
      $(file).value='';
      if (!f) return;
      try {
        if (f.size>1000000) throw Error();
        const data=JSON.parse(await f.text());
        if (!calFileValid(data,profile)) throw Error();
        if (profile) frozenProfile=data;
        else {
          if (file==='calHoldout') frozenProfile=comparison.profile;
          recording=data;
        }
        refreshCalibration();
      } catch {
        calStatus('Import failed. Check the redacted JSON format, required IDs and 1 MB size limit. No new data was sent.',true);
      }
    };
  }
  $('saveCal').onclick=()=>{
    const a=document.createElement('a');
    a.href=URL.createObjectURL(new Blob([JSON.stringify(comparison.profile,null,2)],{type:'application/json'}));
    a.download='kvgate-profile.json';
    a.click();
    setTimeout(()=>URL.revokeObjectURL(a.href),5000);
  };
  $('pairStep').oninput=inspectPair;
  const scrub=e=>{
    if (!comparison) return;
    const rect=$('calPlot').getBoundingClientRect();
    $('pairStep').value=Math.floor((e.clientX-rect.left)*comparison.pairs.length/rect.width);
    inspectPair();
  };
  $('calPlot').onclick=scrub;
  $('calPlot').onpointermove=e=>{if(e.pointerType==='mouse'||e.buttons) scrub(e);};
};

window.refreshCalibration=async function(){
  const id=++calRevision;
  $('calReport').hidden=true;
  $('newFit').hidden=!frozenProfile;
  $('calSource').textContent=(recording?
    (recording===demoRecording||recording===demoHoldout?'Synthetic demo · ':'')+recording.scope.workload+' · '+recording.samples.length+' samples':
    'Import redacted JSON from kvgate monitor or try the synthetic demo.')+
    (frozenProfile?' · Frozen profile from '+frozenProfile.scope.workload:'');
  $('calFallback').textContent=$('usePlan').checked?'Confirm the scope matches the current plan. Fallback '+fmt(result.peak_vram_gib)+' GiB with '+fmt(result.overhead_gib)+' GiB overhead.':'Only paired observations with recorded predictions contribute to error.';
  calStatus('');
  if (!recording) return;
  const timer=setTimeout(()=>{if(id===calRevision)calStatus('Comparing measurements…');},180);
  try{
    const response=await fetch('/api/calibrate',{method:'POST',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({recording,profile:frozenProfile,baseline_gib:$('usePlan').checked?result.peak_vram_gib:0})});
    if (!response.ok) throw Error(await response.text());
    const data=await response.json();
    if (id!==calRevision) return;
    comparison=data.report;
    drawCalibration(data.intervals);
    $('calReport').hidden=false;
    calStatus('');
  }catch(e){if(id===calRevision)calStatus(e.message,true);}
  finally{clearTimeout(timer);}
};

function drawCalibration(intervals){
  const r=comparison,p=r.profile,s=r.scope;
  $('calMode').textContent=r.mode==='training'?'Training fit':r.mode==='held-out workload'?'Held-out workload':'Same workload';
  $('calScope').textContent=[s.model,s.revision,s.engine,s.hardware,s.workload].join(' · ');
  $('demoTest').hidden=recording!==demoRecording||!!frozenProfile;
  $('calStats').innerHTML=[['Offset · GiB',signed(p.training.mean_residual_gib)],['Paired samples',r.raw.paired+' / '+r.raw.samples],
    ['Raw MAE · GiB',fmt(r.raw.mae_gib)],['Adjusted MAE · GiB',fmt(r.adjusted.mae_gib)]]
    .map(([name,value])=>`<div><small>${name}</small><strong>${value}</strong></div>`).join('');
  $('calAge').textContent=`Profile age ${fmt(r.age_days)} days · ${p.training.paired} training pairs · ${fmt(r.raw.coverage_pct)}% comparison coverage · Adjusted RMSE ${fmt(r.adjusted.rmse_gib)} GiB`;
  $('calWarnings').innerHTML=r.warnings.map(w=>`<p class="${/Stale|increased|future/.test(w)?'alert':''}">${escapeText(w)}</p>`).join('');
  const values=r.pairs.flatMap(v=>[v.predicted_gib,v.memory_gib,v.adjusted_gib]);
  const low=Math.min(...values),high=Math.max(...values);
  const x=i=>(i+.5)*600/r.pairs.length;
  const y=v=>high===low?80:145-130*(v-low)/(high-low);
  const lines=[['predicted_gib','blue','6 3'],['memory_gib','green','none'],['adjusted_gib','capacity','2 3']].map(([key,color,dash])=>{
    const coords=r.pairs.map((v,i)=>x(i)+','+y(v[key])).join(' ');
    return `<polyline points="${coords}" stroke="var(--${color})" stroke-width="2.5" vector-effect="non-scaling-stroke" stroke-dasharray="${dash}" fill="none"/>`+
      (r.pairs.length<=40?r.pairs.map((v,i)=>`<circle cx="${x(i)}" cy="${y(v[key])}" r="4" fill="var(--${color})"/>`).join(''):'');
  });
  $('calPlot').innerHTML=`<svg aria-hidden="true" viewBox="0 0 600 160" preserveAspectRatio="none"><path d="M0 15H600M0 80H600M0 145H600" stroke="var(--edge)"/>${lines.join('')}<line id="calCursor" stroke="var(--sub)" y2="160"/></svg>`;
  $('pairStep').max=r.pairs.length-1;
  $('pairStep').value=0;
  inspectPair();
  $('calPairs').innerHTML=simTable(['Time','Prediction GiB','Observed GiB','Residual GiB','Adjusted residual GiB'],r.pairs.map(v=>[v.at,fmt(v.predicted_gib),fmt(v.memory_gib),signed(v.residual_gib),signed(v.adjusted_residual_gib)]));
  const value=v=>v==null?'—':v.toLocaleString('en-US',{maximumSignificantDigits:5});
  $('calMetrics').innerHTML=simTable(['Time','Memory GiB','Cache %','Waiting','Active','Preemptions Δ','TTFT s','Output tok/s','Reset'],recording.samples.map((s,i)=>{
    const v=intervals[i];
    return [s.at,...[s.memory_gib,s.cache_pct,s.waiting,s.running,v.preemptions,v.ttft_seconds,v.output_tokens_per_second].map(value),v.reset?'Yes':'—'];
  }));
}
function inspectPair(){
  if(!comparison) return;
  const el=$('pairStep'),i=+el.value,p=comparison.pairs[i];
  el.style.setProperty('--progress',100*i/(+el.max||1)+'%');
  for (const k of ['x1','x2']) $('calCursor').setAttribute(k,(i+.5)*600/comparison.pairs.length);
  const labels=[p.at,'Predicted '+fmt(p.predicted_gib),'Observed '+fmt(p.memory_gib),'Adjusted '+fmt(p.adjusted_gib),'Residual '+signed(p.residual_gib)+' GiB'];
  $('calPoint').innerHTML=labels.map(v=>'<span>'+escapeText(v)+'</span>').join('');
  el.setAttribute('aria-valuetext',labels.join(', '));
}

})();
