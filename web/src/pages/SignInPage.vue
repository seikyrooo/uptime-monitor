<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '../api'
import { signedIn } from '../store'

const router = useRouter()
const creating = ref(false)
const form = reactive({ email: '', password: '' })
const error = ref('')
const busy = ref(false)

async function submit() {
  error.value = ''
  busy.value = true
  try {
    const out = creating.value
      ? await api.register(form.email, form.password)
      : await api.login(form.email, form.password)
    signedIn(out.email, out.token)
    await router.replace('/')
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : String(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="sign">
    <p class="mark">uptime-monitor</p>
    <h1>{{ creating ? 'Buat akun' : 'Masuk' }}</h1>
    <p class="muted">Pantau situs, port, dan job terjadwal. Kabar masuk ke Telegram saat ada yang mati.</p>

    <form @submit.prevent="submit">
      <label class="field">
        <span>Email</span>
        <input v-model="form.email" class="input" type="email" autocomplete="email" required />
      </label>
      <label class="field">
        <span>Kata sandi</span>
        <input
          v-model="form.password"
          class="input"
          type="password"
          :autocomplete="creating ? 'new-password' : 'current-password'"
          minlength="8"
          required
        />
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="button primary" :disabled="busy">{{ creating ? 'Buat akun' : 'Masuk' }}</button>
    </form>

    <p class="muted switch">
      <template v-if="creating">Sudah punya akun?</template>
      <template v-else>Belum punya akun?</template>
      <button type="button" class="link" @click="(creating = !creating, error = '')">
        {{ creating ? 'Masuk' : 'Buat akun' }}
      </button>
    </p>
    <p v-if="creating" class="muted small">Satu akun saja per server: aplikasi ini untuk satu orang.</p>
  </main>
</template>

<style scoped>
.sign {
  display: grid;
  gap: 10px;
  width: min(100%, 380px);
  margin: 0 auto;
  padding: 12vh 20px 48px;
}

.mark {
  margin-bottom: 28px;
  font-weight: 600;
  letter-spacing: -0.03em;
}

form {
  display: grid;
  gap: 14px;
  margin-top: 18px;
}

form .button {
  justify-content: center;
}

.switch {
  margin-top: 8px;
}

.link {
  padding: 0;
  border: 0;
  background: none;
  color: var(--text);
  text-decoration: underline;
  text-underline-offset: 3px;
  cursor: pointer;
}
</style>
