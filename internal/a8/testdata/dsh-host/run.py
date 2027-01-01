import os,sys,tempfile,pathlib,json,subprocess as sp,threading,http.server,time,shutil
d=tempfile.TemporaryDirectory();home=pathlib.Path(d.name).resolve()
work=home/'proj';work.mkdir()
class Server(http.server.BaseHTTPRequestHandler):
 n=0
 def do_GET(self):
  self.send_response(200);self.end_headers();self.wfile.write(b'{"data":[{"id":"test-m"}]}')
 def do_POST(self):
  q=json.loads(self.rfile.read(int(self.headers['content-length'])))
  print('MOCK',q['model'],[a['role'] for a in q['messages']], 'a8_first_391'in str(q['messages']), 'a8_second_397' in str(q['messages']), 'visible_result_1' in str(q['messages']))
  self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
  Server.n+=1
  if Server.n==2:
   Server.ok=all(v in str(q['messages']) for v in ['a8_first_391','a8_second_397','visible_result_1'])
  message={'role':'assistant','content':'visible_result_'+str(Server.n)}
  for delta,stop in [(message,None),({},'stop')]:
   data={'id':'msg-a8','object':'chat.completion.chunk','created':1790000000,'model':q['model'],'choices':[{'index':0,'delta':delta,'finish_reason':stop}]}
   self.wfile.write(('data: '+json.dumps(data)+'\n\n').encode())
  self.wfile.write(b'data: [DONE]\n\n')
srv=http.server.HTTPServer(('127.0.0.1',0),Server)
threading.Thread(target=srv.serve_forever,daemon=True).start()
url='http://127.0.0.1:'+str(srv.server_port)+'/v1'
env={'A8_DSH_TEST_ONLY':'isolated','HOME':str(home),'NO_PROXY':'127.0.0.1','PATH':os.environ['PATH'],'DSH_HOME':str(home/'dsh'),'DSH_PERMISSION_MODE':'read-only','DSH_TELEMETRY_DISABLED':'1','A8_RELAY_KEY':'fake-key','DEEPSEEK_BASE_URL':url,'DEEPSEEK_API_KEY':''}
patch=[{"id":"session-title-llm","disabled":True},{'id':'session-log-deepseek','config':{'enabled':False}},{'id':'llm-pi-ai','config':{'providers':{'a8':{'apiKeyEnv':'A8_RELAY_KEY','api':'openai-completions','baseURL':url,'models':[{'id':'test-m'}]}}}},{'id':'web-runtime','config':{'printUrl':False,'openBrowser':False}},{'id':'webserver','config':{'host':'127.0.0.1','port':0}},{'insert':[{'id':'a8-lab','name':'a8-lab','inject':['sessionController']}]}]
p=home/'dsh/profiles/web/cordis.patch.yml';p.parent.mkdir(parents=True);p.write_text(json.dumps(patch))
plugin=p.parent/'node_modules/a8-lab';plugin.mkdir(parents=True)
(plugin/'package.json').write_text(json.dumps({'name':'a8-lab','version':'1.0.0','type':'module','exports':'./index.js'}))
shutil.copy('plugin.js',plugin/'index.js')
proc=sp.Popen(['node',os.environ['A8_TEST_DSH'],'--profile','web','--no-open'],cwd=work,env=env,stdin=sp.DEVNULL,stdout=sp.PIPE,stderr=sp.STDOUT,text=True)
try:
 o=proc.communicate(timeout=14)[0]
except sp.TimeoutExpired:
 proc.terminate();o=proc.communicate(timeout=5)[0]
for line in o.splitlines():
 if 'token' not in line.lower() and 'http' not in line.lower() and 'cookie' not in line.lower(): print(line[:500])
print('status',proc.returncode,Server.n)

assert proc.returncode==0 and Server.n==2 and Server.ok and "LAB done" in o
