'use strict';

// The form uses the exact option keys understood by each upstream adapter.
// Only the server's compiled platform list is offered for new connections.
const channelCatalog = {
  telegram: ['Telegram 电报', [], '仅限已配对的本人私聊。更换机器人或数字 ID，请前往「Telegram 管理」。'],
  feishu: ['飞书', ['app_id','app_secret'], '在开发者后台启用长连接并订阅消息事件。来源填写用户 Open ID。'],
  lark: ['Lark 国际版飞书', ['app_id','app_secret'], '按应用的事件订阅方式配置。如使用回调，需另行安排可达地址。'],
  dingtalk: ['钉钉', ['client_id','client_secret'], '使用 Stream 模式的应用凭据。'],
  wecom: ['企业微信', ['bot_id','bot_secret'], '简易配置使用智能机器人长连接模式。自建应用回调请用高级配置。', {mode:'websocket'}],
  weixin: ['微信个人号', ['token'], '使用微信 iLink 机器人令牌，来源填写对应的用户 ID。'],
  qq: ['QQ · OneBot', ['ws_url','token'], '需另行运行 OneBot 服务，并核对地址及访问令牌。'],
  qqbot: ['QQ 官方机器人', ['app_id','app_secret'], '使用 QQ 开放平台的机器人应用凭据。'],
  yuanbao: ['腾讯元宝', ['bot_token'], '令牌格式为应用 Key、英文冒号和应用 Secret。'],
  slack: ['Slack 团队协作', ['bot_token','app_token'], '需启用 Socket Mode，分别填写机器人令牌与应用级令牌。'],
  discord: ['Discord 社区', ['token'], '使用机器人令牌并启用消息内容权限。'],
  googlechat: ['Google Chat 谷歌聊天', ['subscription','credentials_file'], '需先配置 Pub/Sub。来源格式为 users/数字ID。'],
  webex: ['Webex 网讯', ['token'], '使用机器人访问令牌。来源填写用户邮箱。'],
  matrix: ['Matrix 即时通信', ['homeserver','access_token','user_id'], '填写服务器地址、访问令牌和机器人账号。来源示例为 @本人:域名。'],
  line: ['LINE 聊天', ['channel_secret','channel_token'], '需要可供 LINE 访问的 HTTPS 回调地址。监听端口与路径可在高级配置中指定。'],
  weibo: ['新浪微博', ['app_id','app_secret'], '使用微博机器人应用凭据。'],
  max: ['MAX 即时通信', ['token'], '简易配置采用机器人令牌，回调模式请使用高级配置。'],
  cloud_web: ['云端网页桥接', ['base_url','token'], '需要自己的网关服务和共享密钥。', {transport:'websocket'}],
  tuitui: ['360 推推', ['app_id','app_secret'], '使用推推开放平台的应用凭据。'],
  'wps-xiezuo': ['WPS 协作', ['app_id','app_secret'], '使用 WPS 开放平台的应用凭据。'],
  'wps-agentspace': ['WPS 智能体空间', ['app_id','wps_sid'], '请在受信任的本机填写 WPS 连接信息。']
};

const channelFields = {
  app_id:'应用 ID', app_secret:'应用密钥', client_id:'客户端 ID', client_secret:'客户端密钥',
  bot_id:'机器人 ID', bot_secret:'机器人密钥', token:'访问令牌', bot_token:'机器人令牌',
  app_token:'应用令牌', ws_url:'WebSocket 地址', base_url:'服务根地址', homeserver:'主服务器地址',
  access_token:'访问令牌',user_id:'机器人用户 ID', channel_secret:'频道密钥',
  channel_token:'频道访问令牌',subscription:'订阅资源名',credentials_file:'服务账号凭据文件路径',wps_sid:'WPS SID'
};

async function channelRequest(Action, Channel) {
  const response = await fetch('/api', {
    method:'POST', headers:{'Content-Type':'application/json','X-A8':key},
    body:JSON.stringify({Action, Channel})
  });
  if (!response.ok) throw Error('无法访问本机控制台，请从托盘重新打开。');
  const result = await response.json();
  if (result.error) throw Error(result.error);
  return result;
}

