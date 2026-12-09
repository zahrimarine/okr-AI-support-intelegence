# Peta skema Barging

Implementasi dashboard mengikuti tabel V2 dari katalog PostgreSQL lokal. [Struktur dan pemetaan aktif](README.md#struktur-data-dan-cara-mengulang-evaluasi) memuat sumber kolom dan relasi. Bagian berikut mendokumentasikan penelusuran dump lama.

Sumber baca saja: `/Users/bmi25/Documents/barging_tc_monitoring-dev_tc_monitoring-2025_02_21_15_07_18.sql` (dump PostgreSQL bertanggal 21 Februari 2025). Pemeriksaan ini hanya memakai definisi tabel, kolom, dan foreign key; isi record tidak disalin atau dianalisis. Nama kelompok di bawah adalah **inferensi dari skema**, belum konfirmasi bahwa kelompok itu sama dengan nama modul aplikasi atau scope OKR.

## Area data yang terlihat

| Area kandidat | Tabel yang terlihat | Sinyal yang mungkin relevan |
| --- | --- | --- |
| Shipment dan perjalanan | `shipments`, `shipment_legs`, `shipment_status_histories`, `shipment_requests` | Status, laycan, pelabuhan, jarak, waktu, ETA, vessel/barge. |
| Daily operational log | `shipment_daily_logs`, `shipment_daily_log_downtimes` | Event dan durasi, konsumsi BBM/air, ROB, supply, aktivitas downtime. |
| Bunker tracking | `bunker_trackers`, `bunker_tracker_details`, `bunker_targets` | Konsumsi BBM per sailing/shifting/standby, kecepatan, jarak, target. |
| Vessel dan barge | `vessel_profiles`, `barge_profiles`, `vessel_location_histories`, `barge_location_histories`, `barge_performances` | Profil, posisi, kecepatan, histori performa. |
| Downtime recap | `downtime_recaps`, `downtime_recap_reports` | Periode, durasi klaim, allowance, status, nilai. |
| Draft survey | `draft_survey_calculations` | Pengukuran draft awal/akhir dan kuantitas cargo. |

## Relasi terkonfirmasi di DDL

- `shipment_legs.shipment_id`, `shipment_daily_logs.shipment_id`, `bunker_trackers.shipment_id`, `bunker_tracker_details.shipment_id`, dan `draft_survey_calculations.shipment_id` memiliki foreign key ke `shipments.id`.
- `shipment_daily_logs.shipment_leg_id` dan `bunker_tracker_details.shipment_leg_id` memiliki foreign key ke `shipment_legs.id`.
- `shipment_daily_log_downtimes` terhubung ke `shipment_daily_logs` dan `shipments`.
- `bunker_trackers.shipment_id` unik; `bunker_tracker_details` unik untuk pasangan `(shipment_id, shipment_leg_id)`.
- `barge_location_histories.barge_id` terhubung ke `barge_profiles.id`.
- `downtime_recaps` terhubung ke vessel profile, owner, dan kontrak; periodenya unik per kontrak.

## Kandidat awal untuk riset, belum dipilih

1. **Bunker Tracker + Daily Operational Log.** Keduanya memiliki parameter BBM, durasi, jarak, dan kecepatan yang dapat membentuk contoh multi-sinyal. Potensi pertanyaan: apakah konsumsi aktual menyimpang dari kondisi dan target yang relevan? Ini memerlukan konfirmasi aturan bisnis, waktu tersedianya masing-masing kolom, dan apakah kedua area dianggap dua modul terpisah oleh tim.
2. **Shipment/Leg + Daily Operational Log.** Relasi melalui shipment dan leg bisa memberi konteks rute, jarak, event, dan waktu. Potensi pertanyaan: kondisi perjalanan mana yang berisiko terlambat atau menyimpang? Label dan horizon prediksi belum diketahui.

Kandidat di atas dipilih untuk diskusi karena relasi skemanya terlihat. Skema saja belum cukup untuk menilai nilai bisnis, kualitas data, atau definisi anomali yang benar.

## Yang perlu dikonfirmasi sebelum memilih modul

- Nama modul aplikasi yang sesungguhnya dan batas antarmodul.
- Alur penulisan data: kolom mana tersedia saat keputusan dibuat, mana baru terisi setelah perjalanan selesai, dan mana merupakan agregasi/target.
- Definisi bisnis untuk anomali, prediksi, dan rekomendasi; siapa yang memeriksa hasil AI.
- Apakah data ini hanya referensi struktur, atau ada skema/repo aplikasi yang lebih baru. Dump bertanggal 2025, sehingga mungkin belum mencerminkan kondisi saat OKR 2026 dikerjakan.
- Definisi penilaian angka 90% pada Ruler 4, termasuk apakah dihitung per modul, per use case, atau pada kumpulan skenario decision support.
