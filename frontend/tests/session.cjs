const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const { execFileSync } = require('node:child_process');
const root = path.resolve(__dirname, '..');
const apiPath = path.join(root, 'src/api.ts');
const compiled = fs.mkdtempSync(path.join(os.tmpdir(), 'daniilberries-session-'));
process.on('exit', () => fs.rmSync(compiled, { recursive: true, force: true }));
execFileSync(process.execPath, [path.join(root, 'node_modules/typescript/bin/tsc'),
  '--ignoreConfig', '--target', 'es2022', '--module', 'commonjs', '--lib', 'es2022,dom',
  '--skipLibCheck', '--outDir', compiled, apiPath], { stdio: 'inherit' });
const deferred = () => { let resolve, reject; const promise = new Promise((a,b) => {resolve=a; reject=b}); return {promise,resolve,reject}; };
const json = (body, status=200) => new Response(JSON.stringify(body), {status, headers: {'Content-Type':'application/json'}});
const pair = (suffix='new') => ({access_token:`access-${suffix}`,refresh_token:`refresh-${suffix}`});
function load(fetcher) {
  const values = new Map();
  const sessionStorage = {getItem:k=>values.get(k)??null,setItem:(k,v)=>values.set(k,String(v)),removeItem:k=>values.delete(k)};
  const window = new EventTarget(); let expired=0; window.addEventListener('session-expired',()=>expired++);
  const exports = {};
  const code = fs.readFileSync(path.join(compiled, 'api.js'),'utf8');
  const context = {exports,module:{exports},sessionStorage,window,fetch:fetcher,Headers,Response,Request,FormData,AbortSignal,AbortController,Event,DOMException,URLSearchParams,setTimeout,clearTimeout,console};
  vm.runInNewContext(code,context,{filename:apiPath});
  return {api:exports,values,expired:()=>expired};
}
const tick = () => new Promise(resolve=>setImmediate(resolve));
const tests=[]; const test=(name,fn)=>tests.push([name,fn]);
function saved(env, suffix='old') {env.api.saveTokens(pair(suffix));}
const auth = opts => new Headers(opts.headers).get('Authorization');

test('401 rotates pair and retries original request once with its body', async()=>{
 let refreshes=0, protectedCalls=0; const body=JSON.stringify({title:'Сохранить'});
 const env=load(async(path,options)=>{
  if(path==='/api/auth/refresh'){refreshes++;assert.equal(JSON.parse(options.body).refresh_token,'refresh-old');return json(pair());}
  protectedCalls++; assert.equal(options.body,body); assert.equal(options.method,'PUT');
  return auth(options)==='Bearer access-old'?json({error:'expired'},401):json({ok:true});
 }); saved(env);
 assert.equal((await env.api.request('/protected',{method:'PUT',body})).ok,true);
 assert.equal(refreshes,1);assert.equal(protectedCalls,2);
 assert.equal(env.values.get(env.api.TOKEN_KEY),'access-new');
 assert.equal(env.values.get(env.api.REFRESH_TOKEN_KEY),'refresh-new');assert.equal(env.expired(),0);
});

test('parallel 401 responses share one refresh',async()=>{
 const gate=deferred(); let refreshes=0;
 const env=load(async(path,options)=>{
  if(path==='/api/auth/refresh'){refreshes++;await gate.promise;return json(pair());}
  return auth(options)==='Bearer access-old'?json({},401):json({ok:true});
 }); saved(env);
 const pending=Promise.all(Array.from({length:5},(_,i)=>env.api.request(`/protected/${i}`)));
 await tick();assert.equal(refreshes,1);gate.resolve();await pending;assert.equal(refreshes,1);
});

test('late 401 from old access reuses rotated access without another refresh',async()=>{
 const late=deferred();let refreshes=0;
 const env=load(async(path,options)=>{
  if(path==='/api/auth/refresh'){refreshes++;return json(pair());}
  if(auth(options)==='Bearer access-old'){if(path.endsWith('/late'))await late.promise;return json({},401);}
  return json({ok:true});
 });saved(env);
 const first=env.api.request('/protected/fast');const second=env.api.request('/protected/late');
 await first;late.resolve();await second;assert.equal(refreshes,1);
});

test('invalid refresh expires session and never loops',async()=>{
 let refreshes=0;
 const env=load(async path=>{if(path==='/api/auth/refresh')refreshes++;return json({error:'invalid'},401)});saved(env);
 await assert.rejects(env.api.request('/protected'),e=>e.status===401);
 assert.equal(refreshes,1);assert.equal(env.values.has(env.api.TOKEN_KEY),false);assert.equal(env.values.has(env.api.REFRESH_TOKEN_KEY),false);assert.equal(env.expired(),1);
});

