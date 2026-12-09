# Vessel Daily Log — PoC dukungan keputusan BBM

**Key Result** — Explore AI-Assisted Operational Intelligence  
**Description** — Create suggestions based on AI for operations

Dashboard **Arus** membaca data Vessel Daily Log dari database PostgreSQL lokal `barging`, schema `public`. Backend Go merekonsiliasi BBM, membentuk pembanding historis dan menghitung waktu menuju cadangan. Model yang dipilih di UI menilai bukti untuk leg terpilih dan menyarankan pemeriksaan. Lihat [hasil Ruler 1](KR1_DISCOVERY.md) dan [rencana lima hari](OKR_EXECUTION.md).

## Menjalankan dashboard di Mac

1. Siapkan Go 1.27+, PostgreSQL lokal, dan `psql`. Schema `public` pada database `barging` harus memuat tabel Barging V2. Role seeder memerlukan izin baca/tulis di tabel operasional lokal dan izin membuat dua tabel penanda di public. UI disajikan oleh Go dan bisa berjalan tanpa Node.js.
2. Data demo pada laptop ini sudah dimuat. Untuk instalasi baru atau mengulang seed, jalankan perintah berikut dari direktori proyek.

   ```sh
   psql -X -h 127.0.0.1 -d barging -v ON_ERROR_STOP=1 -f db/public_seed.sql
   ```

3. Jalankan PostgreSQL dan Ollama. Untuk Mac yang belum memiliki Ollama, pasang dengan `brew install ollama`. Jalankan perintah pertama dalam satu terminal. Jalankan perintah kedua di terminal lain jika ingin memakai Qwen.

   ```sh
   ollama serve
   ```

   ```sh
   ollama pull qwen3:4b-instruct
   ```

