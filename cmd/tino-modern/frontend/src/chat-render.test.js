import test from 'node:test'
import assert from 'node:assert/strict'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createServer } from 'vite'

test('Conversas abre sem seleção nas duas contas', async () => {
  // Wails generates these imports later in the Windows build. React effects
  // do not run during server rendering, so no desktop calls are required.
  const server = await createServer({
    configFile:false, server:{middlewareMode:true,hmr:false,watch:null},
    optimizeDeps:{noDiscovery:true},
    plugins:[{name:'desktop-stub',
      resolveId(id){if(id.includes('wailsjs/')) return '\0desktop-stub'},
      load(id){if(id==='\0desktop-stub')return 'export default {}'}
    }]
  })
  try {
    const {default:Learning,Sources}=await server.ssrLoadModule('/src/Learning.jsx')
    assert.match(renderToStaticMarkup(React.createElement(Learning)),/Central de Aprendizado/)
    const sources=renderToStaticMarkup(React.createElement(Sources,{data:{Config:{Chats:null},Contacts:null}}))
    assert.match(sources,/90 dias/)
    assert.match(sources,/Nenhum atendimento elegível/)
    const {ChatWorkspace}=await server.ssrLoadModule('/src/App.jsx')
    for(const authenticated of [false,true]){
      const html=renderToStaticMarkup(React.createElement(ChatWorkspace,{accounts:[{id:'comercial',authenticated}]}))
      assert.match(html,/Tino Conversas/)
      assert.doesNotMatch(html,/Assumir atendimento|Liberar para IA/)
    }
  } finally {await server.close()}
})
