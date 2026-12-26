package main

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Replikasi PostgreSQL: plugin PostgreSQL menjadi server utama, dan plugin PostgreSQL Replika menyalin isinya terus-menerus,
// di STB yang sama (misalnya ke disk USB) atau di STB lain. Penyalinannya dikerjakan PostgreSQL sendiri, jadi panel tidak
// menjalankan apa pun di latar. Panel hanya menyiapkan akun, membaca keadaannya saat dibuka, dan menjadikan replika server utama.
//
// Replika bukan pengganti cadangan: data yang terhapus di server utama langsung ikut terhapus di replika.

const (
	replikasiUtama   = "utama"
	replikasiReplika = "replika"
	akunReplika      = "azzura_replika"
	// Replika yang lama mati menahan catatan perubahan (WAL) di server utama. Batas ini menjaga penyimpanannya tidak penuh.
	batasWAL = "1GB"
)

var polaSandiReplika = regexp.MustCompile(`^[A-Za-z0-9]{16,64}$`)

// Dijalankan di dalam container. SQL dikirim lewat variabel, bukan argumen, supaya sandi tidak terlihat di daftar proses.
const (
	skripSQL     = `printf '%s' "$SQL" | psql -XAtq -U postgres -F '|' -v ON_ERROR_STOP=1 -f -`
	skripBukaHBA = `set -e; F=$(psql -XAt -U postgres -c 'show hba_file'); grep -q '^host replication ` + akunReplika + ` ' "$F" || printf '\nhost replication ` + akunReplika + ` all scram-sha-256\n' >>"$F"; psql -XAtq -U postgres -c 'select pg_reload_conf()' >/dev/null`
	skripTutup   = `set -e; F=$(psql -XAt -U postgres -c 'show hba_file'); sed -i '/^host replication ` + akunReplika + ` /d' "$F"; psql -XAtq -U postgres -c 'select pg_reload_conf()' >/dev/null`
)

func (p *Panel) dalamPlugin(ctx context.Context, x *PluginTerpasang, skrip string, env ...string) (string, error) {
	return p.wadah.Jalankan(ctx, awalanPlugin+x.Manifes.ID, "postgres", []string{"sh", "-c", skrip}, env)
}

func (p *Panel) sqlPlugin(ctx context.Context, x *PluginTerpasang, sql string) (string, error) {
	return p.dalamPlugin(ctx, x, skripSQL, "SQL="+sql)
}

// pluginReplikasi memberi plugin yang punya replikasi dan sedang aktif.
func (p *Panel) pluginReplikasi(id, peran string) (*PluginTerpasang, error) {
	x, err := p.bacaPlugin(id)
	if err != nil {
		return nil, err
	}
	m := &x.Manifes
	switch {
	case m.Replikasi == "":
		return nil, galat(409, "plugin %s tidak punya replikasi. Kalau ada pembaruannya, perbarui dulu", m.Nama)
	case peran != "" && m.Replikasi != peran:
		return nil, galat(409, "ini hanya berlaku untuk plugin %s", map[string]string{replikasiUtama: "PostgreSQL", replikasiReplika: "PostgreSQL Replika"}[peran])
	case !x.Aktif:
		return nil, galat(409, "plugin %s sedang dimatikan", m.Nama)
	}
	return x, nil
}

