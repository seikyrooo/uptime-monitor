import { createApp } from 'vue'
import App from './App.vue'
import { whenSignedOut } from './api'
import { router } from './router'
import { signOut } from './store'
import './style.css'

whenSignedOut(() => {
  signOut()
  void router.replace('/masuk')
})

createApp(App).use(router).mount('#app')