4. Dari direktori proyek, jalankan `./start.sh` lalu buka [dashboard lokal](http://127.0.0.1:8787). Jika ada proses yang sudah melayani port tersebut, buka URL yang ada. Untuk instance kedua, gunakan `DASHBOARD_PORT=8788 ./start.sh` lalu buka port 8788. Bila memakai `.env.local`, pengaturan di file itu berlaku lebih dahulu.
5. Pilih kapal dan trip. Pilihan trip dikelompokkan menjadi Simulasi OKR dan Historis Barging. Tab Hasil trip merangkum kualitas log, penyimpangan konsumsi dan proyeksi pengisian. Tombol Periksa log membuka Data penunjang pada log sumber. Pada **Analisis AI**, pilih **Lokal**, lalu pilih model Ollama. Klik **Uji koneksi** untuk meminta respons pendek dari model. Klik **Jalankan analisis** untuk mengirim ringkasan bukti. Setelah mengunduh model lain, klik **Muat ulang data** agar model muncul di daftar. Tombol itu juga membaca kembali data PostgreSQL.

## Mengaktifkan pilihan Online

Default online memakai Groq dan model `llama-3.3-70b-versatile`. Gunakan API key milik Anda dari [Groq Console](https://console.groq.com/keys). Konfigurasi ada di proses Go. Browser hanya menerima nama model dan status konfigurasi.

```sh
cp -n .env.example .env.local
chmod 600 .env.local
```

Buka `.env.local` di editor lokal, isi `ONLINE_API_KEY` dan aktifkan barisnya. Atur `DASHBOARD_PORT=8788` bila dashboard sebelumnya masih berjalan di 8787. Jalankan `./start.sh`, buka port yang dipilih, pilih **Online**, lalu **Uji koneksi**. Saat menekan **Jalankan analisis**, backend mengirim bukti leg terpilih beserta ringkasan histori ke endpoint tersebut. Perpindahan provider terjadi saat pengguna memilihnya. File `.env.local` dikecualikan dari Git.

Provider HTTPS lain dapat dipakai jika mendukung `POST /chat/completions`, Bearer API key dan JSON object mode. Atur `ONLINE_BASE_URL` sampai prefix API, `ONLINE_MODEL`, dan `ONLINE_API_KEY` untuk provider yang sama. Untuk mengganti koneksi PostgreSQL gunakan `DATABASE_URL` dengan host, port, nama role, dan database lokal. Jalankan ulang server setelah perubahan. [Kompatibilitas API Groq](https://console.groq.com/docs/openai)

## Alur dan uji demo

UI memanggil `GET /api/dashboard` untuk hasil SQL dan perhitungan Go. `GET /api/local-models` membaca katalog Ollama. `POST /api/connection` menguji inferensi tanpa data perjalanan. `POST /api/analysis` membaca ulang leg dari database, menyusun bukti, dan meneruskan ke model terpilih. Go menyusun opsi tindakan yang memenuhi prasyarat data. LLM membaca bukti dan memilih ID tindakan yang diprioritaskan. Backend mencocokkan ID dengan status, alasan numerik, dan dua atau lebih kelompok bukti pendukung. Pendekatan ini membatasi klaim bebas model kecil. Operator memeriksa rekomendasi akhir.

Dashboard menampilkan log historis yang memiliki leg dan kedua ID port, serta simulasi dari tiga kapal. Pilihan **Log yang diperiksa** membaca ulang bukti sampai log yang dipilih. Grafik menampilkan seluruh trip sebagai konteks retrospektif. Buka tabel di bawah grafik untuk menelusuri ID log, leg, shipment, serta PO atau transfer yang mengubah saldo.

## Struktur data dan cara mengulang evaluasi

Sumber aktif adalah tabel bisnis `public.shipment_legs → shipment_legs_items` dan `public.daily_logs → daily_log_items`. Header daily log terhubung ke trip. Log item terhubung ke header, leg item dan daftar ID shipment. Downtime, sounding dan item PO terhubung ke log item. Nama port dan kapal berasal dari `port_profiles` dan `vessel_profiles`.

| Kapal (ID public) | Log item asal aktif, semua jenis | Log asal tertaut PO / sounding | Trip simulasi | Leg item | Log item simulasi |
| --- | ---: | ---: | ---: | ---: | ---: |
| TB. Beruang 2002 Migration (317) | 126 | 4 / 2 | 30 | 114 | 1.050 |
| TB. As Jaya 2 Migration (320) | 42 | 4 / 2 | 30 | 107 | 1.019 |
| TB. Maju 2004 (390) | 104 | 3 / 17 | 30 | 109 | 1.089 |

**Pembentukan data.** Seeder memilih sambungan port searah yang pernah dipakai kapal tersebut. Setiap leg menyimpan ID leg donor. Jarak dan target diambil dari donor yang mempunyai kedua port dan target positif. Pola sumber kapal membantu menentukan waktu log dan pengisian. Profil akhir BBM di `db/public_fuel_profile.sql` memakai target liter per jam dari leg donor untuk jam operasi dan standar AE kapal untuk downtime. Rasio normal bervariasi menurut muatan dan interval (sekitar ±5%). Jumlah liter setiap penerimaan mengisi kembali BBM yang terpakai sejak penerimaan sebelumnya, dibulatkan ke ratusan liter. Saldo berlanjut antar-leg dan antar-trip. Satu skenario membagi volume pengisian antara dua penerimaan berurutan sehingga hanya satu log memperkirakan cadangan tercapai sebelum tiba. Lama tiap interval, variasi konsumsi, downtime, kapan pengisian terjadi, dan muatan per arah merupakan simulasi. Asumsi cadangan adalah 18% median ROB, dibulatkan ke ratusan liter. ETA memakai sisa durasi target leg dengan asumsi tujuan dapat menjadi titik isi. Lead time PO 6 jam dan transfer 2 jam adalah parameter demo. Biaya PO tidak dimodelkan.

**Jejak data.** Trip dan shipment tambahan memiliki awalan `OKR-SIM-`. Tabel `public.ai_okr_public_trips` memuat identitas batch. `public.ai_okr_public_legs` menyimpan donor, muatan simulasi dan cadangan. Master kapal serta port menggunakan ID yang sudah ada. Shipment baru untuk leg bermuatan memakai port dan kapal yang sesuai. Pada leg ballast, daftar shipment kosong. Periode simulasi dimulai 900 hari sebelum log asal pertama masing-masing kapal dan selesai sebelum periode asli. Seeder berjalan dalam satu transaksi dengan advisory lock. Menjalankan kembali batch lengkap mempertahankan ID dan jumlah baris.

**Penilaian algoritma.** Konsumsi interval = ROB awal + penerimaan PO + transfer masuk − transfer keluar − ROB akhir. Usage menjadi bukti rekonsiliasi. Konsumsi ekspektasi menggabungkan jam operasi dan downtime dengan target masing-masing. Pembanding kapal sendiri memakai leg sebelumnya pada rute, muatan, dan asal data yang sama dalam 90 hari. Median dan IQR merangkum perbedaan. Perbandingan antarkapal memerlukan dua kapal pembanding yang sekelas pada rute dan periode yang sesuai. Pada dataset ini ketiga jaringan rute berbeda. Kondisi muatan dan kebijakan cadangan historis yang belum terkonfirmasi ditampilkan sebagai data kurang. Akurasi operasional membutuhkan evaluasi pada log riil yang dilabeli terpisah.

**Contoh lokal setelah kalibrasi.** Pilih TB. Maju 2004 → Trip #634 untuk melihat trip simulasi tanpa temuan. Pada kapal yang sama, Trip #635 memiliki satu interval konsumsi 35% di atas target. Dari 90 trip sintetis, 86 tanpa temuan di ringkasan dashboard. Lima log yang ditandai tersebar di empat trip. ID berikut berasal dari database lokal saat dievaluasi.

| Kapal | Trip | Log item | Temuan pada dashboard |
| --- | ---: | ---: | --- |
| TB. Beruang 2002 Migration | 575 | 9208 | Konsumsi 42% di atas target |
| TB. Maju 2004 | 635 | 11290 | Konsumsi 35% di atas target |
| TB. As Jaya 2 Migration | 605 | 10211 | Konsumsi 28% di bawah target |
| TB. As Jaya 2 Migration | 605 | 10234 | Cadangan diperkirakan tercapai 17 menit sebelum tiba |
| TB. As Jaya 2 Migration | 604 | 10183 | Sounding Usage 1.013,70 L, rekonsiliasi saldo 750,89 L |

**Contoh downtime.** Hasil trip menampilkan Pengaruh downtime dan daftar log untuk membuka bukti per interval. Seeder menambahkan tiga contoh pada trip indeks 28, lalu menghitung ulang konsumsi, saldo yang berlanjut, dan volume penerimaan agar neraca BBM konsisten. Menjalankan ulang seeder mempertahankan tiga contoh tersebut.

| Kapal | Trip | Log item | Downtime | Ekspektasi seluruh interval operasi | Ekspektasi setelah downtime | Aktual |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| TB. Beruang 2002 Migration | 573 | 9157 | 5,634 jam | 156,50 L | 90,77 L | 93,22 L |
| TB. As Jaya 2 Migration | 603 | 10151 | 4,836 jam | 1.197,49 L | 508,01 L | 524,77 L |
| TB. Maju 2004 | 633 | 11220 | 6 jam | 1.242 L | 552 L | 573,53 L |

Pada log 11220, interval berlangsung 10,35 jam. Jam operasi 4,35 × 120 L/jam dan downtime 6 × 5 L/jam menghasilkan ekspektasi 552 L. Konsumsi aktual 573,53 L berada sekitar 3,9% di atas ekspektasi. Perbandingan seluruh interval operasi adalah perhitungan hipotetis dengan durasi interval yang sama. Durasi downtime masuk ke penyesuaian ekspektasi dan seleksi histori sebanding. Alasan downtime ditampilkan sebagai konteks bagi LLM dan operator.

**Sinyal aktif.** Ringkasan sinyal tersedia pada Hasil trip. Saldo dan transaksi diterima membentuk konsumsi aktual. Target liter dan durasi leg membentuk target per jam. Downtime memisahkan jam operasi dan standby. Arah rute, muatan dan porsi downtime menyaring pembanding. Median dan IQR histori kapal sendiri serta kapal sekelas menghasilkan ambang historis. Frekuensi PO/transfer dibandingkan pada waktu observasi sebanding. ROB, cadangan, laju interval, ETA, dan lead time menghasilkan proyeksi pengisian. Sounding Usage, satuan, saldo, dan waktu memvalidasi kualitas masukan. LLM menerima ringkasan ini dan memilih prioritas tindakan yang memenuhi prasyarat data.

ETA simulasi memakai sisa durasi target leg. Proyeksi ke cadangan meneruskan laju pemakaian interval terakhir, sehingga interval dengan downtime panjang dapat memperpanjang estimasi ketahanan BBM. Target downtime memakai standar AE dan asumsi mesin utama berhenti.

Untuk memeriksa kembali struktur, saldo liter, hubungan shipment, serta rentang downtime:

```sh
psql -X -h 127.0.0.1 -d barging -f db/public_verify.sql
psql -X -h 127.0.0.1 -qAt -v ON_ERROR_STOP=1 -d barging -f db/public_intervals.sql | go run ./cmd/dailylog
go test ./...
```

Hasil 18 skenario L01–L18 pada [catatan evaluasi sebelumnya](DEMO_RESULTS.md) berasal dari fixture terpisah. Fixture tersebut masih bisa dievaluasi melalui CLI menggunakan `db/latest_intervals.sql`.
