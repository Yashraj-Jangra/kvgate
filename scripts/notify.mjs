// Only fixed metadata leaves the runner. Never send configuration or prompt data.
import {pathToFileURL} from 'node:url';

export async function notify(env, request=fetch) {
  const {GITHUB_REPOSITORY:repo, GITHUB_RUN_ID:run, STATUS:status} = env;
  if (!/^[\w.-]+\/[\w.-]+$/.test(repo) || !/^\d+$/.test(run) ||
      !['pass','fail','error'].includes(status)) throw Error('Invalid run metadata');
  const link = env.GITHUB_SERVER_URL+'/'+repo+'/actions/runs/'+run;
  const send = async (url, options) => {
    let response;
    try {
      response = await request(url, {...options,redirect:'error',signal:AbortSignal.timeout(10000)});
    } catch {
      throw Error('Notification transport failed');
    }
    if (!response.ok) throw Error('Notification rejected with HTTP '+response.status);
    return response;
  };
  if (env.COMMENT==='true' && env.GITHUB_EVENT_NAME==='pull_request') {
    if (!/^\d+$/.test(env.PR) || !env.GH_TOKEN) throw Error('Missing PR metadata');
    const marker = '<!-- kvgate:budget:v1 -->';
    const body = marker+'\n### kvgate · '+status+'\n[Review budget findings and job summary]('+link+')';
    const headers = {Authorization:'Bearer '+env.GH_TOKEN,Accept:'application/vnd.github+json','Content-Type':'application/json'};
    const issues = env.GITHUB_API_URL+'/repos/'+repo+'/issues';
    const thread = issues+'/'+env.PR+'/comments';
    for (let page=1; ; page++) {
      const items = await (await send(thread+'?per_page=100&page='+page,{headers})).json();
      const existing = items.find(c=>c.user?.login==='github-actions[bot]' && c.body?.startsWith(marker));
      if (existing || items.length<100) {
        await send(existing ? issues+'/comments/'+existing.id : thread,
          {method:existing?'PATCH':'POST',headers,body:JSON.stringify({body})});
        break;
      }
    }
  }
  if (env.SLACK_WEBHOOK) {
    if (!/^https:\/\/hooks\.slack\.com\/services\/[\w-]+\/[\w-]+\/[\w-]+$/.test(env.SLACK_WEBHOOK)) {
      throw Error('Expected a Slack incoming webhook');
    }
    await send(env.SLACK_WEBHOOK,{method:'POST',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({text:'kvgate '+status+' · '+repo+' · '+link})});
  }
}
if (process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href) {
  notify(process.env).catch(e=>{console.error(e.message);process.exitCode=1;});
}
