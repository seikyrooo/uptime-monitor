<script setup lang="ts">
import { Plus } from 'lucide-vue-next'
import { watch } from 'vue'
import { useRoute } from 'vue-router'
import { follow, load, store } from './store'

const route = useRoute()

// Every page behind the sign-in needs the monitors, loaded once and then
// kept up to date.
watch(
  () => route.matched.length > 0 && !route.meta.open,
  (needed) => {
    if (!needed) return
    if (!store.loaded) void load()
    follow()
  },
  { immediate: true },
)
</script>

<template>
  <header v-if="route.matched.length && !route.meta.open" class="top">
    <nav>
      <RouterLink to="/" class="mark">uptime-monitor</RouterLink>
      <RouterLink to="/" class="link">Layanan</RouterLink>
      <RouterLink to="/status" class="link">Status publik</RouterLink>
      <RouterLink to="/akun" class="link">Akun</RouterLink>
    </nav>
    <RouterLink to="/baru" class="button primary add" aria-label="Tambah layanan">
      <Plus :size="18" aria-hidden="true" />
      <span class="label">Tambah layanan</span>
    </RouterLink>
  </header>
  <p v-if="store.error && !route.meta.open" class="page error" role="alert">
    {{ store.error }}
    <button class="button quiet" @click="load">Coba lagi</button>
  </p>
  <RouterView v-else />
</template>

<style scoped>
.top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: min(100%, 960px);
  margin: 0 auto;
  padding: 14px 20px;
  border-bottom: 1px solid var(--line);
}

nav {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  overflow-x: auto;
  scrollbar-width: none;
}

.mark {
  margin-right: 14px;
  font-weight: 600;
  letter-spacing: -0.02em;
  text-decoration: none;
  white-space: nowrap;
}

.link {
  padding: 6px 10px;
  border-radius: 6px;
  color: var(--muted);
  text-decoration: none;
  white-space: nowrap;
}

.link:hover {
  color: var(--text);
}

.link.router-exact-active {
  color: var(--text);
  background: var(--raised);
}

@media (max-width: 640px) {
  .top {
    padding: 12px 16px;
  }

  .mark,
  .label {
    display: none;
  }

  .link {
    padding: 6px 8px;
  }

  .add {
    width: 38px;
    padding: 0;
    justify-content: center;
  }
}
</style>