async function renderChannels() {
  const viewEl = $('view');
  viewEl.textContent = '正在读取平台设置…';
  const data = await channelRequest('channels');
  if (current !== 11) return;
  const channels = data.channels || [];
  const platforms = [...new Set([...(data.platforms || []), ...channels.map(c=>c.Type)])];
  const label = type => channelCatalog[type]?.[0] || type;
  const configured = type => channels.find(c=>c.Type === type);
  const project = S.profiles?.find(p=>p.ID === S.selected);
  const restart = '更改将重启所有平台的连接，正在执行的任务可能中断。';
  const panel = document.createElement('div');
  viewEl.replaceChildren(panel);
  const button = (op,text,cls='') => '<button type="button" data-ch="'+op+'" class="'+cls+'">'+text+'</button>';
  const hint = '<p>启用的平台可并行使用当前项目和助手。只授权本人账号，避免在不同平台同时修改同一文件。</p>';
  const header = '<div class="box hero"><div class="eyebrow">当前配置</div><h2>'+esc(project?.Label || '尚未选择项目')+
    '</h2>'+hint+'<div class="row"><strong>'+channels.filter(c=>c.Enabled).length+
    ' 个已启用</strong><span class="status">共 '+platforms.length+' 个可选平台</span></div></div>';

  function list() {
    const rows = platforms.filter(type=>configured(type)).map(type=>{
      const c = configured(type);
      const status = c.Configured ? (c.Enabled ? '已启用' : '已停用') : '待配置';
      return '<div class="item"><div class="row"><h3>'+esc(label(type))+'</h3>'+
        '<span class="'+(c.Enabled && c.Configured?'ready':'status')+'">'+status+'</span>'+
        '<button type="button" data-ch="edit" data-type="'+esc(type)+'" class="right">管理</button></div>'+
        '<small>允许来源　'+esc(c.Users || '尚未绑定')+(c.Disabled?'　·　额外禁用　'+esc(c.Disabled):'')+'</small></div>';
    });
    const choices = platforms.filter(type=>!configured(type));
    panel.innerHTML = header + (choices.length ? box('添加平台',
      '<div class="row"><select style="flex:1" aria-label="选择平台" id="chType">'+
      choices.map(type=>'<option value="'+esc(type)+'">'+esc(label(type))+'</option>').join('')+
      '</select>'+button('add','添加','primary')+'</div>') : '')+
      box('已保存的平台','<p>这里只显示配置开关。请到运行日志检查各平台是否成功连接。</p>'+(rows.join('') || '尚未保存平台。'));
  }

  function edit(type) {
    if (!platforms.includes(type)) return;
    const c = configured(type);
    const telegram = type === 'telegram';
    const [,fields=[],info='',defaults={}] = channelCatalog[type] || [];
    const example = Object.assign({},defaults,Object.fromEntries(fields.map(k=>[k,''])));
    const simple = fields.map(k=>'<label for="ch-'+k+'">'+esc(channelFields[k])+' · '+k+
      '</label><input id="ch-'+k+'" autocomplete="off" spellcheck="false" type="'+(/secret|token|sid/.test(k)?'password':'text')+'">').join('');
    const credentials = telegram ? '' : box('连接参数',
      '<p>'+(c?.Configured?'已保存的凭据不会回显。全部留空可保留原配置。如需更换，请完整填写所有参数。':'请填写平台提供的连接信息。')+'</p>'+
      (fields.length?'<label><input type="checkbox" id="chAdvanced"> 高级配置 · JSON</label>':'')+
      '<div id="chSimple">'+simple+'</div><div id="chRaw" '+(fields.length?'hidden':'')+'>'+
      '<label for="chOptions">完整连接参数</label><textarea autocomplete="off" spellcheck="false" id="chOptions" rows="6" placeholder="'+esc(JSON.stringify(example,null,2))+'"></textarea>'+
      '<small>填写一个 JSON 对象。输入内容在本页可见，请勿分享截图。来源和命令限制请在上方单独设置。</small></div>');
    panel.innerHTML = box(esc(label(type)), '<p>'+esc(info)+'</p>'+
      '<label><input type="checkbox" id="chEnabled" '+(c?.Enabled?'checked':'')+'> 启用此平台</label>'+
      '<label for="chUsers">允许来源 · 必填</label><input id="chUsers" autocomplete="off" value="'+esc(c?.Users || (telegram?S.user:''))+
      '" '+(telegram?'readonly':'placeholder="多个具体账号 ID 用逗号分隔"')+'>'+
      '<small>'+(telegram?'此处仅可修改 Telegram 开关。':'填写平台识别的具体用户 ID，禁止使用 * 通配符。')+'</small>'+
      (telegram?'':'<label for="chDisabled">额外禁用命令 · 可选</label><input id="chDisabled" placeholder="例如 model,delete" value="'+esc(c?.Disabled)+'">'+
      '<small>用逗号分隔命令名，已有安全限制仍然生效。</small>'))+credentials+
      '<p>'+restart+'</p><div class="row">'+button('back','取消')+(c&&!telegram?button('delete','删除平台','danger'):'')+
      button('save','保存设置','primary right')+'</div>';
    panel.dataset.type = type;
    if ($('chAdvanced')) $('chAdvanced').onchange = event=>{
      $('chSimple').hidden = event.target.checked;
      $('chRaw').hidden = !event.target.checked;
    };
    window.scrollTo(0,0);
  }

  function collect(type) {
    const csv = v=>v.split(/[,，\n]/).map(x=>x.trim()).filter(Boolean).join(',');
    const Users = csv($('chUsers').value);
    const Disabled = type==='telegram'?'':csv($('chDisabled').value).replace(/(^|,)\//g,'$1');
    if (!Users || Users.includes('*')) throw Error(type==='telegram'?'请先在 Telegram 管理中绑定本人账号。':'请填写具体来源 ID，不能使用通配符。');
    let Options = '';
    if (type!=='telegram') {
      if (!$('chRaw').hidden) {
        Options = $('chOptions').value.trim();
        if (Options) {
          let parsed;
          try {parsed = JSON.parse(Options)} catch {throw Error('连接参数不是有效的 JSON，请检查双引号和逗号。')}
          if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed) || !Object.keys(parsed).length) throw Error('请填写非空 JSON 对象。');
          if ('allow_from' in parsed || 'disabled_commands' in parsed) throw Error('请在上方设置来源和禁用命令。');
        }
      } else {
        const [,fields,,defaults={}] = channelCatalog[type];
        const opts = Object.fromEntries(fields.map(k=>[k,$('ch-'+k).value.trim()]));
        if (Object.values(opts).some(Boolean)) {
          if (Object.values(opts).some(v=>!v)) throw Error('请完整填写连接参数，其他连接方式可切换到高级配置。');
          Options = JSON.stringify({...defaults,...opts});
        }
      }
      if (!Options && !configured(type)?.Configured) throw Error('请先填写连接参数。');
    }
    return {Type:type,Enabled:$('chEnabled').checked,Users,Disabled,Options};
  }

  panel.onclick = async event=>{
    const b = event.target.closest('button[data-ch]');
    if (b) event.stopPropagation();
    if (!b || busy) return;
    const op = b.dataset.ch;
    if (op==='back') {list();window.scrollTo(0,0);return}
    if (op==='add' || op==='edit') {edit(op==='add'?$('chType').value:b.dataset.type);return}
    if (!['save','delete'].includes(op)) return;
    const type = panel.dataset.type;
    if (!platforms.includes(type) || (type==='telegram' && op==='delete')) return;
    busy=true;
    b.disabled=true;
    try {
      const change = op==='save'?collect(type):{Type:type};
      const action = op==='save'?'保存':'删除';
      if (!confirm(action+'「'+label(type)+'」的设置？\n'+restart)) return;
      const r = await channelRequest(op==='save'?'channelSave':'channelDelete',change);
      panel.replaceChildren();
      toast(r.message || '平台设置已更新');
      await state();
      if (current===11) await renderChannels();
    } catch (err) {toast(err.message,true)}
    finally {busy=false;b.disabled=false}
  };
  list();
}
