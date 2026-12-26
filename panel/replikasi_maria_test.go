package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReplikasiMaria(t *testing.T) {
	t.Parallel()
	u := buatUji(t)
	utama, salinan := "/api/v1/mariadb/utama/replikasi", "/api/v1/mariadb/salinan/replikasi"
	mau := func(status int, izin, metode, jalur string, isi map[string]any) string {
		t.Helper()
		r, s := u.api(izin, metode, jalur, isi)
		if r.StatusCode != status {
			t.Errorf("%s %s: %d, mau %d: %s", metode, jalur, r.StatusCode, status, s)
		}
		return s
	}
	tugas := func(metode, jalur string, isi map[string]any) {
		t.Helper()
		if x := u.tungguTugas(mau(202, "penuh", metode, jalur, isi)); x.Galat != "" {
			t.Fatalf("%s %s: %s", metode, jalur, x.Galat)
		}
	}
	if d := urai(t, mau(200, "baca", "GET", utama, nil)); d["terbuka"] != false || d["mulai_ulang"] != true {
		t.Errorf("%v", d)
	}
	mau(403, "kelola", "POST", utama, nil) // memulai ulang server yang sedang dipakai
	mau(409, "kelola", "POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan", "dari": "utama"})
	mau(400, "kelola", "POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan"})
	mau(400, "kelola", "POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan", "alamat": "-x", "sandi": strings.Repeat("a", 32)})
	mau(400, "kelola", "POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan", "alamat": "192.0.2.5", "sandi": "a'b"})
	tugas("POST", utama, nil)
	d := urai(t, mau(200, "penuh", "POST", utama, nil))
	sandi, _ := d["sandi"].(string)
	if !polaSandiReplika.MatchString(sandi) {
		t.Fatalf("%v", d)
	}
	mau(409, "kelola", "POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan", "dari": "utama", "seri": "10.11"})
	// Seri menentukan image yang diunduh, sedangkan versinya laporan server lain. Yang bentuknya aneh ditolak sebelum memasang.
	versi := u.p.maria.(mariaDemo).versi
	asli := versi["utama"]
	for _, x := range []string{"", "11.8", "8.0.36", "11.8@sha256:0.1", "11.8 x.1", "x.y.z"} {
		versi["utama"] = x
		if s := mau(502, "kelola", "POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan", "dari": "utama"}); !strings.Contains(s, "Isi sendiri") {
			t.Errorf("%q: %s", x, s)
		}
	}
	tugas("POST", "/api/v1/mariadb-replika", map[string]any{"nama": "sendiri", "dari": "utama", "seri": "11.8"})
	tugas("DELETE", "/api/v1/mariadb/sendiri", nil)
	versi["utama"] = asli
	tugas("POST", "/api/v1/mariadb-replika", map[string]any{"nama": "salinan", "dari": "utama"})
	if s := mau(200, "baca", "GET", "/api/v1/mariadb", nil) + mau(200, "baca", "GET", utama, nil) + mau(200, "baca", "GET", salinan, nil); strings.Contains(s, sandi) {
		t.Error("sandi replikasi terlihat oleh izin baca")
	}
	if d := urai(t, mau(200, "baca", "GET", utama, nil)); len(d["replika"].([]any)) != 1 {
		t.Errorf("%v", d)
	}
	if d := urai(t, mau(200, "baca", "GET", salinan, nil)); d["peran"] != "replika" || d["tersambung"] != true {
		t.Errorf("%v", d)
	}
	// Cadangan harian melewati replika dari server di STB ini, jadi peringatannya juga.
	u.p.cadanganOtomatis(contextUji, time.Date(2026, 12, 24, 3, 5, 0, 0, time.Local))
	u.p.periksaCadangan(contextUji, func(_, _, _, judul string, a ...any) {
		if s := fmt.Sprintf(judul, a...); strings.Contains(s, "cadangan") {
			t.Error(s)
		}
	})
	s, err := u.p.spekMaria("salinan")
	if err != nil || s.Seri != "11.8" || s.IDServer < 1000 || s.Replika == nil || s.Replika.Alamat != "127.0.0.1" || s.Replika.Port != PortDB {
		t.Fatalf("%v %+v", err, s)
	}
	// Replika tidak boleh diubah lewat jalan mana pun.
	mau(409, "penuh", "POST", "/api/v1/database", map[string]any{"nama": "baru", "server": "salinan"})
	mau(409, "penuh", "POST", "/api/v1/database/sandi", map[string]any{"pengguna": "blog", "server": "salinan"})
	mau(409, "penuh", "DELETE", "/api/v1/database/blog?server=salinan", nil)
	mau(409, "penuh", "POST", "/api/v1/database/blog/salin", map[string]any{"ke": "salinan", "nama_baru": "x"})
	mau(409, "penuh", "POST", "/api/v1/dbm/blog/sql", map[string]any{"server": "salinan", "sql": "DROP TABLE x"})
	mau(409, "penuh", "POST", salinan, nil)
	mau(409, "penuh", "DELETE", utama, nil) // masih diikuti
	mau(403, "kelola", "POST", salinan+"/utama", nil)
	mau(409, "penuh", "POST", utama+"/utama", nil)
	tugas("POST", salinan+"/utama", nil)
	mau(409, "penuh", "POST", salinan+"/utama", nil)
	mau(200, "penuh", "POST", "/api/v1/database", map[string]any{"nama": "baru", "server": "salinan"})
	tugas("DELETE", utama, nil)
	mau(409, "penuh", "DELETE", utama, nil)
	tugas("POST", salinan, nil) // yang tadinya replika sekarang bisa diikuti
	if s, _ := u.p.spekMaria("salinan"); !s.Binlog || s.Replika != nil || u.p.sandiReplikaMaria("salinan") == "" {
		t.Errorf("%+v", s)
	}
	tugas("DELETE", "/api/v1/mariadb/salinan", nil)
	if u.p.sandiReplikaMaria("salinan") != "" {
		t.Error("sandi server yang dihapus masih tersimpan")
	}
}

