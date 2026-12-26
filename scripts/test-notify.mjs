import assert from 'node:assert/strict';
import {notify} from './notify.mjs';
const env={GITHUB_REPOSITORY:'example/demo',GITHUB_SERVER_URL:'https://example.invalid',
  GITHUB_API_URL:'https://example.invalid/api',GITHUB_RUN_ID:'12',STATUS:'pass',
  GITHUB_EVENT_NAME:'pull_request',PR:'23',GH_TOKEN:'test',COMMENT:'true'};
const methods=[],comments=[{id:99,user:{login:'person'},body:'<!-- kvgate:budget:v1 -->'}];
async function mock(url,opts){
  assert.equal(opts.redirect,'error');
  if (!opts.method) return Response.json(comments);
  const payload=JSON.parse(opts.body);
  methods.push(opts.method);
  if (url.startsWith('https://hooks.')) {
    assert.equal(opts.headers.Authorization,undefined);
    assert.match(payload.text,/kvgate fail/);
  } else if (opts.method==='POST') {
    comments.push({id:2,user:{login:'github-actions[bot]'},body:payload.body});
  } else {
    assert.ok(url.endsWith('/issues/comments/2'));
    comments[1].body=payload.body;
  }
  return Response.json({});
}
await notify(env,mock);
await notify({...env,STATUS:'fail',SLACK_WEBHOOK:'https://hooks.slack.com/services/test/test/test'},mock);
assert.deepEqual(methods,['POST','PATCH','POST']);
assert.match(comments[1].body,/fail/);
await assert.rejects(notify({...env,COMMENT:'false',SLACK_WEBHOOK:'https://example.invalid'},mock));
console.log('Comment reuse and Slack redaction passed');
