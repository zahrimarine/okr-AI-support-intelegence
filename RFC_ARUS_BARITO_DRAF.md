# RFC Arus Barito

**Status draf disimpan. Penyusunan RFC lengkap ditunda.**

Arus membantu operator memilih tindakan terkait BBM dengan menilai satu trip kapal di Sungai Barito. Target OKR saat ini adalah Ruler 3, yaitu dukungan keputusan berbantuan AI dengan beberapa parameter.

## Keputusan yang sudah dibahas

- Operator memulai dari kapal dan nama trip. Temuan pada satu trip dapat ditelusuri ke shipment leg item dan waktu pencatatan daily log.
- Konsumsi, BBM ROB, PO, Transfer In, aktivitas, downtime, muatan dan riwayat trip sejalur menjadi sumber bukti. Data simulasi berada di database demo tersendiri.
- Ollama menggunakan aturan operasi, memilih pemeriksaan, lalu mengusulkan tindakan berdasarkan bukti yang tersedia pada waktu penilaian. Operator dapat memberi masukan saat menilai ulang.

Saat penyusunan RFC dilanjutkan, gunakan [panduan produk](README.md), [status implementasi](STATUS_EKSEKUSI.md), dan [hasil uji skenario](HASIL_UJI_QWEN.txt) untuk merinci arsitektur, batas validasi, dan keputusan yang masih terbuka.
