import {randomUUID} from 'node:crypto'
import assert from 'node:assert/strict'
const out=(...a)=>console.log('LAB',...a)
export function apply(ctx){
 if(process.env.A8_DSH_TEST_ONLY!=='isolated') return
 out('applied')
 setTimeout(()=>run(ctx).then(()=>{out('done');process.exit(0)}).catch(e=>{out('failed',e.stack);process.exit(1)}),900)
}
async function run(ctx) {
 const sc=ctx.sessionController
 const {sessionId}=await sc.create({cwd:process.cwd()})
 out('created',sessionId)
 await sc.selectModel({sessionId,provider:'a8',model:'test-m'})
 const sig=AbortSignal.timeout(10000)
 const id={sessionId,kind:'session'}
 const first=await sc.resolveAgent(sessionId)
 assert.ok(first.agent)
 const tx=async(label,text)=>{
    const {accepted}=await sc.prompt({sessionId,requestId:randomUUID(),content:[{type:'text',text}],mode:'queue'},sig)
    out(label,'accepted',accepted);assert.equal(accepted,true)
 }
 let ready=0
 async function watch(label){
   let ends=0,answers=0,asked=false,live=0
   for await(const frame of sc.follow({address:id,assistantStream:true},sig)){
     if(frame.type==='snapshot') {out(label,'watching');if(++ready===2)await tx('client1','a8_first_391')}
     if(frame.type==='assistant-stream') {
        live++
        if(label==='client2'&&!asked&&JSON.stringify(frame).includes('visible_result_1')){
          asked=true;assert.equal(ends,0)
          await tx('client2','a8_second_397')
        }
     }
     if(frame.event?.type==='assistant/message') {
       answers++
       assert.ok(JSON.stringify(frame.event).includes('visible_result_'+answers))
       out(label,'confirmed-message',answers)
     }
     if(frame.event?.type==='turn/end'&& ++ends===2) {
        assert.equal(answers,2);assert.ok(live>0)
        out(label,'finished',ends,'stream frames',live);return
     }
   }
   throw Error('unexpected end')
 }
 await Promise.all([watch('client1'), watch('client2')])
 assert.equal(first.agent,(await sc.resolveAgent(sessionId)).agent)
 out('same-agent',true)
}
