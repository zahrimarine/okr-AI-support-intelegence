# AI-Assisted Operational Analytics — execution brief

Sumber: [chat perumusan OKR](https://chatgpt.com/share/6ad003e5-a3f8-83ec-801c-b076cca084ff) dan klarifikasi terbaru pemilik OKR. Target pengerjaan lima hari adalah Ruler 1 sampai 3.

## Teks OKR resmi

**Key Result**  
Explore AI-Assisted Operational Intelligence

**Description**  
Create suggestions based on AI for operations

1. **Ruler 1:** Understand AI Approaches for Operational Intelligence
2. **Ruler 2:** Design and Validate a Production-like Operational Data Foundation
3. **Ruler 3:** Implement AI-Assisted Operational Decision Support Using Multiple Parameters
4. **Ruler 4:** Validate AI-Assisted Operational Decision Support Using Multiple Parameters (accuracy: 90%)
5. **Ruler 5:** Establish a Production-Ready Foundation for AI-Assisted Operational Investigation

## Tujuan dan batasan

**Working objective dari chat:** Explore and validate AI-assisted anomaly detection, prediction, and contextual decision support to improve how operational data can be analyzed and used for future system development.

- Jenis pekerjaan: riset dan proof of concept (PoC), dengan hasil yang bisa didemokan; bukan implementasi produksi penuh.
- Cakupan lima hari mencakup satu dashboard Vessel Daily Log. Shipment leg, downtime, Purchase Order, dan Sounding Report menyediakan konteks untuk penilaian.
- Data awal: sintetis, tetapi struktur, hubungan, distribusi, dan alurnya harus menyerupai operasi nyata. Label anomali dan nilai aktual disimpan sebagai *ground truth* untuk evaluasi.
- Ruler 4 dan 5 adalah tahap lanjutan setelah demo Ruler 3.

## Rekomendasi cakupan demo

1. **Prioritas utama — anomali konsumsi dan saran pengecekan.** Gunakan konsumsi antarlog, ROB, durasi, kondisi ballast/laden, aktivitas dan downtime, target leg, serta pengisian aktual. Backend menyiapkan nilai dan konteks. LLM menilai kasus dan mengembalikan status, bukti yang merujuk ke sinyal, serta langkah pemeriksaan untuk operator. Bandingkan riwayat kapal sendiri dengan kapal sekelas pada rute searah dan muatan sepadan. Perlihatkan dua kasus dengan konsumsi identik yang memerlukan arah investigasi berbeda.
2. **Prioritas berikutnya — risiko cadangan BBM.** Backend menghitung estimasi waktu menuju batas cadangan dari ROB dan laju konsumsi. LLM mempertimbangkan estimasi itu, ETA ke titik pengisian, serta status PO untuk menyarankan menyiapkan PO, mengecek kelayakan transfer in, atau memverifikasi data. ETA dan batas cadangan boleh berupa input skenario yang ditampilkan di demo.
3. **Tahap berikutnya — anomali frekuensi PO atau transfer in dan penjadwalan otomatis.** Frekuensi bisa ditampilkan sebagai konteks demo. Penilaian frekuensi perlu histori leg yang sebanding, sementara penjadwalan perlu data titik pengisian, ketersediaan, dan waktu pengadaan.

Bukti penggunaan beberapa sinyal adalah dua kasus dengan konsumsi aktual sama dan konteks berbeda yang menghasilkan penilaian serta tindakan yang sesuai. Satu kasus dengan sinyal penting yang hilang harus menghasilkan saran pengecekan data. Simpan hasil yang diharapkan di luar input LLM.

## Definisi hasil per KR

| Ruler | Interpretasi hasil yang harus ditunjukkan | Bukti utama |
| --- | --- | --- |
| 1 — Understand | Tentukan masalah BBM yang ingin dijawab dan pahami peran perhitungan, estimasi, serta LLM dalam penilaian kasus. | Definisi use case, peta sinyal, dan alasan pemilihan pendekatan. |
| 2 — Data Foundation | Struktur dan alur data yang menyerupai operasi nyata dirancang serta divalidasi; data sintetis dan *ground truth* tersedia. | Skema, generator, pemeriksaan kualitas data, katalog skenario. |
| 3 — Implement | Dashboard menerima sinyal Vessel Daily Log dan data terkait. **LLM menilai anomali atau risiko dengan mempertimbangkan beberapa sinyal bersama**, lalu menghasilkan alasan yang merujuk ke data dan rekomendasi. | Demo ujung ke ujung dengan panggilan LLM nyata, sinyal yang dipakai, dan penilaian yang berubah ketika konteks operasional berubah. |
| 4 — Validate (90%) | Hasil decision support, anomali, dan prediksi divalidasi pada kondisi operasional yang didefinisikan. Arti dan cakupan **accuracy 90%** harus dinyatakan sebelum uji akhir. | Set uji terkunci, metrik per tugas/modul/skenario, analisis kesalahan, batasan model. |
| 5 — Production Ready | Fondasi untuk adopsi produksi dan investigasi bertahap dirancang serta diuji sesuai cakupan yang disepakati. | Arsitektur, strategi deployment/monitoring/keamanan, PoC investigasi, roadmap. |

## Rencana lima hari

1. Dokumentasikan pendekatan dan pilih skenario demo BBM. Tetapkan sinyal yang tersedia pada waktu penilaian.
2. Siapkan data sintetis dengan relasi leg, log berurutan, downtime, PO dan sounding report. Periksa urutan waktu, satuan, dan rekonsiliasi BBM. Simpan hasil yang diharapkan di luar input LLM.
3. Hitung konsumsi antarlog, ringkasan downtime, pengisian aktual, dan estimasi waktu mencapai batas cadangan. Panggil LLM dengan sinyal tersebut, kondisi ballast/laden, serta ETA bila tersedia. Minta status, bukti, dan tindakan yang disarankan.
4. Tampilkan hasil di dashboard per kapal dan leg. Sertakan tren sisa BBM, warning, dan saran pengecekan PO atau transfer in.
5. Jalankan kasus normal, anomali, dan data kurang. Ubah konteks pada kasus dengan konsumsi aktual yang sama untuk menunjukkan bahwa LLM mempertimbangkan sinyal lain. Simpan contoh input dan output demo.

## Prinsip evaluasi

- **Deteksi anomali:** laporkan precision, recall, F1, dan false positive rate. Accuracy keseluruhan dapat menipu pada data dengan anomali yang jarang.
- **Prediksi nilai numerik:** laporkan MAE dan RMSE; gunakan MAPE hanya bila nilai aktual tidak nol atau mendekati nol. Tetapkan satuan dan horizon prediksi sejak awal.
- **LLM/rekomendasi:** evaluasi terpisah untuk ketepatan kesimpulan, relevansi, keterikatan pada bukti (*groundedness*), konsistensi, dan klaim yang tidak didukung. Jangan mencampur skor LLM dengan metrik model ML.
- Pisahkan data train, validation, dan test menurut waktu atau entitas yang relevan. Kunci test set sebelum tuning. Hindari kebocoran dari label anomali, fitur turunan masa depan, atau pola generator yang terlalu mudah dikenali.
- Skenario minimal: normal, anomali jelas, anomali halus, anomali multi-sinyal, noise, data hilang, dan perubahan pola operasi. Ukur juga kinerja per modul/skenario.
- **Accuracy 90% adalah target resmi Ruler 4**, tetapi belum memiliki definisi teknis yang cukup untuk diuji. Sebelum evaluasi akhir, tetapkan apakah angka ini merujuk pada keputusan/rekomendasi yang benar pada skenario terlabel, atau metrik tugas lain, serta tentukan denominator, pembobotan, dan ambang lulus per modul. Angka contoh dalam chat (precision ≥90%, recall ≥85%, F1 ≥87%, MAPE ≤10%) bukan target resmi tambahan.
- Hasil pada data sintetis membuktikan kemampuan PoC pada skenario yang didefinisikan; hasil itu belum membuktikan kinerja pada data produksi.

## Langkah awal Ruler 1

1. Pilih keputusan operasional BBM yang ingin dibantu pada Vessel Daily Log.
2. Petakan alur kerja, interval antarlog, entitas, kolom, frekuensi, dan hubungan antar data.
3. Rumuskan satu pertanyaan deteksi anomali dan satu target prediksi yang memiliki nilai bisnis jelas.
4. Tentukan apa yang dianggap normal/anomali, biaya false positive dan false negative, serta horizon prediksi.
5. Daftar sinyal yang tersedia saat inferensi dan yang hanya diketahui setelah kejadian; ini akan mencegah kebocoran data.
6. Buat spesifikasi generator data sintetis dan skenario uji yang mengikuti pola operasional tersebut.
7. Sepakati metrik, baseline, pembagian data, dan format demo sebelum membangun model yang lebih kompleks.

## Informasi yang masih dibutuhkan

- Pemilik proses serta contoh alur pengadaan dan transfer BBM.
- Masalah bisnis yang paling mahal/sering muncul dan tindakan yang akan diambil dari hasil AI.
- Definisi metrik serta satuannya, contoh rentang normal, keterkaitan antar parameter, dan pola historis.
- Ketersediaan skema atau contoh data yang sudah disamarkan; data riil tidak diperlukan untuk langkah awal.
- Definisi operasional “accuracy 90%” pada Ruler 4: keluaran yang dinilai, unit kasus, ground truth, dan apakah harus tercapai pada setiap modul.
- Batasan teknis untuk PoC: lingkungan kerja, bahasa/framework, kebijakan model lokal atau cloud, dan batasan penggunaan data.

Vessel Daily Log adalah cakupan PoC. [Peta awal skema](BARGING_SCHEMA_MAP.md) mencatat temuan historis dari dump SQL. Relasi Daily Log V2 dengan downtime, PO, dan Sounding Report telah ditemukan di source code Barging.
