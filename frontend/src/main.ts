import { createApp } from 'vue'
import './styles/app.css'
import App from './App.vue'
import { toast } from './lib/util'

const app = createApp(App)

// 渲染/生命周期里没被捕获的异常会让整棵组件树被卸载，界面表现就是「一片空白」。
// 这里兜住并给出可见提示，避免用户以为程序卡死。
app.config.errorHandler = (err, _instance, info) => {
  console.error('[vue]', info, err)
  const msg = err instanceof Error ? err.message : String(err)
  toast(`界面渲染出错：${msg}`, 'err', 6000)
}

window.addEventListener('unhandledrejection', (e) => {
  console.error('[promise]', e.reason)
  const msg = e.reason instanceof Error ? e.reason.message : String(e.reason)
  toast(`操作失败：${msg}`, 'err', 5000)
})

app.mount('#app')
