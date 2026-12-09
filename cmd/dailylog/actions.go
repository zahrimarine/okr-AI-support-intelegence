package main

import (
	"fmt"
	"slices"
)

// The model prioritizes an investigation. Each eligible option carries claims
// and figures checked against the same database snapshot the model receives.
type actionOption struct {
	ID string `json:"id"`
	assessment
}

func optionsFor(c context) []actionOption {
	var options []actionOption
	add := func(id, status, why, action string, groups ...string) {
		options = append(options, actionOption{id, assessment{Status: status, Rationale: why, Action: action, Signals: groups}})
	}
	if c.DowntimeInvalid {
		add("verifikasi_downtime", "data_kurang", "Rentang downtime bertumpang tindih, terbalik, atau berada di luar interval log.", "Cocokkan waktu mulai dan selesai setiap downtime dengan interval daily log.", "aktivitas", "kualitas_data")
		return options
	}
	if slices.Contains(c.DataIssues, "inconsistent_fuel_balance") {
		add("verifikasi_saldo", "data_kurang", fmt.Sprintf("Rekonsiliasi menghasilkan %.1f L. ROB meningkat melebihi penerimaan yang tercatat.", *c.ConsumptionL), "Cocokkan ROB dan seluruh penerimaan atau transfer yang tercatat pada interval ini.", "konsumsi", "transaksi", "kualitas_data")
		return options
	}
	if c.ConsumptionLPH == nil || c.ExpectedL == nil || *c.ExpectedL <= 0 {
		add("verifikasi_log", "data_kurang", "Data saldo atau durasi belum cukup untuk merekonsiliasi konsumsi interval.", "Cocokkan ROB awal dan akhir dengan waktu log dan sounding sebelum menilai anomali.", "kualitas_data", "konsumsi", "transaksi")
		if c.HoursToReserve == nil || c.ETAToRefuelH == nil {
			add("lengkapi_estimasi", "data_kurang", "Perbandingan waktu menuju cadangan dengan ETA pengisian belum lengkap.", "Verifikasi ROB dan ETA titik pengisian, lalu hitung ulang risiko cadangan.", "cadangan", "kualitas_data")
		}
		return options
	}
	ops := c.Operations
	if slices.Contains(c.DataIssues, "usage_mismatch") {
		add("periksa_usage", "perlu_ditinjau", fmt.Sprintf("Saldo menunjukkan %.1f L, sedangkan sounding Usage mencatat %.1f L.", *c.ConsumptionL, *c.ReportedUsageL), "Cocokkan waktu, satuan dan kuantitas sounding dengan ROB serta transaksi.", "kualitas_data", "transaksi", "konsumsi")
	}
	if ops.PO != nil && ops.PO.High {
		add("frekuensi_po", "perlu_ditinjau", fmt.Sprintf("%d PO dalam %.1f jam. Median %.1f dan ambang %.1f dari %d leg sebanding.", c.POCount, c.ObservedH, ops.PO.Median, ops.PO.Upper, len(ops.Comparable)), "Periksa alasan pemesanan berulang, volume per PO dan kecocokan bukti penerimaan.", "transaksi", "aktivitas", "konsumsi")
	}
	if ops.Transfer != nil && ops.Transfer.High {
		add("frekuensi_transfer", "perlu_ditinjau", fmt.Sprintf("%d transfer in dalam %.1f jam. Median %.1f dan ambang %.1f dari %d leg sebanding.", c.TransferInCount, c.ObservedH, ops.Transfer.Median, ops.Transfer.Upper, len(ops.Comparable)), "Telusuri sounding setiap transfer, kebutuhan isi dan perencanaan BBM sebelum berangkat.", "transaksi", "aktivitas", "konsumsi")
	}
	if ops.Repeated && c.History.Investigation != "check_shared_route_conditions" {
		add("konsumsi_berulang", "perlu_ditinjau", "Konsumsi interval ini dan satu atau lebih leg terdahulu melampaui 115% ekspektasi.", "Bandingkan log yang berulang dan verifikasi aktivitas serta saldo sebelum meminta penilaian teknis.", "histori_kapal", "aktivitas", "konsumsi")
	}
	if slices.Contains(c.DataIssues, "usage_mismatch") {
		return options
	}
	if c.History.Ratio != nil && *c.History.Ratio < 1-minExcess {
		add("konsumsi_rendah", "perlu_ditinjau", fmt.Sprintf("Konsumsi %.1f L, ekspektasi %.1f L setelah %.1f jam downtime.", *c.ConsumptionL, *c.ExpectedL, c.DowntimeH), "Periksa aktivitas aktual, kemungkinan log BBM terlewat, dan kewajaran target sebelum memakai proyeksi.", "konsumsi", "aktivitas", "transaksi")
	}
	h := c.History
	switch h.Investigation {
	case "check_vessel_records_and_operation":
		why := fmt.Sprintf("Rasio aktual/ekspektasi %.2f× melampaui median kapal sendiri %.2f× (%d leg) dan median %.2f× pada %d kapal sejalur.", *h.Ratio, *h.Own.Median, h.Own.Legs, *h.Peers.Median, h.Peers.Vessels)
		add("verifikasi_saldo_kapal", "perlu_ditinjau", why, "Cocokkan sounding, ROB, PO diterima, dan transfer pada log ini.", "konsumsi", "histori_kapal", "kapal_sejalur", "transaksi")
		add("telusuri_operasi_kapal", "perlu_ditinjau", why, "Periksa operasi dan beban kapal. Jika catatan benar dan pola berulang, minta tim teknis menilai kebutuhan inspeksi.", "konsumsi", "histori_kapal", "kapal_sejalur", "aktivitas")
	case "check_shared_route_conditions":
		why := fmt.Sprintf("Rasio %.2f× berada di atas median kapal sendiri %.2f×. Median %d kapal sejalur mencapai %.2f× pada periode pembanding.", *h.Ratio, *h.Own.Median, h.Peers.Vessels, *h.Peers.Median)
		add("telusuri_rute", "perlu_ditinjau", why, "Cocokkan waktu lintas, kecepatan dan laporan arus pada rute ini sebelum menentukan penyebab.", "konsumsi", "histori_kapal", "kapal_sejalur")
		add("bandingkan_aktivitas", "perlu_ditinjau", why, "Bandingkan aktivitas, muatan aktual dan downtime pada leg kapal sejalur untuk menguji apakah kondisinya sebanding.", "histori_kapal", "kapal_sejalur", "aktivitas")
	default:
		if *c.ConsumptionL > *c.ExpectedL*(1+minExcess) || h.Investigation == "review_mixed_evidence" {
			why := fmt.Sprintf("Konsumsi %.1f L dengan ekspektasi %.1f L selama %.1f jam, termasuk %.1f jam downtime.", *c.ConsumptionL, *c.ExpectedL, *c.ElapsedH, c.DowntimeH)
			if h.Investigation == "insufficient_comparison" {
				why += " Histori sebanding belum mencukupi untuk atribusi."
			}
			add("periksa_konsumsi", "perlu_ditinjau", why, "Verifikasi saldo, aktivitas dan target pada interval ini.", "konsumsi", "aktivitas", "transaksi")
		}
	}
	if c.HoursToReserve != nil && c.ETAToRefuelH != nil {
		if *c.HoursToReserve <= *c.ETAToRefuelH || len(options) == 0 {
			options = append(options, refuelOptions(c)...)
		}
	} else {
		add("periksa_eta", "data_kurang", "Waktu ke cadangan dan ETA pengisian belum lengkap.", "Verifikasi laju konsumsi serta ETA sebelum merencanakan pengisian.", "cadangan", "kualitas_data")
	}
	if h.Investigation == "insufficient_comparison" && len(options) == 1 && options[0].Status == "wajar" {
		add("lengkapi_histori", "data_kurang", "Histori belum memenuhi jumlah minimum leg atau kapal sejalur untuk menilai pola armada.", "Gunakan target leg sebagai acuan sementara dan kumpulkan perjalanan sebanding.", "histori_kapal", "kapal_sejalur", "konsumsi")
	}
	return options
}

