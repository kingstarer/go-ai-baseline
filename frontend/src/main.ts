import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import { currentProfile, restoreSession } from './api/auth'
import DeviceDetailView from './views/DeviceDetailView.vue'
import DevicesView from './views/DevicesView.vue'
import LoginView from './views/LoginView.vue'
import ProductsView from './views/ProductsView.vue'
import ThingModelsView from './views/ThingModelsView.vue'
import './style.css'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/devices' },
    { path: '/login', name: 'login', component: LoginView },
    { path: '/products', name: 'products', component: ProductsView },
    { path: '/thing-models', name: 'thing-models', component: ThingModelsView },
    { path: '/devices', name: 'devices', component: DevicesView },
    { path: '/devices/:id', name: 'device-detail', component: DeviceDetailView, props: true },
  ],
})

const restored = restoreSession()
router.beforeEach(async (to) => {
  await restored
  if (to.name === 'login' && currentProfile.value) return { name: 'devices' }
  if (to.name !== 'login' && !currentProfile.value) return { name: 'login' }
})

createApp(App).use(router).mount('#app')
