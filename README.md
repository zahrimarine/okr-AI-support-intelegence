# Arus · Intelijen BBM Sungai Barito

Dashboard demo Ruler 3 untuk menilai satu trip, membuka bukti hingga ke log, dan meminta Ollama memilih pemeriksaan serta rekomendasi. Seluruh transaksi di database `barging_barito_demo` merupakan simulasi. Halaman utama berada di [localhost:8791](http://127.0.0.1:8791).

Lihat [checklist eksekusi](STATUS_EKSEKUSI.md) dan [hasil uji per skenario dengan Qwen](HASIL_UJI_QWEN.txt).

## Menjalankan di Mac

Database demo yang sudah diisi dapat langsung digunakan. Jalankan PostgreSQL lokal dan Ollama dengan model `qwen3:4b-instruct` terpasang, lalu jalankan:

```sh
./start.sh
```

Untuk menyiapkan database demo kosong pada instalasi Barging yang kompatibel, jalankan `python3 scripts/setup_barito.py` terlebih dahulu. Dibutuhkan Python 3, Go 1.27+, klien PostgreSQL 17 (psql, pg_dump, createdb), akses baca ke sumber lokal `barging`, dan izin membuat database demo. Provisioning menyalin DDL schema public, empat master port terpilih dan profil dasar tiga kapal. DDL dan seed dieksekusi dalam satu transaksi. Menjalankan kembali setup pada dataset yang sudah ada mempertahankan data dan feedback. Sumber tidak ditulisi. Jika ada pengaturan lama di `.env.local`, gunakan `DATABASE_URL='host=127.0.0.1 dbname=barging_barito_demo sslmode=disable'` dan `DASHBOARD_PORT=8791`.

## Menjalankan demo

1. Pilih TB. Beruang 2002 Migration dan TRIP 12 2026. Buka **Selidiki dengan AI** untuk temuan konsumsi tinggi. Buka **Data penunjang** untuk rentang histori, leg terkait, dan log urutan 20–22.
2. Pilih TRIP 15 2026. Total konsumsi wajar, tetapi ada empat transfer di tengah perjalanan. Bandingkan frekuensi dan jumlah liter dengan trip sejenis.
3. Pilih TRIP 35 2026 yang masih berjalan. Buka prediksi, lalu bandingkan waktu tercatat dengan skenario sisa waktu berlayar 32 jam. Klik kembali ke waktu tercatat, minta rekomendasi, beri masukan **PO sudah dibuat**, lalu selidiki ulang. Informasi operator berlaku pada kebutuhan pengisian di leg tersebut. Masukan dapat dibatalkan.
4. Pilih **TB. As Jaya 2 Migration → TRIP 35 2026** untuk contoh Transfer In tanpa mengubah waktu simulasi. BBM ROB awal simulasi 6.600 L dan ROB pada log ke-20 sekitar 4.164 L. Cadangan 3.000 L diperkirakan tercapai sebelum kapal tiba di port.
5. Klik **Muat ulang** setelah mengubah data transaksi di database demo. Operator dapat memilih leg maupun waktu log tertentu untuk replay. Katalog trip dan target rute merupakan rencana; konsumsi, penerimaan, dan histori hanya menggunakan bukti sampai waktu penilaian.

## Data dan asumsi

Tiga kapal, empat jetty, 209 trip dan 6.580 log. Trip disusun pada 2025–2026, bernomor mulai satu tiap tahun per kapal. Waktu contoh ditampilkan dalam WIB. Port MRB, ORB, PL, KNH berasal dari master Barging (ID 98, 68, 275, 141). Posisi master berada sekitar 0,2–0,6 km dari koordinat jalur pada KML Barito milik Barging. Laju standar mesin berasal dari median daily log sumber. Urutan trip, aktivitas, jarak rute, jumlah BBM, dan kejadian transaksi disimulasikan. Kasus volume berlebih sengaja memuat catatan penerimaan yang tidak konsisten dengan ruang tangki.

Perhitungan memakai `daily_log_items.bbm_cons` dan `vessel_bbm_rob` dalam liter. Satu trip dapat terdiri dari beberapa leg. Pemilihan histori penuh memakai urutan port searah serta `operator_time_type` identik. Perbandingan satu leg dapat memakai leg yang sesuai dari trip dengan susunan berbeda. Trip berjalan dibandingkan pada leg dan waktu observasi sebanding. Histori maksimum yang ditampilkan adalah 12 trip terbaru per kelompok. Minimal tiga trip kapal sendiri digunakan untuk median dan rentang IQR dengan toleransi 15%. Jika sedikit, pembanding kapal sekelas dapat digunakan dengan normalisasi target. Histori minim ditandai. Analisis frekuensi membedakan dokumen PO unik, penerimaan fisik, dan Transfer In.

Database sumber belum memiliki kolom `operator_time_type` pada leg item. Setup menerapkan kolom dari migrasi Barging 000462 di demo. Kapasitas ketiga kapal asli kosong. Untuk simulasi dipakai 20.000 L per kapal, cadangan 3.000 L, waktu persiapan PO 6 jam, serta asumsi port akhir leg menyediakan suplai. ETA berasal dari sisa durasi target leg dan dapat diganti untuk simulasi. Waktu standby memakai laju mesin bantu. Kapal pemberi transfer dan slot supplier memerlukan konfirmasi operator.

## Peran AI dan jalur kode

- [Query data](db/barito_rows.sql) membaca tabel Barging. [Analisis trip](cmd/dailylog/barito.go) membentuk histori, mendeteksi temuan, dan memproyeksikan BBM ROB saat suplai.
- [Panduan bisnis berversi](cmd/dailylog/barito_rules.md) dikirim pada setiap investigasi. [Integrasi Ollama](cmd/dailylog/barito_ai.go) meminta model memilih pemeriksaan, menyiapkan bukti yang diminta, lalu meminta tindakan, penjelasan, referensi, dan kebutuhan konfirmasi. Backend memvalidasi pilihan tindakan dan ID bukti. Penjelasan bahasa alami tetap perlu tinjauan operator.
- [API dan feedback](cmd/dailylog/barito_server.go) menyimpan konteks operator di PostgreSQL. Feedback dapat dibatalkan dan tidak mengubah BBM ROB. [UI](cmd/dailylog/web/barito.js) menghubungkan kasus, drill-down, simulasi, analisis, dan masukan ke backend.

## Pengujian dan skenario

```sh
go test ./...
python3 scripts/test_barito.py
python3 scripts/test_barito.py --model qwen3:4b-instruct
```

Daftar [TC-01 hingga TC-15 dan hasil yang diharapkan](scripts/test_barito.py) berada di luar konteks yang dikirim ke model. Pemeriksaan feedback memakai satu masukan uji yang dibatalkan setelah pembuktian. Gunakan dataset demo untuk pengujian ini. [Prototipe leg terdahulu](README_LEGACY.md) tersedia melalui `go run ./cmd/dailylog serve-legacy` dengan koneksi historis yang sesuai.

## Verifikasi temuan dan filter AI

Pilih kapal lalu centang **Hanya temuan yang perlu diperiksa** untuk melihat anomali pada penilaian seluruh trip terakhir, dikelompokkan per perjalanan. Daftar mencakup konsumsi tinggi/rendah, frekuensi pengisian dan volume penerimaan PO. Buka trip untuk melihat proyeksi, masalah kelengkapan dan analisis khusus leg.

Gunakan **Verifikasi temuan** untuk mencatat hasil pemeriksaan lapangan. Cakupan awal hanya satu temuan. **Usulkan cakupan lintas trip** meminta Qwen membaca periode dari catatan. Periksa tanggal WIB, arah rute, jenis temuan dan pilihan kapal sebelum menyimpan. Semua log bukti temuan harus berada di periode dan arah rute yang dikonfirmasi. Pada setiap pemuatan daftar, Qwen menilai catatan yang cocok terhadap bukti aktual. Temuan yang belum dijelaskan tetap terlihat. Bagian temuan yang dilewati menampilkan alasan dan tombol pembatalan.

Alasan tersimpan di public.barito_feedback dan cakupannya di public.barito_verification. Penonaktifan feedback menghentikan pemakaiannya. Penghapusan baris feedback juga menghapus cakupan terkait. Masukan investigasi lama dapat digunakan sebagai alasan saat memverifikasi temuan secara eksplisit. Untuk database demo pada instalasi lain, jalankan kembali scripts/setup_barito.py untuk menambahkan tabel cakupan.