func refuelOptions(c context) []actionOption {
	eta, reserve := *c.ETAToRefuelH, *c.HoursToReserve
	why := fmt.Sprintf("Perkiraan waktu menuju cadangan %.1f jam dengan ETA pengisian %.1f jam. PO yang masih menunggu %.0f L.", reserve, eta, c.POPendingL)
	option := func(id, status, action string) actionOption {
		return actionOption{id, assessment{Status: status, Rationale: why, Action: action, Signals: []string{"cadangan", "transaksi", "konsumsi"}}}
	}
	when := forecast(c)
	if when.POBy != nil {
		why += fmt.Sprintf(" Batas persiapan PO menurut asumsi lead time %.1f jam adalah %s.", *c.POLeadH, when.POBy.Format("02 Jan 15:04 MST"))
	}
	if when.TransferBy != nil {
		why += fmt.Sprintf(" Batas mulai koordinasi transfer menurut asumsi %.1f jam adalah %s.", *c.TransferLeadH, when.TransferBy.Format("02 Jan 15:04 MST"))
	}
	switch {
	case eta > reserve && c.POPendingL == 0:
		return []actionOption{
			option("evaluasi_transfer", "perlu_ditinjau", "Konfirmasi ketersediaan kapal pemberi dan waktu transfer in sebelum cadangan tercapai."),
			option("cari_titik_isi", "perlu_ditinjau", "Cek titik pengisian lebih dekat dan bandingkan waktu pengisian dengan opsi transfer in."),
		}
	case eta > reserve:
		return []actionOption{
			option("isi_lebih_awal", "perlu_ditinjau", "Konfirmasi lokasi isi yang dapat dicapai sebelum cadangan dan waktu penerimaan aktual PO."),
			option("evaluasi_transfer", "perlu_ditinjau", "Periksa kelayakan transfer in dengan operator jika pengisian di port terlambat."),
		}
	case eta == reserve:
		return []actionOption{
			option("konfirmasi_tanpa_margin", "perlu_ditinjau", "Kapal mencapai cadangan tepat saat tiba. Konfirmasi kesiapan pengisian dan waktu tunggu di port."),
			option("siapkan_alternatif", "perlu_ditinjau", "Siapkan opsi pengisian alternatif jika kedatangan atau penerimaan PO terlambat."),
		}
	default:
		if c.POPendingL > 0 {
			return []actionOption{option("konfirmasi_po", "wajar", "Konfirmasi volume dan waktu penerimaan PO yang sudah dipesan sebelum mempertimbangkan tambahan pesanan.")}
		}
		return []actionOption{option("rencana_po", "wajar", "Tinjau kebutuhan dan lead time PO untuk titik pengisian berikutnya, lalu pantau ROB pada log selanjutnya.")}
	}
}
