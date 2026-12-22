// 用独立进程模拟 CLI 的落盘和部分失败。
export const shim = `#!/usr/bin/env node
const fs=require('node:fs'), {join}=require('node:path')
const root=process.env.CODEX_HOME
const config=join(root,'config.toml')
const cache=join(root,'plugins/cache/specrune-local/specrune')
const [plugin,cmd,key,source]=process.argv.slice(2)
if(plugin!=='plugin')process.exit(1)
let out
if(cmd==='marketplace' && key==='add'){
  const current=fs.existsSync(config) ? fs.readFileSync(config,'utf8'):''
  const prefix=current ? current.replaceAll('\\r\\n','\\n').replace(/\\n?$/, '\\n\\n') : ''
  if(!current.includes('marketplaces.specrune-local'))fs.writeFileSync(config,prefix+'[marketplaces.specrune-local]\\nsource_type = "local"\\nsource = '+JSON.stringify(source)+'\\n')
  out={marketplaceName:'specrune-local',installedRoot:source}
}else if(cmd==='marketplace' && key==='remove'){
  fs.writeFileSync(config,fs.readFileSync(config,'utf8').split('[marketplaces.specrune-local]')[0])
  out={marketplaceName:'specrune-local'}
}else{
  fs.rmSync(cache,{recursive:true,force:true})
  const current=fs.readFileSync(config,'utf8').split('[plugins."specrune@specrune-local"]')[0]
  fs.writeFileSync(config,current)
  if(cmd==='add'){
    const from=join(root,'specrune-marketplace/plugins/specrune')
    const version=JSON.parse(fs.readFileSync(join(from,'.codex-plugin/plugin.json'))).version
    fs.cpSync(from,join(cache,version),{recursive:true})
    fs.appendFileSync(config,'[plugins."'+key+'"]\\nenabled = true\\n')
    out={pluginId:key,version}
  }else if(cmd==='remove'){out={pluginId:key}}
  else process.exit(2)
}
const fail=join(root,'fail-'+cmd)
if(fs.existsSync(fail)){
  fs.appendFileSync(config,fs.readFileSync(fail))
  process.exit(3)
}
console.log(JSON.stringify(out))
`;
