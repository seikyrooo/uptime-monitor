<script setup lang="ts">
import { LogOut, Send } from 'lucide-vue-next'
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '../api'
import { signedIn, signOut, store } from '../store'

const router = useRouter()
const form = reactive({ current: '', password: '' })
const message = ref('')
const error = ref('')
const busy = ref(false)

async function change() {
  message.value = ''
  error.value = ''
  if (form.password.length < 8) {
    error.value = 'Kata sandi baru minimal 8 karakter.'
    return
  }
  busy.value = true
  try {
    const out = await api.changePassword(form.current, form.password)
    signedIn(out.email, out.token)
    store.loaded = true
    Object.assign(form, { current: '', password: '' })
    message.value = 'Kata sandi diganti. Perangkat lain perlu masuk lagi.'
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

const telegram = reactive({ busy: false, error: '', message: '' })
async function testTelegram() {
  Object.assign(telegram, { busy: true, error: '', message: '' })
  try {
    await api.testTelegram()
    telegram.message = 'Terkirim. Cek chat-nya di Telegram.'
  } catch (e) {
    telegram.error = e instanceof ApiError ? e.message : String(e)
  } finally {
    telegram.busy = false
  }
}

function leave() {
  signOut()
  void router.push('/masuk')
}
</script>

<template>
  <main class="page">
    <h1>Akun</h1>
    <p class="muted">Masuk sebagai {{ store.email }}</p>

    <section class="box">
      <h2>Notifikasi Telegram</h2>
      <template v-if="store.telegram">
        <p class="muted">
          Pesan dikirim saat layanan mati dan saat hidup lagi. Bot dan chat-nya diatur di server.
        </p>
        <div>
          <button type="button" class="button" :disabled="telegram.busy" @click="testTelegram">
            <Send :size="16" aria-hidden="true" /> Kirim pesan uji
          </button>
        </div>
        <p v-if="telegram.error" class="error" role="alert">{{ telegram.error }}</p>
        <p v-if="telegram.message" role="status">{{ telegram.message }}</p>
      </template>
      <p v-else class="muted">
        Belum diatur. Isi <code>TELEGRAM_BOT_TOKEN</code> dan <code>TELEGRAM_CHAT_ID</code> di
        <code>.env</code> server, lalu jalankan ulang. Tanpa itu, status tetap terlihat di sini tapi tidak ada
        pesan yang dikirim.
      </p>
    </section>

    <form class="box" @submit.prevent="change">
      <h2>Ganti kata sandi</h2>
      <p class="muted">Perangkat lain yang masuk dengan akun ini akan keluar.</p>
      <label class="field">
        <span>Kata sandi sekarang</span>
        <input v-model="form.current" class="input" type="password" autocomplete="current-password" required />
      </label>
      <label class="field">
        <span>Kata sandi baru</span>
        <input v-model="form.password" class="input" type="password" autocomplete="new-password" minlength="8" required />
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="message" role="status">{{ message }}</p>
      <div>
        <button class="button primary" :disabled="busy">Ganti kata sandi</button>
      </div>
    </form>

    <button type="button" class="button out" @click="leave">
      <LogOut :size="16" aria-hidden="true" /> Keluar
    </button>
  </main>
</template>

<style scoped>
h1 {
  margin-bottom: 4px;
}

.box {
  display: grid;
  gap: 14px;
  max-width: 440px;
  margin-top: 32px;
}

section.box {
  max-width: 560px;
}

.box h2 + p {
  margin-top: -8px;
}

code {
  font-family: var(--mono);
  font-size: 0.88em;
}

.out {
  margin-top: 40px;
}
</style>
