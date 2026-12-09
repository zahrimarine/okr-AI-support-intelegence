# Ruler 1 — use case dan data discovery

Lembar kerja PoC Vessel Daily Log. `TBD` menandai hal yang masih perlu ditetapkan.

## Hasil Ruler 1

**Pertanyaan utama** — Apakah konsumsi BBM antarlog wajar untuk kondisi leg ini, dan apa yang sebaiknya diperiksa operator?

**Pertanyaan tambahan** — Kapan ROB diperkirakan mencapai batas cadangan, dan apakah informasi yang tersedia mendukung persiapan PO atau pengecekan opsi transfer in?

### Urutan belajar dan pendekatan yang dipilih

| Urutan | Pelajari | Terapkan pada Daily Log |
| --- | --- | --- |
| 1 | Data berurutan dan rekonsiliasi saldo | Urutkan log per leg. Hitung `ROB sebelumnya + BBM diterima + transfer in − transfer out − ROB sekarang`. Latih penanganan data kosong, satuan, dan transaksi tercatat ganda. |
| 2 | Pembanding dengan konteks dan selisih | Hitung BBM yang diperkirakan dari jam operasi dan downtime, dengan target untuk leg ballast/laden yang sesuai. Bandingkan dengan konsumsi aktual dan kirim keduanya ke LLM sebagai bukti. |
| 3 | Proyeksi linear sederhana | Estimasi jam menuju cadangan dengan `(ROB − cadangan) / laju konsumsi`. Bandingkan dengan ETA ke titik pengisian. Nilai ini memakai interval terakhir, sehingga cepat berubah bila aktivitas berganti. |
| 4 | Prompt yang berbasis bukti dan output terstruktur | Beri LLM fakta dan konteks. Minta status `wajar`, `perlu_ditinjau`, atau `data_kurang`, bukti yang merujuk ke kolom input, serta saran tindakan dan alasan. Uji dengan konsumsi sama tetapi konteks berbeda. |

PoC memakai dua pembanding historis untuk rasio aktual terhadap ekspektasi interval. Median per leg mewakili riwayat kapal sendiri. Untuk kapal lain sekelas yang melewati rute searah, median dihitung per leg lalu per kapal. Kuartil menunjukkan variasi, sementara jumlah leg dan kapal menunjukkan luas bukti. Dua kasus dengan konsumsi identik tetapi pola kapal pembanding berbeda dijelaskan di [panduan demo](README.md#cara-membaca-bukti-historis).

Asumsi awal demo menganggap waktu di luar downtime sebagai waktu operasi yang memakai laju target pelayaran dan waktu downtime memakai laju target siaga. Konfirmasi jenis aktivitas serta ambang cadangan dengan pemilik proses sebelum memakai estimasi pada data operasional.

## Vessel Daily Log

| Pertanyaan | Jawaban |
| --- | --- |
| Nama modul dan fungsi bisnis | Vessel Daily Log untuk pencatatan aktual kapal per perjalanan |
| Alur dari input sampai keputusan operasional | Leg dan target → log aktual berurutan → konsumsi, downtime, dan transaksi BBM → penilaian LLM → rekomendasi di dashboard |
| Unit observasi | Interval antarlog pada leg yang sama, dengan konteks leg dan riwayat pengisian |
| Volume dan frekuensi data | TBD |
| Entitas dan relasi penting | Vessel, shipment leg dan leg item, daily log item, downtime, item PO, sounding report |
| Masalah yang ingin dideteksi | Konsumsi BBM yang janggal setelah mempertimbangkan kondisi leg dan aktivitas kapal |
| Nilai yang ingin diprediksi dan kapan prediksi dibuat | Perkiraan waktu BBM mencapai batas cadangan berdasarkan log terakhir, bila sinyal cukup |
| Tindakan manusia setelah hasil AI keluar | Periksa log atau transaksi, siapkan PO, atau cek opsi transfer in sesuai kondisi |
| Dampak salah alarm vs anomali yang terlewat | TBD |

### Sinyal awal untuk penilaian LLM

| Sinyal | Definisi dan satuan | Tersedia saat inferensi? | Rentang/pola normal | Catatan kualitas data |
| --- | --- | --- | --- | --- |
| ROB dan konsumsi antarlog | Liter dan liter per jam | Jika kedua log tersedia | Target atau histori yang sebanding | Rekonsiliasi pengisian dan transfer |
| Durasi, downtime, dan aktivitas | Jam, jenis aktivitas, alasan downtime | Sesuai catatan sampai saat penilaian | Bergantung pada aktivitas | Periksa urutan waktu dan interval yang tumpang tindih |
| Kondisi dan target leg | Ballast/laden, durasi, jarak, target BBM | Dari rencana leg yang berlaku | Bandingkan kondisi yang sepadan | Samakan satuan |
| PO dan sounding report | Status, waktu, volume diterima atau ditransfer | Sesuai transaksi yang tercatat | Bergantung pada leg | Bedakan pesanan dari pengisian aktual |
| ETA ke titik pengisian dan batas cadangan | Jam dan liter | Jika tersedia atau memakai input skenario demo | Bergantung pada rute dan kebijakan | Cantumkan sumber dan waktu ETA |

## Keputusan bersama sebelum Ruler 2

- [x] Vessel Daily Log ditetapkan sebagai cakupan PoC.
- [ ] Definisi operasional anomali dan target prediksi disepakati.
- [ ] Siapkan kasus demo yang menunjukkan bahwa perbedaan konteks dapat mengubah penilaian LLM saat konsumsi aktual sama.
- [ ] Waktu saat prediksi dibuat dicatat agar fitur masa depan tidak bocor.
- [ ] Skenario normal, anomali jelas/halus, noise, data hilang, dan perubahan pola ditulis.
- [ ] Baseline sederhana dan metrik evaluasi ditentukan.
- [x] Target lima hari sampai Ruler 3 tercatat pada [acuan eksekusi](OKR_EXECUTION.md).