func TestSetelanReplikaMaria(t *testing.T) {
	t.Parallel()
	biasa := argMaria(SpekMaria{Port: 3307, MemoriMB: 64, IDServer: 7})
	log := argMaria(SpekMaria{Port: 3307, MemoriMB: 64, IDServer: 7, Binlog: true})
	ikut := argMaria(SpekMaria{Port: 3307, MemoriMB: 64, IDServer: 7, Replika: &SumberReplika{}})
	if !slices.Contains(biasa, "--skip-log-bin") || slices.Contains(log, "--skip-log-bin") || !slices.Contains(log, "--sync-binlog=1") || !slices.Contains(log, "--server-id=7") || !slices.Contains(ikut, "--read-only=ON") || !slices.Contains(ikut, "--server-id=7") {
		t.Errorf("%v\n%v\n%v", biasa, log, ikut)
	}
	h := hasilDemo([]string{"Slave_IO_Running", "Slave_SQL_Running", "Seconds_Behind_Master", "Last_IO_Error", "Last_SQL_Error", "Master_Log_File", "Relay_Master_Log_File", "Read_Master_Log_Pos", "Exec_Master_Log_Pos"},
		[][]string{{"Connecting", "Yes", "12", "error connecting", "", "b.1", "b.1", "90", "80"}})
	if k, ada := uraiReplika(h); !ada || k.Tersambung || !k.Jalan || k.Tertinggal != 12 || k.Galat != "error connecting" || k.habis {
		t.Errorf("%+v", k)
	}
	if _, ada := uraiReplika(&HasilSQL{}); ada {
		t.Error("server biasa dikira replika")
	}
	// Nama database datang dari server utama, jadi tidak boleh terbaca sebagai opsi mariadb-dump.
	if a := argSalinDB([]string{"blog", "--result-file=x"}); !slices.Equal(a[len(a)-4:], []string{"--databases", "--", "blog", "--result-file=x"}) {
		t.Error(a)
	}
	if q := sqlSambungReplika(SumberReplika{Alamat: "192.0.2.5", Port: 3306, Sandi: "a"}, true); !strings.Contains(q, "MASTER_SSL=1,") || !strings.Contains(q, "MASTER_HOST='192.0.2.5'") {
		t.Error(q)
	}
}
