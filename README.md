# uptime-monitor

Memantau situs, port, dan job terjadwal dari satu server, lalu mengirim pesan Telegram saat ada yang mati dan saat hidup lagi. Satu akun per server.

- **HTTP**: membuka URL. Berhasil kalau kode statusnya 200 sampai 399, atau sama dengan kode yang ditentukan, dan bisa juga mensyaratkan kata tertentu di halaman. Redirect diikuti sampai 5 kali dan sertifikat TLS diperiksa.
- **TCP**: hanya mencoba membuka port, misalnya database atau SSH.
- **Heartbeat**: job memanggil URL sinyalnya setiap selesai. Kalau tidak ada sinyal dalam batas tunggu, dianggap mati.

HTTP dan TCP baru dianggap mati setelah gagal beberapa kali berturut-turut (bawaannya 2), supaya satu jawaban lambat tidak langsung jadi gangguan. Semua cek berjalan dari server tempat aplikasi ini dipasang, jadi hasilnya mengikuti jaringan server itu.

Dibuat dengan Go (Fiber) dan PostgreSQL untuk API serta pengecekan, dan Vue untuk web yang disajikan nginx.

## Menjalankan

```sh
cp .env.example .env   # isi POSTGRES_PASSWORD dan JWT_SECRET
docker compose up -d --build
```

Buka http://localhost:8100 lalu buat akun.

## Notifikasi Telegram

1. Buat bot lewat [@BotFather](https://t.me/BotFather) dan simpan tokennya.
2. Kirim pesan apa saja ke bot itu, lalu buka `https://api.telegram.org/bot<token>/getUpdates` dan ambil nilai `chat.id`.
3. Isi `TELEGRAM_BOT_TOKEN` dan `TELEGRAM_CHAT_ID` di `.env`, lalu jalankan `docker compose up -d` lagi.
4. Di halaman Akun, tekan **Kirim pesan uji**.

Tanpa keduanya, aplikasi tetap memantau, hanya tidak ada pesan yang dikirim.

## Memantau layanan di komputer yang sama

Di dalam container, `localhost` berarti container itu sendiri. Pakai `host.docker.internal` sebagai gantinya, misalnya `http://host.docker.internal:3000` atau `host.docker.internal:5432`.

## Catatan

- Riwayat cek disimpan 31 hari, catatan gangguan 400 hari.
- Halaman `/status` bisa dibuka tanpa masuk. Isinya hanya layanan yang ditandai publik: nama, status, dan uptime 30 hari, tanpa alamatnya.
- Waktu di pesan Telegram mengikuti `TZ`, bawaannya `Asia/Jakarta`.
- `go test` di folder `api` butuh `TEST_DATABASE_URL` yang menunjuk ke database kosong, karena isi tabelnya dihapus setiap tes.