test('network refresh failure preserves session for explicit retry',async()=>{
 const env=load(async path=>{if(path==='/api/auth/refresh')throw new TypeError('offline');return json({},401)});saved(env);
 await assert.rejects(env.api.request('/protected'),e=>e.status===0);
 assert.equal(env.values.get(env.api.REFRESH_TOKEN_KEY),'refresh-old');assert.equal(env.expired(),0);
});

test('login rejection does not trigger refresh or global expiry',async()=>{
 let calls=0;
 const env=load(async()=>{calls++;return json({error:'wrong password'},401)});saved(env);
 await assert.rejects(env.api.api.login('user@example.com','wrong'),e=>e.status===401);
 assert.equal(calls,1);assert.equal(env.expired(),0);assert.equal(env.values.get(env.api.REFRESH_TOKEN_KEY),'refresh-old');
});

test('aborting one waiter does not abort shared refresh for others',async()=>{
 const gate=deferred();let refreshes=0;
 const env=load(async(path,options)=>{
  if(path==='/api/auth/refresh'){refreshes++;await gate.promise;assert.equal(options.signal.aborted,false);return json(pair());}
  if(options.signal?.aborted)throw options.signal.reason;
  return auth(options)==='Bearer access-old'?json({},401):json({ok:true});
 });saved(env);const controller=new AbortController();
 const cancelled=env.api.request('/protected/abort',{signal:controller.signal}).then(()=>({resolved:true}),e=>({error:e}));
 const other=env.api.request('/protected/other');await tick();controller.abort();gate.resolve();
 assert.equal((await other).ok,true);assert.ok((await cancelled).error);assert.equal(refreshes,1);
});

test('logout during refresh never restores credentials',async()=>{
 const gate=deferred();let revoked=[];
 const env=load(async(path,options)=>{
  if(path==='/api/auth/refresh'){await gate.promise;return json(pair());}
  if(path==='/api/auth/logout'){revoked.push(JSON.parse(options.body).refresh_token);return new Response(null,{status:204});}
  return json({},401);
 });saved(env);
 const pending=env.api.request('/protected').catch(e=>e);await tick();
 const old=env.values.get(env.api.REFRESH_TOKEN_KEY);env.api.clearTokens();
 const logout=env.api.api.logout(old);gate.resolve();await Promise.all([pending,logout]);
 assert.equal(env.values.has(env.api.TOKEN_KEY),false);assert.equal(env.values.has(env.api.REFRESH_TOKEN_KEY),false);
 assert.ok(revoked.includes('refresh-old'));
 // A refresh response arriving after logout must also be revoked or otherwise never retained.
 assert.ok(revoked.includes('refresh-new'),'rotated refresh should be revoked after logout race');
});


test('second 401 ends session after only one retry',async()=>{
 let refreshes=0, protectedCalls=0;
 const env=load(async path=>{if(path==='/api/auth/refresh'){refreshes++;return json(pair())}protectedCalls++;return json({},401)});saved(env);
 await assert.rejects(env.api.request('/protected'),e=>e.status===401);
 assert.equal(refreshes,1);assert.equal(protectedCalls,2);assert.equal(env.expired(),1);
});

test('refresh 500 preserves stored credentials',async()=>{
 const env=load(async path=>path==='/api/auth/refresh'?json({},500):json({},401));saved(env);
 await assert.rejects(env.api.request('/protected'),e=>e.status===500);
 assert.equal(env.values.get(env.api.REFRESH_TOKEN_KEY),'refresh-old');assert.equal(env.expired(),0);
});

test('new login is not overwritten or expired by stale refresh failure',async()=>{
 const gate=deferred();
 const env=load(async path=>{if(path==='/api/auth/refresh'){await gate.promise;return json({},401)}return json({},401)});saved(env);
 const pending=env.api.request('/protected').catch(e=>e);await tick();env.api.saveTokens(pair('different-user'));gate.resolve();await pending;
 assert.equal(env.values.get(env.api.TOKEN_KEY),'access-different-user');assert.equal(env.expired(),0);
});

test('legacy access-only session expires without calling refresh',async()=>{
 let calls=0;const env=load(async()=>{calls++;return json({},401)});
 env.values.set(env.api.TOKEN_KEY,'access-legacy');await assert.rejects(env.api.request('/protected'),e=>e.status===401);
 assert.equal(calls,1);assert.equal(env.expired(),1);assert.equal(env.values.has(env.api.TOKEN_KEY),false);
});

test('403 never attempts token refresh',async()=>{
 let calls=0;const env=load(async()=>{calls++;return json({},403)});saved(env);
 await assert.rejects(env.api.request('/protected'),e=>e.status===403);
 assert.equal(calls,1);assert.equal(env.expired(),0);
});

(async()=>{let failures=0;for(const [name,fn]of tests){try{await fn();console.log(`PASS ${name}`)}catch(e){failures++;console.error(`FAIL ${name}: ${e.stack}`)}}if(failures)process.exitCode=1;else console.log(`All ${tests.length} refresh scenarios passed`);})();
