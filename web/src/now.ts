import { ref } from 'vue'

/** The current time, moved on every few seconds for labels like "5 menit lalu". */
export const now = ref(new Date())
setInterval(() => (now.value = new Date()), 10_000)
