# Status demo Arus Barito — 9 Desember 2026

**10 dari 10 bagian terverifikasi (100% cakupan demo Ruler 3).** Seluruh 15 skenario lulus dengan Qwen lokal. Setiap skenario yang lulus tercatat dalam [hasil pengujian lokal](HASIL_UJI_QWEN.txt), termasuk tindakan yang dipilih dan durasi dua tahap investigasi. Persentase dihitung dari sepuluh bagian pekerjaan dengan bobot sama.

| Bagian | Status | Bukti |
|---|---|---|
| Database dan seeder | Selesai | Database terpisah barging_barito_demo, 3 kapal, 4 port, 208 trip, 482 leg dan 6.560 log. Nomor tahunan dan kronologi terverifikasi. |
| Konteks bisnis Ollama | Selesai | Panduan Barito 1.0 dibaca model pada tahap pilih pemeriksaan dan tahap rekomendasi. |
| Perbandingan trip dan leg | Selesai | Histori kapal sendiri dan kapal sekelas, kontribusi setiap leg, bukti sampai ID log. |
| Deteksi anomali | Selesai | Konsumsi tinggi/rendah, frekuensi PO/transfer/gabungan, kapasitas penerimaan dan kecukupan histori. |
| Prediksi pengisian | Selesai | Jam berlayar dan waktu tunggu dihitung terpisah. Skenario membedakan PO, tanpa margin, dan evaluasi transfer. |
| Feedback dan analisis ulang | Selesai | Koreksi PO terikat pada trip dan leg, tersimpan di PostgreSQL, dapat dibatalkan. |
| UI dan API | Selesai | Filter kapal/trip, satu temuan prioritas, bukti, grafik, kontrol waktu dan pilihan model lokal. |
| Build, unit test dan 15 kasus data | Selesai | Unit test Go dan pemeriksaan terprogram TC-01 sampai TC-15 lulus. |
| Alur browser | Selesai | Di TRIP 12 2026, Qwen memilih histori dan aktivitas. Operator dapat membuka bukti leg 112 dan log 1490. Pada TRIP 35 2026, simulasi 32 jam mengubah saran PO ke evaluasi transfer. |
| Uji 15 kasus dengan Qwen | Selesai | 15/15 skenario lulus pada qwen3:4b-instruct, median 10.7 detik per investigasi. |

Unit test Go, go vet, dan pemeriksaan sintaks UI lulus. Masukan sementara untuk TC-13 telah dibatalkan.

## Validasi operasional

Operator dapat memakai [panduan demo](README.md) untuk menilai kesesuaian rekomendasi dengan praktik kerja. Data perjalanan bersifat sintetis. Kapasitas 20.000 L, cadangan 3.000 L, waktu persiapan PO 6 jam dan ketersediaan suplai di port akhir leg adalah asumsi demo.
