'use strict';
(() => {
  const thresholds=['MaxVRAMPct','MaxVRAMDeltaPct','MaxPromptTokens','MinConcurrency'];
  let user,project='',historyItem=null,items=[],busy=false;
  const say=(text,error=false)=>{
    $('teamStatus').textContent=text;
    $('teamStatus').classList.toggle('problem',error);
  };
  const validName=/^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$/;
  const when=seconds=>new Date(seconds*1000).toLocaleString();
  async function api(query={},body) {
    const response=await fetch('/api/team?'+new URLSearchParams(query),body?{
      method:'POST',headers:{'Content-Type':'application/json','X-Kvgate-Write':'1'},body:JSON.stringify(body)
    }:{});
    if (!response.ok) throw Error((await response.text()).trim()||'Project request failed.');
    if (response.status!==204) return response.json();
  }
  async function task(fn) {
    if (busy) return;
    busy=true;
    $('teamProject').disabled=$('teamSubmit').disabled=true;
    $('_team').setAttribute('aria-busy','true');
    say('');
    const timer=setTimeout(()=>say('Updating project…'),250);
    try{await fn();clearTimeout(timer);say('');}
    catch(e){say(e.message,true);}
    finally{
      clearTimeout(timer);
      $('teamProject').disabled=$('teamSubmit').disabled=false;
      $('_team').removeAttribute('aria-busy');
      busy=false;
    }
  }
  function hint(){
    const kind=$('teamKind').value;
    $('teamHint').textContent=!project?'Select or create a project to get started.':user.Role==='guest'?
      'Read-only access. Open a shared item to try changes in this tab.':
      ({plan:'Share built-in settings and token counts. Prompt text, uploads and the pinned baseline stay out of the project.',
        policy:'Publish the four limits from Advanced settings. Applying a policy replaces those limits in this tab.',
        profile:'Share the current Calibration profile. Raw observations stay out of the project.'})[kind]+
      ' Reusing a name adds a revision.';
  }
  function describe(v){
    const d=v.Data;
    if (v.Kind==='profile') return d.scope.model+' · '+d.scope.workload+' · '+d.training.paired+' pairs';
    if (v.Kind==='policy') return [d.MaxVRAMPct!=null&&d.MaxVRAMPct+'% VRAM',d.MinConcurrency!=null&&d.MinConcurrency+' min requests',d.MaxPromptTokens!=null&&d.MaxPromptTokens+' prompt tokens',d.MaxVRAMDeltaPct!=null&&d.MaxVRAMDeltaPct+'% growth'].filter(Boolean).join(' · ');
    return (session.Models.find(m=>m.File===d.ModelFile)?.Name||d.ModelFile)+' · '+d.Concurrency+' requests · '+(d.GPU||d.VRAMGB+' GiB');
  }
  function draw(){
    $('teamItems').replaceChildren();
    $('teamBack').hidden=!historyItem;
    $('teamTitle').textContent=historyItem?'History · '+historyItem.Name:'Shared items · '+items.length;
    if (!items.length) $('teamItems').textContent='No shared items yet.';
    for (const item of items) {
      const row=document.createElement('div');
      row.className='teamItem';
      const name=document.createElement('strong'),meta=document.createElement('small'),kind=document.createElement('span');
      kind.textContent=item.Kind;
      name.append(kind,item.Name);
      meta.textContent=describe(item)+' · '+item.Actor+' · '+when(item.Created);
      const text=document.createElement('div');
      text.append(name,meta);
      row.append(text);
      const actions=document.createElement('div');
      actions.className='tools';
      function button(label,action,css='border'){
        const b=document.createElement('button');
        b.className=css;b.textContent=label;
        b.onclick=()=>task(action);actions.append(b);
      }
      button(item.Kind==='plan'?'Open':'Apply',()=>apply(item));
      if (!historyItem){
        button('History',()=>refresh(item));
        if (user.Role==='admin'||user.Role==='editor'&&item.Kind!=='policy'){
          button('Delete',async()=>{
            if (!confirm('Delete '+item.Name+' and all its revisions from '+project+'?')) return;
            await api({},{Action:'delete',Project:project,Kind:item.Kind,Name:item.Name});
            await refresh();
          },'removeTeam');
        }
      }
      row.append(actions);
      $('teamItems').append(row);
    }
  }
  async function refresh(history=null){
    $('teamShelf').hidden=$('teamSave').hidden=$('teamDrop').hidden=$('teamLog').hidden=true;
    $('teamItems').replaceChildren();
    user=await api();
    const admin=user.Role==='admin';
    $('teamIdentity').textContent=user.ID+' · '+user.Role+' · Up to 20 revisions per item · '+user.RetentionDays+' days of history';
    $('teamCreate').hidden=!admin;
    $('policyOption').disabled=!admin;
    if (!user.Projects.includes(project)){project=user.Projects[0]||'';history=null;}
    $('teamProject').replaceChildren(...user.Projects.map(p=>new Option(p,p)));
    $('teamProject').value=project;
    $('teamDrop').hidden=!admin||!project;
    $('teamSave').hidden=!project||user.Role==='guest';
    hint();
    historyItem=history;
    if (project){
      items=await api(history?{project,kind:history.Kind,name:history.Name}:{project});
      draw();
      $('teamShelf').hidden=false;
    }
    if (admin){
      const rows=await api({audit:1});
      $('teamEvents').innerHTML=simTable(['Time','Member','Action','Project','Item'],rows.map(r=>[when(r.Created),r.Actor,r.Action,r.Project,r.Name||'—']));
      $('teamLog').hidden=false;
    }
  }
  function apply(item) {
    if (item.Kind==='profile'){
      window.useTeamProfile(item.Data);
      navigate('calibration');
      return;
    }
    const next=structuredClone(item.Kind==='plan'?session.Initial:state);
    const {ModelFile,...settings}=item.Data;
    if (item.Kind==='plan'){
      next.Model=session.Models.findIndex(m=>m.File===ModelFile);
      if (next.Model<0) throw Error('This model is unavailable in the current catalog.');
      baseline=null;
    }
    Object.assign(next.Config,settings);
    loadScenario(next);
    navigate('plan');
  }
  function snapshot(kind){
    if (kind==='profile'){
      const p=window.currentTeamProfile();
      if (!p) throw Error('Load or fit a profile in Calibration first.');
      return p;
    }
    if ($('pin').disabled) throw Error('Finish a valid estimate before sharing.');
    if (kind==='policy'){
      const limits=Object.fromEntries(thresholds.map(k=>[k,state.Config[k]]));
      if (Object.values(limits).every(v=>v==null)) throw Error('Set at least one budget limit under Advanced settings.');
      return limits;
    }
    if (state.Upload) throw Error('Only built-in model settings can be shared.');
    return {ModelFile:session.Models[state.Model].File,...Object.fromEntries(fields.map(f=>[f.id,state.Config[f.id]]))};
  }
  window.setupTeam=()=>{
    $('team').hidden=false;
    headings.team=['Projects','Share plans, calibration profiles and budget policies with your team.'];
    $('teamProject').onchange=()=>task(async()=>{
      project=$('teamProject').value;$('teamName').value='';await refresh();
    });
    $('teamRefresh').onclick=$('teamBack').onclick=()=>task(()=>refresh());
    $('teamKind').onchange=hint;
    $('teamCreate').onclick=()=>task(async()=>{
      const value=prompt('Project name · letters, numbers, dots, hyphens and underscores');
      if (value==null) return;
      if (!validName.test(value)) throw Error('Use 1–64 characters and start with a letter or number.');
      await api({},{Action:'create',Project:value});
      project=value;await refresh();
    });
    $('teamDrop').onclick=()=>task(async()=>{
      if (!project||prompt('Permanently delete all items and history. Type '+project+' to confirm.')!==project) return;
      await api({},{Action:'drop',Project:project});await refresh();
    });
    $('teamSave').onsubmit=e=>{
      e.preventDefault();
      task(async()=>{
        const Kind=$('teamKind').value,Name=$('teamName').value;
        await api({},{Action:'save',Project:project,Kind,Name,Data:snapshot(Kind)});
        await refresh();
      });
    };
    window.refreshTeam=()=>task(()=>refresh());
  };
})();
