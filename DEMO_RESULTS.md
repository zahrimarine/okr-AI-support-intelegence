# Hasil pengujian demo Barging

5 Desember 2026. Backend membaca schema `ai_okr_barging` di database lokal `barging`. Model Ollama `gemma3:1b` menjalankan analisis 18 kasus dan tiga simulasi. Pemeriksaan numerik ada di `scripts/check_demo.py`.

| Leg | Status dari analisis | Prioritas yang dipilih pada pengujian |
| --- | --- | --- |
| L01 | wajar | Tinjau kebutuhan dan lead time PO untuk titik pengisian berikutnya, lalu pantau ROB pada log selanjutnya. |
| L02 | perlu_ditinjau | Verifikasi saldo, aktivitas dan target pada interval ini. |
| L03 | wajar | Tinjau kebutuhan dan lead time PO untuk titik pengisian berikutnya, lalu pantau ROB pada log selanjutnya. |
| L04 | perlu_ditinjau | Periksa kelayakan transfer in dengan operator jika pengisian di port terlambat. |
| L05 | data_kurang | Cocokkan ROB awal dan akhir dengan waktu log dan sounding sebelum menilai anomali. |
| L06 | perlu_ditinjau | Cocokkan sounding, ROB, PO diterima, dan transfer pada log ini. |
| L07 | perlu_ditinjau | Cocokkan waktu lintas, kecepatan dan laporan arus pada rute ini sebelum menentukan penyebab. |
| L08 | perlu_ditinjau | Periksa alasan pemesanan berulang, volume per PO dan kecocokan bukti penerimaan. |
| L09 | perlu_ditinjau | Telusuri sounding setiap transfer, kebutuhan isi dan perencanaan BBM sebelum berangkat. |
| L10 | data_kurang | Cocokkan ROB dan seluruh penerimaan atau transfer yang tercatat pada interval ini. |
| L11 | perlu_ditinjau | Cocokkan waktu, satuan dan kuantitas sounding dengan ROB serta transaksi. |
| L12 | perlu_ditinjau | Konfirmasi ketersediaan kapal pemberi dan waktu transfer in sebelum cadangan tercapai. |
| L13 | perlu_ditinjau | Bandingkan log yang berulang dan verifikasi aktivitas serta saldo sebelum meminta penilaian teknis. |
| L14 | wajar | Tinjau kebutuhan dan lead time PO untuk titik pengisian berikutnya, lalu pantau ROB pada log selanjutnya. |
| L15 | data_kurang | Cocokkan waktu mulai dan selesai setiap downtime dengan interval daily log. |
| L16 | perlu_ditinjau | Bandingkan log yang berulang dan verifikasi aktivitas serta saldo sebelum meminta penilaian teknis. |
| L17 | wajar | Tinjau kebutuhan dan lead time PO untuk titik pengisian berikutnya, lalu pantau ROB pada log selanjutnya. |
| L18 | perlu_ditinjau | Periksa aktivitas aktual, kemungkinan log BBM terlewat, dan kewajaran target sebelum memakai proyeksi. |

## Simulasi L04

| ETA (jam) | Margin terhadap cadangan (jam) | Tindakan |
| --- | --- | --- |
| 3 | +2 | Konfirmasi volume dan waktu penerimaan PO yang sudah dipesan sebelum mempertimbangkan tambahan pesanan. |
| 5 | +0 | Kapal mencapai cadangan tepat saat tiba. Konfirmasi kesiapan pengisian dan waktu tunggu di port. |
| 8 | -3 | Konfirmasi lokasi isi yang dapat dicapai sebelum cadangan dan waktu penerimaan aktual PO. |

Pada uji browser tambahan, Qwen3 4B Instruct memilih pemeriksaan PO berulang untuk L08. Bukti pada layar menunjukkan dua PO selama empat jam, median nol dari sembilan leg pembanding, dan konsumsi 80 L sesuai ekspektasi.

Pengujian menggunakan fixture sintetis. Penilaian akurasi rekomendasi pada operasi nyata memerlukan contoh independen yang ditinjau operator.