func sqlBuka(sandi string) string {
	return `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + akunReplika + `') THEN CREATE ROLE ` + akunReplika + `; END IF; END $$;
ALTER ROLE ` + akunReplika + ` WITH LOGIN REPLICATION PASSWORD '` + sandi + `';
ALTER SYSTEM SET max_slot_wal_keep_size = '` + batasWAL + `';
`
}

const (
	sqlKeadaanUtama = `SELECT s.slot_name, s.active, coalesce(host(r.client_addr), ''), coalesce(r.state, ''),
 coalesce(pg_wal_lsn_diff(pg_current_wal_lsn(), coalesce(r.replay_lsn, s.restart_lsn)), 0)::bigint, coalesce(s.wal_status, '')
 FROM pg_replication_slots s LEFT JOIN pg_stat_replication r ON r.pid = s.active_pid WHERE s.slot_name LIKE 'azzura\_%' ORDER BY 1;`
	sqlKeadaanReplika = `SELECT pg_is_in_recovery(), coalesce((SELECT status FROM pg_stat_wal_receiver), ''),
 CASE WHEN pg_last_wal_receive_lsn() IS NOT DISTINCT FROM pg_last_wal_replay_lsn() THEN 0 ELSE coalesce(extract(epoch FROM now() - pg_last_xact_replay_timestamp()), 0)::bigint END;`
	sqlTutupAkun = `ALTER ROLE ` + akunReplika + ` NOLOGIN;
SELECT pg_terminate_backend(active_pid) FROM pg_replication_slots WHERE slot_name LIKE 'azzura\_%' AND active;
SELECT pg_sleep(1);
SELECT pg_drop_replication_slot(slot_name) FROM pg_replication_slots WHERE slot_name LIKE 'azzura\_%';
DROP ROLE ` + akunReplika + `;`
)

// SalinanReplika adalah satu replika seperti yang dilihat server utama.
type SalinanReplika struct {
	Nama       string `json:"nama"`
	Tersambung bool   `json:"tersambung"`
	Alamat     string `json:"alamat"`
	Tertinggal int64  `json:"tertinggal"` // byte perubahan yang belum sampai
	Putus      bool   `json:"putus"`      // tertinggal terlalu jauh, harus disalin ulang dari awal
}

func uraiSalinan(s string) []SalinanReplika {
	out := []SalinanReplika{}
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if f := strings.Split(l, "|"); len(f) == 6 {
			n, _ := strconv.ParseInt(f[4], 10, 64)
			out = append(out, SalinanReplika{Nama: f[0], Tersambung: f[1] == "t" && f[3] == "streaming", Alamat: f[2], Tertinggal: max(n, 0), Putus: f[5] == "lost"})
		}
	}
	return out
}

func (p *Panel) opsReplikasi() []*Operasi {
	id := Param{Nama: "id", Jenis: "string", Ket: "ID plugin: postgresql atau postgresql-replika", Wajib: true, Pola: polaIDPlugin, PolaKet: "pakai ID dari plugin_daftar"}
	return []*Operasi{
		{ID: "replikasi_lihat", Judul: "Keadaan replikasi", Metode: "GET", Jalur: "/plugin/{id}/replikasi", Izin: IzinBaca, Param: []Param{id},
			Ket: "Untuk server utama: replika yang tersambung dan berapa byte tertinggalnya. Untuk replika: masih mengikuti server utama atau tidak, dan berapa detik tertinggalnya.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.pluginReplikasi(a.S("id"), "")
				if err != nil {
					return nil, err
				}
				ctx, batal := context.WithTimeout(ctx, 15*time.Second)
				defer batal()
				out := map[string]any{"peran": x.Manifes.Replikasi, "siap": true, "port": x.Port, "ip": p.sistem.IPRumah()}
				if x.Manifes.Replikasi == replikasiUtama {
					out["terbuka"], out["replika"] = x.SandiReplika != "", []SalinanReplika{}
					if x.SandiReplika == "" {
						return out, nil
					}
					s, err := p.sqlPlugin(ctx, x, sqlKeadaanUtama)
					if err != nil {
						return nil, err
					}
					out["replika"] = uraiSalinan(s)
					return out, nil
				}
				s, err := p.sqlPlugin(ctx, x, sqlKeadaanReplika)
				f := strings.Split(strings.TrimSpace(s), "|")
				if err != nil || len(f) != 3 { // selama salinan pertama, PostgreSQL-nya memang belum menyala
					out["siap"] = false
					return out, nil
				}
				if f[0] != "t" {
					out["peran"] = replikasiUtama
				}
				n, _ := strconv.ParseInt(f[2], 10, 64)
				out["tersambung"], out["tertinggal_detik"] = f[1] == "streaming", max(n, 0)
				return out, nil
			}},
		{ID: "replikasi_buka", Judul: "Buka replikasi", Metode: "POST", Jalur: "/plugin/{id}/replikasi", Izin: IzinKelola, Param: []Param{id},
			Ket: "Mengizinkan replika menyalin server PostgreSQL ini, lalu memberi alamat, port, dan sandi replikasi untuk diisikan di plugin PostgreSQL Replika. Aman diulang: sandinya tetap sama.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				lepas, err := p.pesanPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				defer lepas()
				x, err := p.pluginReplikasi(a.S("id"), replikasiUtama)
				if err != nil {
					return nil, err
				}
				sandi := x.SandiReplika
				if !polaSandiReplika.MatchString(sandi) {
					if sandi = sandiAcak(32); !polaSandiReplika.MatchString(sandi) {
						return nil, galat(500, "sandi replikasi tidak bisa dibuat")
					}
				}
				if _, err := p.sqlPlugin(ctx, x, sqlBuka(sandi)); err != nil {
					return nil, err
				}
				if _, err := p.dalamPlugin(ctx, x, skripBukaHBA); err != nil {
					return nil, err
				}
				x.SandiReplika = sandi
				return map[string]any{"pesan": "Replikasi terbuka", "ip": p.sistem.IPRumah(), "port": x.Port, "sandi": sandi, "versi_program": x.VersiProgram}, p.simpanPlugin(x)
			}},
		{ID: "replikasi_tutup", Judul: "Tutup replikasi", Metode: "DELETE", Jalur: "/plugin/{id}/replikasi", Izin: IzinPenuh, Param: []Param{id},
			Ket: "Memutus semua replika dan menghapus akun replikasinya. Data di server utama dan di replika tidak dihapus, tetapi replika berhenti mengikuti perubahan.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				lepas, err := p.pesanPlugin(a.S("id"))
				if err != nil {
					return nil, err
				}
				defer lepas()
				x, err := p.pluginReplikasi(a.S("id"), replikasiUtama)
				if err != nil {
					return nil, err
				}
				if x.SandiReplika == "" {
					return nil, galat(409, "replikasi memang belum dibuka")
				}
				if _, err := p.dalamPlugin(ctx, x, skripTutup); err != nil {
					return nil, err
				}
				if _, err := p.sqlPlugin(ctx, x, sqlTutupAkun); err != nil {
					return nil, err
				}
				x.SandiReplika = ""
				return beres("Replikasi ditutup"), p.simpanPlugin(x)
			}},
		{ID: "replikasi_jadikan_utama", Judul: "Jadikan replika server utama", Metode: "POST", Jalur: "/plugin/{id}/replikasi/utama", Izin: IzinPenuh, Param: []Param{id},
			Ket: "Melepas replika dari server utamanya, supaya bisa ditulisi dan menggantikannya. Pakai saat server utama rusak. Tidak bisa dibatalkan, dan server utama yang lama tidak boleh dipakai lagi bersamaan. Aplikasi harus diarahkan sendiri ke alamat replika.",
			Jalan: func(ctx context.Context, a Arg) (any, error) {
				x, err := p.pluginReplikasi(a.S("id"), replikasiReplika)
				if err != nil {
					return nil, err
				}
				s, err := p.sqlPlugin(ctx, x, "SELECT CASE WHEN pg_is_in_recovery() THEN pg_promote(true, 60)::text ELSE 'sudah' END;")
				if err != nil {
					return nil, err
				}
				switch strings.TrimSpace(s) {
				case "sudah":
					return nil, galat(409, "server ini sudah menjadi server utama")
				case "true":
					return beres("%s sekarang server utama di port %d. Arahkan aplikasi ke port itu", x.Manifes.Nama, x.Port), nil
				}
				return nil, galat(504, "replika belum selesai menjadi server utama. Lihat catatannya")
			}},
	}
}
