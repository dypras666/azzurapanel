// Ujian berbasis komputer (CBT) yang ditulis dengan Rust dan dipasang di panel sebagai program jadi (jenis biner).
// Halaman siswa mengikuti contoh cbt-offline: soal diunduh sekali lewat antrean, dikerjakan tanpa jaringan, lalu
// jawabannya dikirim lewat antrean lagi.
//
// Di atasnya ada halaman staf (/admin) dengan empat peran bawaan (admin, guru, wali kelas, pengawas) dan peran
// buatan admin. Ada bank soal, laporan, penerbitan ujian dari bank soal, pencatatan pelanggaran (siswa meninggalkan halaman ujian), dan kunci ujian
// yang hanya bisa dibuka pengawas.
//
// Semua data ada di folder aplikasi: data.jsonl (satu baris per kejadian peserta), soal.json (ujian yang sedang
// dipakai), bank.json, staf.json, dan setelan.json. Setelan lewat variabel lingkungan: PORT, KODE_UJIAN,
// SANDI_GURU (sandi akun "admin"; kalau kosong dibuatkan, disimpan di sandi-guru.txt, dan ditulis ke log),
// SELISIH_JAM (bawaan 7, WIB), MODE_DEMO (1: demo umum, lihat src/demo.rs).
mod demo;
mod sandi;

use serde_json::{json, Map, Value};
use std::collections::HashMap;
use std::fs;
use std::hash::{BuildHasher, Hasher};
use std::io::{BufRead, BufReader, BufWriter, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::sync::{Arc, Mutex};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

const BATAS_GILIRAN: u64 = 20_000;
const BATAS_DIAM: u64 = 30_000;
const MAKS_ANTRE: usize = 4000;
// Berapa perangkat yang mendapat giliran unduh atau kirim pada saat yang sama. Yang lain menunggu di antrean.
const JALUR: usize = 16;
const MAKS_SOAL: usize = 8 << 20;
const PEKERJA: usize = 4;
const BATAS_SESI: u64 = 12 * 3600 * 1000;
const PUTARAN: u32 = 50_000;
const MAKS_BANK: usize = 5000;
// Peran bawaan dan izinnya. Admin bisa menambah peran lain dari halaman staf (disimpan di peran.json).
const PERAN: [(&str, &str, &[&str]); 4] = [
    ("admin", "Admin", &["nilai", "kunci", "soal", "kelola"]),
    ("guru", "Guru", &["nilai", "soal"]),
    ("wali", "Wali kelas", &["nilai", "kelas"]),
    ("pengawas", "Pengawas", &["kunci"]),
];
const IZIN: [(&str, &str); 5] = [
    ("nilai", "Melihat nilai dan laporan, mengunduh hasil"),
    ("kunci", "Mengunci dan membuka kunci peserta"),
    (
        "soal",
        "Bank soal sendiri, menerbitkan ujian, mengoreksi esai",
    ),
    ("kelas", "Hanya melihat peserta di kelasnya sendiri"),
    (
        "kelola",
        "Akun, peran, setelan, semua soal, hapus dan pulihkan data",
    ),
];

// Kunci jawaban satu soal, menurut jenisnya.
enum Kunci {
    Satu(usize, i64), // pilihan ganda dan benar/salah: jumlah pilihan, nomor yang benar
    Banyak(usize, Vec<i64>), // pilihan ganda kompleks: semua nomor yang benar, urut
    Jodoh(usize, Vec<i64>), // menjodohkan: jumlah pilihan kanan, lalu pasangan tiap butir kiri
    Isian(Vec<String>), // isian singkat: jawaban yang diterima, sudah diratakan
    Esai,             // dinilai guru
}

struct Ujian {
    judul: String,
    menit: i64,
    soal: Vec<Kunci>,             // kunci tiap soal, urut menurut id mulai 1
    esai: HashMap<usize, String>, // pertanyaan soal esai, untuk halaman koreksi
    versi: String,
    paket: Vec<u8>, // paket soal tanpa kunci, sudah dimampatkan
}

#[derive(Default, Clone)]
struct Peserta {
    no: u64, // nomor urut, dipakai halaman staf supaya id rahasia peserta tidak ikut terkirim
    nama: String,
    nomor: String,
    kelas: String,
    langgar: i64,               // berapa kali meninggalkan halaman ujian
    dasar: i64,                 // jumlah pelanggaran saat kunci terakhir dibuka
    buka: i64,                  // berapa kali kuncinya dibuka pengawas
    kunci: bool,                // ujiannya sedang terkunci
    sebab: String,              // pelanggaran terakhir
    terlihat: u64,              // kabar terakhir dari perangkatnya, hanya di ingatan
    jawab: i64,                 // jumlah soal yang sudah dijawab menurut kabar terakhir
    bekerja: bool,              // sudah mulai mengerjakan
    mulai_ms: u64,              // kapan mulai mengerjakan, untuk menghitung waktu habis
    draf: Value,                // jawaban terakhir yang dikabarkan perangkatnya, hanya di ingatan
    lepas: bool,                // pengawas mengizinkan nomor ini pindah ke perangkat lain
    esai: Vec<(usize, String)>, // jawaban esai: nomor soal dan isinya
    skor: HashMap<usize, i64>,  // nilai esai dari guru, 0 sampai 100 per soal
    masuk: String,
    unduh: Option<String>,
    kirim: Option<String>,
    mulai: Option<i64>,
    selesai: Option<i64>,
    benar: Option<i64>,
    jumlah: Option<i64>,
}

struct Tiket {
    id: String,
    peserta: String,
    kirim: bool,
    sentuh: u64,
    giliran: u64,
}

#[derive(Clone)]
struct Sesi {
    nama: String,
    tampil: String,
    peran: String,
    kelas: String,
    sentuh: u64,
}

struct Negara {
    ujian: Ujian,
    peserta: HashMap<String, Peserta>,
    urut: u64,
    akun: Vec<Value>,      // nama, tampil, peran, kelas, garam, sandi (turunan)
    peran: Vec<Value>,     // peran buatan admin: id, nama, izin
    daftar: Vec<Value>, // daftar peserta resmi: nomor, nama, kelas, sandi. Kosong berarti siswa mengisi sendiri
    lain: Value,        // setelan lain: buka, tutup, kkm, acak, penuh
    tertutup: Vec<String>, // kelas yang ujiannya sedang ditutup pengawas; "*" berarti semua kelas
    bank: Vec<Value>,   // id, mapel, tanya, gambar, pilihan, kunci, pemilik, ubah
    bank_urut: u64,
    batas: i64, // pelanggaran sebelum ujian terkunci, 0 berarti tidak pernah dikunci
    kelas: Vec<String>, // daftar kelas untuk pilihan di halaman siswa, boleh kosong
    sesi: HashMap<String, Sesi>,
    gagal: HashMap<String, (u32, u64)>, // percobaan masuk yang gagal per nama pengguna
    antre: Vec<Tiket>,
    catatan: fs::File,
    sandi: String,
    kode: String,
    demo: demo::Demo,
}

struct Jawab {
    status: u16,
    jenis: &'static str,
    tajuk: &'static str,
    isi: Vec<u8>,
}

fn kini() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis() as u64)
        .unwrap_or(0)
}

// waktu_lokal memberi "2026-12-24 14:03:05" dalam WIB (atau selisih jam dari variabel SELISIH_JAM).
fn waktu_lokal() -> String {
    waktu(kini())
}

fn waktu(ms: u64) -> String {
    let selisih: i64 = std::env::var("SELISIH_JAM")
        .ok()
        .and_then(|x| x.parse().ok())
        .unwrap_or(7);
    let d = (ms / 1000) as i64 + selisih * 3600;
    let (hari, sisa) = (d.div_euclid(86400), d.rem_euclid(86400));
    let z = hari + 719468;
    let era = z.div_euclid(146097);
    let doe = z.rem_euclid(146097);
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let tgl = doy - (153 * mp + 2) / 5 + 1;
    let bln = if mp < 10 { mp + 3 } else { mp - 9 };
    let thn = yoe + era * 400 + if bln <= 2 { 1 } else { 0 };
    format!(
        "{thn:04}-{bln:02}-{tgl:02} {:02}:{:02}:{:02}",
        sisa / 3600,
        sisa / 60 % 60,
        sisa % 60
    )
}

// acak mengambil bita acak dari sistem. Kalau /dev/urandom tidak ada (bukan Linux), dipakai benih acak pustaka standar.
fn acak(bita: usize) -> String {
    let mut b = vec![0u8; bita];
    let dari_sistem = fs::File::open("/dev/urandom").and_then(|mut f| f.read_exact(&mut b));
    if dari_sistem.is_err() {
        for x in b.chunks_mut(8) {
            let mut h = std::collections::hash_map::RandomState::new().build_hasher();
            h.write_u64(kini());
            let v = h.finish().to_le_bytes();
            x.copy_from_slice(&v[..x.len()]);
        }
    }
    sandi::heks(&b)
}

fn sama(a: &str, b: &str) -> bool {
    let (a, b) = (a.as_bytes(), b.as_bytes());
    a.len() == b.len() && a.iter().zip(b).fold(0u8, |x, (p, q)| x | (p ^ q)) == 0
}

fn basis36(mut n: u64) -> String {
    let mut s = Vec::new();
    while n > 0 || s.is_empty() {
        s.push(b"0123456789abcdefghijklmnopqrstuvwxyz"[(n % 36) as usize]);
        n /= 36;
    }
    s.reverse();
    String::from_utf8(s).unwrap()
}

fn teks(b: &Value, kunci: &str, maks: usize) -> String {
    b.get(kunci)
        .and_then(Value::as_str)
        .map(|s| s.trim().chars().take(maks).collect())
        .unwrap_or_default()
}

// ---- soal ----

// ratakan membuat jawaban isian mudah dibandingkan: huruf kecil, spasi berlebih dibuang.
fn ratakan(s: &str) -> String {
    s.to_lowercase()
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
}

fn daftar_teks(v: &Value, min: usize, maks: usize) -> Option<Vec<String>> {
    let a = v.as_array().filter(|a| (min..=maks).contains(&a.len()))?;
    a.iter()
        .map(|x| {
            x.as_str()
                .map(str::trim)
                .filter(|t| !t.is_empty() && t.len() <= 2000)
                .map(String::from)
        })
        .collect()
}

// daftar_nomor membaca kunci berupa beberapa nomor yang semuanya harus di bawah batas dan tidak kembar.
fn daftar_nomor(v: &Value, batas: usize) -> Option<Vec<i64>> {
    let a: Vec<i64> = v
        .as_array()?
        .iter()
        .map(|x| x.as_i64().filter(|k| *k >= 0 && (*k as usize) < batas))
        .collect::<Option<_>>()?;
    let mut urut = a.clone();
    urut.sort();
    urut.dedup();
    (urut.len() == a.len() && !a.is_empty()).then_some(a)
}

// periksa_soal memeriksa satu butir soal dan mengembalikan isinya yang sudah bersih. Jenisnya: pg (pilihan ganda,
// bawaan), pgk (pilihan ganda kompleks), bs (benar/salah), jodoh (menjodohkan), isian (isian singkat), esai.
fn periksa_soal(s: &Value, no: &str) -> Result<Map<String, Value>, String> {
    let tanya = s
        .get("tanya")
        .and_then(Value::as_str)
        .map(str::trim)
        .filter(|t| !t.is_empty() && t.len() <= 20_000)
        .ok_or(format!("{no}: tanya wajib diisi"))?;
    let mut butir = Map::new();
    butir.insert("tanya".into(), json!(tanya));
    if let Some(g) = s.get("gambar").filter(|g| !g.is_null() && *g != "") {
        let sah = g.as_str().is_some_and(|g| {
            ["png", "jpeg", "webp", "svg+xml"].iter().any(|j| {
                g.strip_prefix("data:image/")
                    .and_then(|r| r.strip_prefix(j))
                    .is_some_and(|r| r.starts_with(';') || r.starts_with(','))
            })
        });
        if !sah {
            return Err(format!(
                "{no}: gambar harus berupa data:image (PNG, JPEG, WebP, atau SVG)"
            ));
        }
        butir.insert("gambar".into(), g.clone());
    }
    let jenis = s.get("jenis").and_then(Value::as_str).unwrap_or("pg");
    let pilihan =
        || daftar_teks(&s["pilihan"], 2, 6).ok_or(format!("{no}: pilihan harus 2 sampai 6 teks"));
    match jenis {
        "pg" => {
            let p = pilihan()?;
            let k = s["kunci"]
                .as_i64()
                .filter(|k| *k >= 0 && (*k as usize) < p.len())
                .ok_or(format!(
                    "{no}: kunci harus nomor pilihan yang benar, dihitung dari 0"
                ))?;
            butir.insert("pilihan".into(), json!(p));
            butir.insert("kunci".into(), json!(k));
        }
        "bs" => {
            let k = s["kunci"]
                .as_i64()
                .filter(|k| (0..=1).contains(k))
                .ok_or(format!("{no}: kunci harus 0 (benar) atau 1 (salah)"))?;
            butir.insert("pilihan".into(), json!(["Benar", "Salah"]));
            butir.insert("kunci".into(), json!(k));
        }
        "pgk" => {
            let p = pilihan()?;
            let mut k = daftar_nomor(&s["kunci"], p.len()).ok_or(format!(
                "{no}: kunci harus daftar nomor pilihan yang benar, dihitung dari 0"
            ))?;
            k.sort();
            butir.insert("pilihan".into(), json!(p));
            butir.insert("kunci".into(), json!(k));
        }
        "jodoh" => {
            let kiri =
                daftar_teks(&s["kiri"], 2, 8).ok_or(format!("{no}: kiri harus 2 sampai 8 teks"))?;
            let kanan = daftar_teks(&s["kanan"], kiri.len(), 8).ok_or(format!(
                "{no}: kanan harus teks sebanyak kiri atau lebih, paling banyak 8"
            ))?;
            let k = daftar_nomor(&s["kunci"], kanan.len())
                .filter(|k| k.len() == kiri.len())
                .ok_or(format!(
                    "{no}: kunci harus nomor pasangan di kanan untuk tiap butir kiri"
                ))?;
            butir.insert("kiri".into(), json!(kiri));
            butir.insert("kanan".into(), json!(kanan));
            butir.insert("kunci".into(), json!(k));
        }
        "isian" => {
            let satu = json!([s["kunci"]]);
            let k = daftar_teks(
                if s["kunci"].is_string() {
                    &satu
                } else {
                    &s["kunci"]
                },
                1,
                10,
            )
            .filter(|k| k.iter().all(|t| t.chars().count() <= 200))
            .ok_or(format!(
                "{no}: kunci harus 1 sampai 10 jawaban yang diterima"
            ))?;
            butir.insert("kunci".into(), json!(k));
        }
        "esai" => {}
        _ => return Err(format!("{no}: jenis soal \"{jenis}\" tidak dikenal")),
    }
    if jenis != "pg" {
        butir.insert("jenis".into(), json!(jenis));
    }
    Ok(butir)
}

fn kunci_dari(b: &Map<String, Value>) -> Kunci {
    let nomor = |v: &Value| -> Vec<i64> {
        v.as_array()
            .into_iter()
            .flatten()
            .filter_map(Value::as_i64)
            .collect()
    };
    let banyak = |k: &str| b.get(k).and_then(Value::as_array).map_or(0, Vec::len);
    match b.get("jenis").and_then(Value::as_str).unwrap_or("pg") {
        "pgk" => Kunci::Banyak(banyak("pilihan"), nomor(&b["kunci"])),
        "jodoh" => Kunci::Jodoh(banyak("kanan"), nomor(&b["kunci"])),
        "isian" => Kunci::Isian(
            b["kunci"]
                .as_array()
                .into_iter()
                .flatten()
                .filter_map(Value::as_str)
                .map(ratakan)
                .collect(),
        ),
        "esai" => Kunci::Esai,
        _ => Kunci::Satu(banyak("pilihan"), b["kunci"].as_i64().unwrap_or(0)),
    }
}

fn periksa_ujian(x: &Value) -> Result<(Ujian, Value), String> {
    let judul = x
        .get("judul")
        .and_then(Value::as_str)
        .map(str::trim)
        .unwrap_or("");
    if judul.is_empty() || judul.chars().count() > 120 {
        return Err("judul wajib diisi, paling banyak 120 huruf".into());
    }
    let menit = x
        .get("menit")
        .and_then(Value::as_i64)
        .filter(|m| (1..=600).contains(m))
        .ok_or("menit harus angka 1 sampai 600")?;
    let daftar = x
        .get("soal")
        .and_then(Value::as_array)
        .filter(|s| !s.is_empty() && s.len() <= 500)
        .ok_or("soal harus berisi 1 sampai 500 butir")?;
    let (mut soal, mut lengkap, mut polos) = (Vec::new(), Vec::new(), Vec::new());
    let mut esai = HashMap::new();
    for (i, s) in daftar.iter().enumerate() {
        let mut butir = periksa_soal(s, &format!("soal ke-{}", i + 1))?;
        let k = kunci_dari(&butir);
        if matches!(k, Kunci::Esai) {
            esai.insert(i + 1, butir["tanya"].as_str().unwrap_or("").to_string());
        }
        soal.push(k);
        butir.insert("id".into(), json!(i + 1));
        lengkap.push(Value::Object(butir.clone()));
        butir.remove("kunci");
        polos.push(Value::Object(butir));
    }
    let isi =
        serde_json::to_string(&json!({ "judul": judul, "menit": menit, "soal": polos })).unwrap();
    let versi = basis36(isi.bytes().fold(0xcbf29ce484222325u64, |h, b| {
        (h ^ b as u64).wrapping_mul(0x100000001b3)
    }));
    let kirim = serde_json::to_vec(
        &json!({ "versi": versi, "judul": judul, "menit": menit, "soal": polos }),
    )
    .unwrap();
    let paket = miniz_oxide::deflate::compress_to_vec_zlib(&kirim, 9);
    Ok((
        Ujian {
            judul: judul.into(),
            menit,
            soal,
            esai,
            versi,
            paket,
        },
        json!({ "judul": judul, "menit": menit, "soal": lengkap }),
    ))
}

// contoh_ujian membuat 40 soal bergambar, supaya paketnya cukup besar untuk mencoba antrean unduh.
fn contoh_ujian() -> Value {
    let persen = |s: &str| -> String {
        s.bytes()
            .map(|b| {
                if b.is_ascii_alphanumeric() || b"-_.!~*'()".contains(&b) {
                    (b as char).to_string()
                } else {
                    format!("%{b:02X}")
                }
            })
            .collect()
    };
    let soal: Vec<Value> = (0..40i64).map(|i| {
        let data: Vec<i64> = (0..6).map(|j| 10 + (i * 37 + j * 53) % 80).collect();
        let batang: String = data.iter().enumerate().map(|(j, v)| {
            let (x, t) = (j as i64 * 46, *v as f64 * 1.5);
            format!(r#"<rect x="{}" y="{}" width="34" height="{t}" rx="3" fill="hsl(40 12% {}%)"/><text x="{}" y="166" font-size="12" text-anchor="middle">{}</text><text x="{}" y="{}" font-size="11" text-anchor="middle">{v}</text>"#,
                20 + x, 150.0 - t, 25 + (i * 29 + j as i64 * 40) % 45, 37 + x, b"ABCDEF"[j] as char, 37 + x, 144.0 - t)
        }).collect();
        let svg = format!(r##"<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 172" font-family="sans-serif"><rect width="300" height="172" fill="#fff"/><line x1="12" y1="150" x2="292" y2="150" stroke="#888"/>{batang}</svg>"##);
        let (tanya, benar) = match i % 4 {
            0 => ("Berapa jumlah nilai batang A dan F pada diagram?", data[0] + data[5]),
            1 => ("Berapa selisih nilai tertinggi dan terendah pada diagram?", data.iter().max().unwrap() - data.iter().min().unwrap()),
            2 => ("Berapa jumlah seluruh nilai pada diagram?", data.iter().sum()),
            _ => ("Berapa hasil kali nilai batang B dan 3, dikurangi nilai batang C?", data[1] * 3 - data[2]),
        };
        let kunci = i * 7 % 4;
        let pilihan: Vec<String> = (0..4).map(|k| (benar + (k - kunci) * (3 + i % 5)).to_string()).collect();
        json!({ "tanya": tanya, "gambar": format!("data:image/svg+xml,{}", persen(&svg)), "pilihan": pilihan, "kunci": kunci })
    }).collect();
    json!({ "judul": "Contoh Ujian Matematika", "menit": 60, "soal": soal })
}

fn muat_ujian() -> Result<Ujian, String> {
    if !std::path::Path::new("soal.json").exists() {
        let (_, lengkap) = periksa_ujian(&contoh_ujian())?;
        fs::write("soal.json", serde_json::to_vec_pretty(&lengkap).unwrap())
            .map_err(|e| format!("soal.json tidak bisa ditulis: {e}"))?;
    }
    let b = fs::read("soal.json").map_err(|e| format!("soal.json tidak terbaca: {e}"))?;
    let v: Value = serde_json::from_slice(&b).map_err(|e| format!("soal.json bukan JSON: {e}"))?;
    Ok(periksa_ujian(&v)?.0)
}

// ---- catatan di disk ----

impl Negara {
    fn catat(&mut self, baris: Value, pastikan: bool) {
        let baris = baris.to_string();
        if !self.demo.boleh_catat(baris.len()) {
            return;
        }
        let _ = writeln!(self.catatan, "{baris}");
        if pastikan {
            let _ = self.catatan.sync_data(); // hanya kiriman jawaban yang dipastikan sampai ke microSD
        }
    }

    // rapikan membuang tiket yang ditinggal. Dipanggil di setiap permintaan, jadi tidak perlu pengatur waktu.
    fn rapikan(&mut self, kini: u64) {
        self.antre.retain(|t| {
            kini - t.sentuh <= BATAS_DIAM && (t.giliran == 0 || kini - t.giliran <= BATAS_GILIRAN)
        });
        for t in self.antre.iter_mut().take(JALUR) {
            if t.giliran == 0 {
                t.giliran = kini;
            }
        }
    }

    fn lepas(&mut self, id: &str) {
        self.antre.retain(|t| t.id != id);
        self.rapikan(kini());
    }

    fn keadaan_tiket(&self, id: &str) -> Value {
        // Posisi 0 berarti sudah giliran. Selebihnya: berapa perangkat lagi sebelum mendapat jalur.
        let letak = self.antre.iter().position(|t| t.id == id).unwrap_or(0);
        let posisi = (letak + 1).saturating_sub(JALUR);
        let tunggu = if posisi == 0 {
            0
        } else {
            (250 + (posisi - 1) * 30).min(8000)
        };
        json!({ "tiket": id, "posisi": posisi, "antre": self.antre.len(), "tunggu": tunggu })
    }

    // giliran mengembalikan pemilik tiket kalau tiket itu memang yang paling depan dan jenisnya cocok.
    fn giliran(&mut self, id: &str, kirim: bool) -> Option<String> {
        let k = kini();
        self.rapikan(k);
        let t = self
            .antre
            .iter_mut()
            .take(JALUR)
            .find(|t| t.id == id && t.kirim == kirim)?;
        t.sentuh = k;
        Some(t.peserta.clone())
    }
}

fn putar_ulang(peserta: &mut HashMap<String, Peserta>, urut: &mut u64) {
    let Ok(f) = fs::File::open("data.jsonl") else {
        return;
    };
    for baris in BufReader::new(f).lines().map_while(Result::ok) {
        let Ok(v) = serde_json::from_str::<Value>(&baris) else {
            continue;
        };
        let (id, w) = (teks(&v, "id", 64), teks(&v, "w", 32));
        match v["t"].as_str() {
            Some("masuk") => {
                let p = peserta.entry(id).or_insert_with(|| {
                    *urut += 1;
                    Peserta {
                        no: *urut,
                        masuk: w,
                        ..Default::default()
                    }
                });
                p.nama = teks(&v, "nama", 60);
                p.nomor = teks(&v, "nomor", 20);
                p.kelas = teks(&v, "kelas", 30);
            }
            Some("langgar") => {
                if let Some(p) = peserta.get_mut(&id) {
                    p.langgar = v["jumlah"].as_i64().unwrap_or(p.langgar);
                    p.sebab = teks(&v, "jenis", 40);
                    p.kunci = p.kunci || v["kunci"] == true;
                }
            }
            Some("mulai") => {
                if let Some(p) = peserta.get_mut(&id) {
                    (p.bekerja, p.mulai_ms) = (true, v["ms"].as_u64().unwrap_or(0));
                    p.jawab = v["jawab"].as_i64().unwrap_or(0); // hanya ada di data awal mode demo
                }
            }
            Some("pindah") => {
                if let Some(p) = peserta.remove(&id) {
                    peserta.insert(teks(&v, "ke", 64), p);
                }
            }
            Some("lepas") => {
                if let Some(p) = peserta.get_mut(&id) {
                    p.lepas = true
                }
            }
            Some("skor") => {
                if let (Some(p), Some(no), Some(x)) =
                    (peserta.get_mut(&id), v["no"].as_u64(), v["skor"].as_i64())
                {
                    p.skor.insert(no as usize, x);
                }
            }
            Some("kunci") => {
                if let Some(p) = peserta.get_mut(&id) {
                    p.kunci = v["kunci"] == true;
                    p.dasar = v["dasar"].as_i64().unwrap_or(p.dasar);
                    p.buka = v["buka"].as_i64().unwrap_or(p.buka);
                }
            }
            Some("unduh") => {
                if let Some(p) = peserta.get_mut(&id) {
                    p.unduh = Some(w)
                }
            }
            Some("kirim") => {
                if let Some(p) = peserta.get_mut(&id) {
                    (p.kirim, p.mulai, p.selesai, p.benar, p.jumlah) = (
                        Some(w),
                        v["mulai"].as_i64(),
                        v["selesai"].as_i64(),
                        v["benar"].as_i64(),
                        v["jumlah"].as_i64(),
                    );
                    p.jawab = p.jawab.max(p.jumlah.unwrap_or(0));
                    p.esai = v["esai"]
                        .as_object()
                        .into_iter()
                        .flatten()
                        .filter_map(|(no, x)| Some((no.parse().ok()?, x.as_str()?.to_string())))
                        .collect();
                    p.esai.sort();
                    p.skor.clear();
                }
            }
            Some("hapus") => {
                peserta.clear();
                *urut = 0;
            }
            _ => {}
        }
    }
}

// ---- jawaban ----

fn js(isi: Value, status: u16) -> Jawab {
    Jawab {
        status,
        jenis: "application/json",
        tajuk: "Cache-Control: no-store\r\n",
        isi: isi.to_string().into_bytes(),
    }
}
fn galat(status: u16, pesan: &str) -> Jawab {
    js(json!({ "galat": pesan }), status)
}
// nilai menghitung nilai 0 sampai 100 dengan satu angka di belakang koma. Esai menyumbang sesuai skor dari guru.
fn nilai(p: &Peserta) -> Value {
    match (p.benar, p.jumlah) {
        (Some(b), Some(j)) if j > 0 => {
            let esai: i64 = p.skor.values().sum();
            let n = ((b as f64 + esai as f64 / 100.0) / j as f64 * 1000.0).round() / 10.0;
            if n.fract() == 0.0 {
                json!(n as i64)
            } else {
                json!(n)
            }
        }
        _ => Value::Null,
    }
}
// belum menghitung esai yang belum dikoreksi guru.
fn belum(p: &Peserta) -> usize {
    p.esai
        .iter()
        .filter(|(no, _)| !p.skor.contains_key(no))
        .count()
}
// hasil_siswa adalah yang dilihat siswa setelah mengirim. Selama masih ada esai yang belum dikoreksi, nilainya ditahan.
// periksa_jawaban menilai jawaban satu peserta: jumlah benar, jawaban yang sudah dirapikan, dan tulisan esainya.
fn periksa_jawaban(
    soal: &[Kunci],
    jawaban: &Value,
) -> (i64, Map<String, Value>, Vec<(usize, String)>) {
    let (mut benar, mut bersih, mut esai) = (0i64, Map::new(), Vec::new());
    for (i, kunci) in soal.iter().enumerate() {
        let no = (i + 1).to_string();
        let j = &jawaban[&no];
        let sah = |x: &i64, batas: usize| *x >= 0 && (*x as usize) < batas;
        match kunci {
            Kunci::Satu(pilihan, k) => {
                if let Some(x) = j.as_i64().filter(|x| sah(x, *pilihan)) {
                    benar += (x == *k) as i64;
                    bersih.insert(no, json!(x));
                }
            }
            Kunci::Banyak(pilihan, k) => {
                let mut x: Vec<i64> = j
                    .as_array()
                    .into_iter()
                    .flatten()
                    .filter_map(Value::as_i64)
                    .filter(|x| sah(x, *pilihan))
                    .collect();
                x.sort();
                x.dedup();
                if !x.is_empty() {
                    benar += (x == *k) as i64;
                    bersih.insert(no, json!(x));
                }
            }
            Kunci::Jodoh(kanan, k) => {
                let x: Vec<i64> = (0..k.len())
                    .map(|u| {
                        j.get(u)
                            .and_then(Value::as_i64)
                            .filter(|x| sah(x, *kanan))
                            .unwrap_or(-1)
                    })
                    .collect();
                if x.iter().any(|x| *x >= 0) {
                    benar += (x == *k) as i64;
                    bersih.insert(no, json!(x));
                }
            }
            Kunci::Isian(k) => {
                let x: String = j.as_str().unwrap_or("").trim().chars().take(200).collect();
                if !x.is_empty() {
                    benar += k.contains(&ratakan(&x)) as i64;
                    bersih.insert(no, json!(x));
                }
            }
            Kunci::Esai => {
                let x: String = j.as_str().unwrap_or("").trim().chars().take(5000).collect();
                if !x.is_empty() {
                    esai.push((i + 1, x));
                }
            }
        }
    }
    (benar, bersih, esai)
}

// kumpulkan mencatat jawaban sebagai kiriman akhir peserta. Dipakai saat siswa mengirim sendiri, dan saat
// pengawas mengumpulkan jawaban terakhir yang dikabarkan perangkat siswa (oleh berisi nama stafnya).
fn kumpulkan(
    n: &mut Negara,
    id: &str,
    jawaban: &Value,
    mulai: Option<i64>,
    selesai: Option<i64>,
    oleh: Option<&str>,
) -> Value {
    let (benar, bersih, esai) = periksa_jawaban(&n.ujian.soal, jawaban);
    let (w, jumlah) = (waktu_lokal(), n.ujian.soal.len() as i64);
    let Some(p) = n.peserta.get_mut(id) else {
        return Value::Null;
    };
    (p.kirim, p.mulai, p.selesai, p.benar, p.jumlah) =
        (Some(w.clone()), mulai, selesai, Some(benar), Some(jumlah));
    p.esai = esai;
    p.skor.clear();
    p.draf = Value::Null;
    let tulisan: Map<String, Value> = p
        .esai
        .iter()
        .map(|(no, x)| (no.to_string(), json!(x)))
        .collect();
    let baris = json!({ "t": "kirim", "id": id, "w": w, "mulai": p.mulai, "selesai": p.selesai, "jawaban": bersih, "esai": tulisan, "benar": benar, "jumlah": jumlah, "oleh": oleh });
    let jawab = hasil_siswa(p);
    n.catat(baris, true);
    jawab
}

fn hasil_siswa(p: &Peserta) -> Value {
    let tunggu = belum(p);
    json!({ "terkirim": p.kirim.is_some(), "benar": p.benar, "jumlah": p.jumlah, "esai": tunggu,
        "nilai": if tunggu > 0 { Value::Null } else { nilai(p) } })
}
fn urai(badan: &[u8]) -> Value {
    serde_json::from_slice::<Value>(badan)
        .ok()
        .filter(Value::is_object)
        .unwrap_or(Value::Null)
}
fn hex(s: &str, n: usize) -> bool {
    s.len() == n
        && s.bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
}

fn api(n: &Mutex<Negara>, cara: &str, jalur: &str, tanya: &str, izin: &str, badan: &[u8]) -> Jawab {
    if (cara, jalur) == ("POST", "/api/staf/masuk") {
        return masuk_staf(n, badan); // menghitung turunan sandi di luar kunci bersama
    }
    let mut n = n.lock().unwrap_or_else(|e| e.into_inner());
    let n = &mut *n;
    demo::periksa(n);
    match (cara, jalur) {
        ("GET", "/api/ujian") => Jawab {
            // Di demo, halaman lain boleh menanyakan apakah server ini sedang hidup.
            tajuk: if demo::nyala() {
                "Access-Control-Allow-Origin: *\r\nCache-Control: no-store\r\n"
            } else {
                "Cache-Control: no-store\r\n"
            },
            ..js(
                json!({ "judul": n.ujian.judul, "menit": n.ujian.menit, "soal": n.ujian.soal.len(), "versi": n.ujian.versi, "ukuran": n.ujian.paket.len(), "kode": !n.kode.is_empty(), "kelas": n.kelas, "batas": n.batas,
                "daftar": !n.daftar.is_empty(), "buka": n.lain["buka"], "tutup": n.lain["tutup"], "acak": n.lain["acak"], "penuh": n.lain["penuh"], "demo": demo::kabar(n) }),
                200,
            )
        },
        ("POST", "/api/masuk") => {
            let b = urai(badan);
            let (id, mut nama, mut nomor, mut kelas) = (
                teks(&b, "id", 64),
                teks(&b, "nama", 60),
                teks(&b, "nomor", 20),
                teks(&b, "kelas", 30),
            );
            let resmi = !n.daftar.is_empty();
            if !hex(&id, 32) || nomor.is_empty() || (nama.is_empty() && !resmi) {
                return galat(400, "nama dan nomor peserta wajib diisi");
            }
            if demo::nyala() && !resmi {
                (nama, nomor) = match demo::tamu(n, &id) {
                    Ok(x) => x,
                    Err(j) => return j,
                };
            }
            if !n.kode.is_empty() && !sama(&teks(&b, "kode", 64), &n.kode) {
                return galat(403, "kode ujian salah");
            }
            let w = waktu_lokal();
            // Jadwal: sebelum jam buka tidak ada yang bisa masuk; setelah jam tutup hanya yang sudah mengunduh soal.
            let jam = |kunci: &str| n.lain[kunci].as_str().unwrap_or("").replace('T', " ");
            let (buka, tutup) = (jam("buka"), jam("tutup"));
            if !buka.is_empty() && w < buka {
                return galat(403, &format!("ujian belum dibuka, mulai {buka}"));
            }
            if !tutup.is_empty()
                && w > tutup
                && !n.peserta.get(&id).is_some_and(|p| p.unduh.is_some())
            {
                return galat(403, "ujian sudah ditutup");
            }
            if resmi {
                // Daftar peserta resmi: nomor dan sandi harus cocok, nama dan kelas diambil dari daftar.
                let k = kini();
                let kunci_gagal = format!("siswa:{}", nomor.to_lowercase());
                if n.gagal
                    .get(&kunci_gagal)
                    .is_some_and(|g| g.0 >= 5 && k < g.1)
                {
                    return galat(429, "terlalu banyak percobaan, tunggu satu menit");
                }
                let d = n.daftar.iter().find(|d| {
                    d["nomor"]
                        .as_str()
                        .is_some_and(|x| x.eq_ignore_ascii_case(&nomor))
                });
                let Some(d) = d.filter(|d| {
                    sama(
                        &teks(&b, "sandi", 40).to_uppercase(),
                        d["sandi"].as_str().unwrap_or(""),
                    )
                }) else {
                    let g = n.gagal.entry(kunci_gagal).or_insert((0, 0));
                    *g = (g.0 + 1, k + 60_000);
                    return galat(403, "nomor peserta atau sandi salah");
                };
                (nama, kelas) = (teks(d, "nama", 60), teks(d, "kelas", 30));
                n.gagal.remove(&kunci_gagal);
                // Satu nomor satu perangkat. Pindah perangkat boleh kalau belum mengunduh soal atau sudah dilepas pengawas.
                let lama = n
                    .peserta
                    .iter()
                    .find(|(i, p)| **i != id && p.nomor.eq_ignore_ascii_case(&nomor))
                    .map(|(i, p)| (i.clone(), p.lepas || p.unduh.is_none()));
                if let Some((lama, boleh)) = lama {
                    if !boleh {
                        return galat(409, "nomor ini sedang dipakai di perangkat lain. Minta pengawas melepasnya dulu");
                    }
                    if let Some(mut p) = n.peserta.remove(&lama) {
                        p.lepas = false;
                        n.peserta.insert(id.clone(), p);
                        n.catat(json!({ "t": "pindah", "id": lama, "ke": id, "w": w }), true);
                    }
                }
            } else if !n.kelas.is_empty() && !n.kelas.contains(&kelas) {
                return galat(400, "pilih kelasmu dari daftar");
            }
            if tertutup(&n.tertutup, &kelas)
                && !n.peserta.get(&id).is_some_and(|p| p.unduh.is_some())
            {
                return galat(
                    403,
                    "ujian untuk kelasmu sedang ditutup. Tunggu dibuka pengawas",
                );
            }
            let urut = &mut n.urut;
            let p = n.peserta.entry(id.clone()).or_insert_with(|| {
                *urut += 1;
                Peserta {
                    no: *urut,
                    masuk: w.clone(),
                    ..Default::default()
                }
            });
            (p.nama, p.nomor, p.kelas) = (nama.clone(), nomor.clone(), kelas.clone());
            p.terlihat = kini();
            let p = p.clone();
            n.catat(
                json!({ "t": "masuk", "id": id, "nama": nama, "nomor": nomor, "kelas": kelas, "w": w }),
                false,
            );
            let mut j = hasil_siswa(&p);
            j["versi"] = json!(n.ujian.versi);
            j["batas"] = json!(n.batas);
            j["kunci"] = json!(p.kunci);
            j["dasar"] = json!(p.dasar);
            (j["nama"], j["kelas"]) = (json!(p.nama), json!(p.kelas));
            js(j, 200)
        }
        // Kabar dari perangkat siswa selama mengerjakan: jumlah pelanggaran dan soal terjawab. Jawabannya memberi
        // tahu apakah ujiannya sedang terkunci. Server yang memutuskan, supaya pengawas bisa membuka kuncinya.
        ("POST", "/api/kabar") => {
            let b = urai(badan);
            let id = teks(&b, "peserta", 64);
            let batas = n.batas;
            let Some(p) = n.peserta.get_mut(&id) else {
                return galat(401, "masuk dulu");
            };
            p.terlihat = kini();
            if let Some(j) = b["jawab"].as_i64() {
                p.jawab = j.clamp(0, 500);
            }
            // Dua kejadian untuk log: pertama kali mengerjakan, dan tersambung lagi setelah lama tanpa jaringan.
            let mut log = Vec::new();
            if !p.bekerja {
                (p.bekerja, p.mulai_ms) = (true, kini());
                log.push(json!({ "t": "mulai", "id": id, "ms": p.mulai_ms, "w": waktu_lokal() }));
            }
            if b["jawaban"].is_object() && p.kirim.is_none() {
                p.draf = b["jawaban"].clone(); // dipakai kalau pengawas harus mengumpulkan jawabannya
            }
            let putus = b["putus"].as_i64().unwrap_or(0).clamp(0, 86_400);
            if putus >= 45 {
                log.push(json!({ "t": "sambung", "id": id, "lama": putus, "w": waktu_lokal() }));
            }
            let jumlah = b["langgar"].as_i64().unwrap_or(0).clamp(0, 9999);
            let mut baris = None;
            if jumlah > p.langgar {
                p.langgar = jumlah;
                p.sebab = teks(&b, "jenis", 40);
                if batas > 0 && p.kirim.is_none() && p.langgar - p.dasar >= batas {
                    p.kunci = true;
                }
                baris = Some(
                    json!({ "t": "langgar", "id": id, "jumlah": jumlah, "jenis": p.sebab, "kunci": p.kunci, "w": waktu_lokal() }),
                );
            }
            // Kelas yang ditutup pengawas: yang sedang mengerjakan ikut tertahan sampai dibuka lagi.
            let ditutup = p.kirim.is_none() && tertutup(&n.tertutup, &p.kelas);
            let jawab = json!({ "kunci": p.kunci || ditutup, "ditutup": ditutup, "dasar": p.dasar, "batas": batas, "terkirim": p.kirim.is_some() });
            for x in log {
                n.catat(x, false);
            }
            if let Some(x) = baris {
                n.catat(x, false);
            }
            js(jawab, 200)
        }
        ("POST", "/api/antre") => {
            let b = urai(badan);
            let kirim = b["jenis"] == "kirim";
            let id = teks(&b, "peserta", 64);
            let Some(p) = n.peserta.get(&id) else {
                return galat(401, "masuk dulu");
            };
            if !kirim && tertutup(&n.tertutup, &p.kelas) {
                return galat(
                    403,
                    "ujian untuk kelasmu sedang ditutup. Tunggu dibuka pengawas",
                );
            }
            let k = kini();
            n.rapikan(k);
            let tiket = match n
                .antre
                .iter_mut()
                .find(|t| t.peserta == id && t.kirim == kirim)
            {
                Some(t) => {
                    t.sentuh = k;
                    t.id.clone()
                }
                None => {
                    if n.antre.len() >= MAKS_ANTRE {
                        return galat(503, "antrean penuh, coba lagi sebentar");
                    }
                    let t = Tiket {
                        id: acak(8),
                        peserta: id,
                        kirim,
                        sentuh: k,
                        giliran: 0,
                    };
                    let tiket = t.id.clone();
                    n.antre.push(t);
                    n.rapikan(k);
                    tiket
                }
            };
            js(n.keadaan_tiket(&tiket), 200)
        }
        ("GET", "/api/paket") => {
            let tiket = tanya
                .split('&')
                .find_map(|x| x.strip_prefix("tiket="))
                .unwrap_or("");
            let Some(pemilik) = n.giliran(tiket, false) else {
                return galat(429, "belum giliranmu");
            };
            let w = waktu_lokal();
            if let Some(p) = n.peserta.get_mut(&pemilik) {
                p.unduh = Some(w.clone());
            }
            n.catat(json!({ "t": "unduh", "id": pemilik, "w": w }), false);
            Jawab {
                status: 200,
                jenis: "application/json",
                tajuk: "Content-Encoding: deflate\r\nCache-Control: no-store\r\n",
                isi: n.ujian.paket.clone(),
            }
        }
        ("POST", "/api/kirim") => {
            let b = urai(badan);
            let id = teks(&b, "peserta", 64);
            let Some(p) = n.peserta.get(&id).cloned() else {
                return galat(401, "masuk dulu");
            };
            // Kiriman ulang (misalnya balasan yang pertama hilang di jalan) dijawab dengan hasil yang sudah tersimpan.
            if p.kirim.is_some() {
                return js(hasil_siswa(&p), 200);
            }
            let tiket = teks(&b, "tiket", 32);
            if n.giliran(&tiket, true).as_deref() != Some(id.as_str()) {
                return galat(429, "belum giliranmu");
            }
            if b["versi"].as_str() != Some(n.ujian.versi.as_str()) {
                n.lepas(&tiket);
                return galat(409, "soal di server sudah diganti, hubungi guru");
            }
            let angka = |x: &Value| {
                x.as_f64()
                    .filter(|f| f.is_finite())
                    .map(|f| f.trunc() as i64)
            };
            let jawab = kumpulkan(
                n,
                &id,
                &b["jawaban"],
                angka(&b["mulai"]),
                angka(&b["selesai"]),
                None,
            );
            n.lepas(&tiket);
            js(jawab, 200)
        }
        _ if jalur.starts_with("/api/antre/")
            && hex(&jalur[11..], 16)
            && (cara == "GET" || cara == "DELETE") =>
        {
            let (id, k) = (&jalur[11..], kini());
            n.rapikan(k);
            let Some(t) = n.antre.iter_mut().find(|t| t.id == id) else {
                return galat(404, "tiket sudah tidak berlaku, ambil nomor antrean lagi");
            };
            if cara == "DELETE" {
                n.lepas(id);
                return js(json!({ "pesan": "selesai" }), 200);
            }
            t.sentuh = k;
            js(n.keadaan_tiket(id), 200)
        }
        _ if jalur.starts_with("/api/staf/") => {
            let siapa = n
                .sesi
                .get(izin.strip_prefix("Bearer ").unwrap_or(""))
                .map(|s| s.nama.clone());
            let bagian: Vec<&str> = jalur["/api/staf/".len()..].split('/').collect();
            let j = match demo::staf(n, cara, &bagian, izin, badan) {
                Some(j) => j,
                None => staf(n, cara, jalur, izin, badan),
            };
            if let (true, Some(siapa), Some(apa)) = (
                cara != "GET" && j.status == 200,
                siapa,
                kalimat_jejak(cara, &bagian),
            ) {
                let baris = json!({ "w": waktu_lokal(), "nama": siapa, "apa": apa }).to_string();
                if let Ok(mut f) = fs::OpenOptions::new()
                    .create(true)
                    .append(true)
                    .open("staf.jsonl")
                {
                    let _ = writeln!(f, "{baris}");
                }
            }
            j
        }
        _ => galat(404, "alamat tidak ada"),
    }
}

// ---- berkas data staf ----

fn muat(nama: &str) -> Option<Value> {
    serde_json::from_slice(&fs::read(nama).ok()?).ok()
}

// simpan menulis ke berkas sementara lalu menukarnya, supaya berkas lama tidak rusak kalau listrik padam di tengah jalan.
fn simpan(nama: &str, isi: &Value) -> Result<(), String> {
    let sementara = format!("{nama}.baru");
    fs::write(&sementara, isi.to_string())
        .and_then(|_| fs::rename(&sementara, nama))
        .map_err(|e| format!("{nama} tidak tersimpan: {e}"))
}

fn daftar_kelas(v: &Value) -> Vec<String> {
    let mut kelas: Vec<String> = Vec::new();
    for k in v.as_array().into_iter().flatten().take(200) {
        let k: String = k.as_str().unwrap_or("").trim().chars().take(30).collect();
        if !k.is_empty() && !kelas.contains(&k) {
            kelas.push(k);
        }
    }
    kelas
}

fn butir_bank(s: &Value, no: &str, mapel: &str, pemilik: &str, id: u64) -> Result<Value, String> {
    let mut b = periksa_soal(s, no)?;
    let m = teks(s, "mapel", 60);
    let m = if m.is_empty() { mapel.to_string() } else { m };
    if m.is_empty() {
        return Err(format!("{no}: mata pelajaran wajib diisi"));
    }
    b.insert("id".into(), json!(id));
    b.insert("mapel".into(), json!(m));
    b.insert("pemilik".into(), json!(pemilik));
    b.insert("ubah".into(), json!(waktu_lokal()));
    Ok(Value::Object(b))
}

fn sandi_baru(sandi: &str) -> (String, String) {
    let garam = acak(16);
    let turunan = sandi::heks(&sandi::turunkan(
        sandi.as_bytes(),
        garam.as_bytes(),
        PUTARAN,
    ));
    (garam, turunan)
}

fn pesan(p: &str) -> Jawab {
    js(json!({ "pesan": p }), 200)
}

// ---- masuk staf ----

fn masuk_staf(m: &Mutex<Negara>, badan: &[u8]) -> Jawab {
    let b = urai(badan);
    let nama = teks(&b, "nama", 40).to_lowercase();
    let coba: String = b["sandi"]
        .as_str()
        .unwrap_or("")
        .chars()
        .take(200)
        .collect();
    let salah = || galat(401, "nama pengguna atau sandi salah");
    if nama.is_empty() || coba.is_empty() {
        return salah();
    }
    // Yang diambil di dalam kunci hanya data akunnya. Turunan sandi dihitung di luar, supaya siswa tidak ikut menunggu.
    let (induk, akun) = {
        let n = m.lock().unwrap_or_else(|e| e.into_inner());
        if n.gagal
            .get(&nama)
            .is_some_and(|(k, sampai)| *k >= 5 && kini() < *sampai)
            && !demo::nyala()
        {
            return galat(429, "terlalu banyak percobaan, tunggu satu menit");
        }
        (
            (nama == "admin").then(|| n.sandi.clone()),
            n.akun.iter().find(|a| a["nama"] == nama.as_str()).cloned(),
        )
    };
    let cocok = match (&induk, &akun) {
        (Some(s), _) => sama(&coba, s),
        (None, Some(a)) => {
            let garam = a["garam"].as_str().unwrap_or("");
            let t = sandi::heks(&sandi::turunkan(coba.as_bytes(), garam.as_bytes(), PUTARAN));
            sama(&t, a["sandi"].as_str().unwrap_or(""))
        }
        (None, None) => {
            sandi::turunkan(coba.as_bytes(), b"tidak ada", PUTARAN); // lamanya sama dengan akun yang ada
            false
        }
    };
    let mut n = m.lock().unwrap_or_else(|e| e.into_inner());
    let k = kini();
    if !cocok {
        n.gagal.retain(|_, (_, sampai)| k < *sampai);
        if n.gagal.len() < 1000 {
            let g = n.gagal.entry(nama).or_insert((0, 0));
            *g = (g.0 + 1, k + 60_000);
        }
        return salah();
    }
    n.gagal.remove(&nama);
    let s = match &akun {
        Some(a) if induk.is_none() => Sesi {
            nama: nama.clone(),
            tampil: teks(a, "tampil", 60),
            peran: teks(a, "peran", 20),
            kelas: teks(a, "kelas", 30),
            sentuh: k,
        },
        _ => Sesi {
            nama: nama.clone(),
            tampil: "Admin".into(),
            peran: "admin".into(),
            kelas: String::new(),
            sentuh: k,
        },
    };
    let token = acak(24);
    let (sebutan, izin) = izin_peran(&n, &s.peran);
    let jawab = json!({ "token": token, "nama": s.nama, "tampil": s.tampil, "peran": s.peran, "sebutan": sebutan, "izin": izin, "kelas": s.kelas });
    n.sesi.insert(token, s);
    js(jawab, 200)
}

// ---- halaman staf ----

fn csv(semua: &[&Peserta]) -> Jawab {
    let sel = |x: String| {
        let x = x.replace('"', "\"\"");
        if x.starts_with(['=', '+', '-', '@']) {
            format!("\"'{x}\"")
        } else {
            format!("\"{x}\"")
        }
    };
    let pilih = |x: Option<i64>| x.map(|v| v.to_string()).unwrap_or_default();
    let mut isi =
        String::from("nomor,nama,kelas,unduh,kirim,benar,jumlah,nilai,menit,pelanggaran,esai_belum_dikoreksi\r\n");
    for p in semua {
        let menit = match (p.mulai, p.selesai) {
            (Some(a), Some(b)) if a != 0 && b != 0 => {
                ((b - a) as f64 / 60000.0).round().to_string()
            }
            _ => String::new(),
        };
        let nl = match nilai(p) {
            Value::Null => String::new(),
            v => v.to_string(),
        };
        let kolom = [
            p.nomor.clone(),
            p.nama.clone(),
            p.kelas.clone(),
            p.unduh.clone().unwrap_or_default(),
            p.kirim.clone().unwrap_or_default(),
            pilih(p.benar),
            pilih(p.jumlah),
            nl,
            menit,
            p.langgar.to_string(),
            belum(p).to_string(),
        ];
        isi.push_str(&kolom.map(sel).join(","));
        isi.push_str("\r\n");
    }
    Jawab {
        status: 200,
        jenis: "text/csv; charset=utf-8",
        tajuk: "Cache-Control: no-store\r\n",
        isi: isi.into_bytes(),
    }
}

// tulis_ulang mengganti isi data.jsonl. Isi barunya ditulis ke berkas sementara lalu ditukar dengan rename, supaya
// kalau listrik padam di tengah jalan berkas yang lama masih utuh.
fn tulis_ulang(n: &mut Negara, baris: &[String]) -> Result<(), String> {
    let isi: String = baris.iter().map(|b| format!("{b}\n")).collect();
    let galat = |e: std::io::Error| format!("log tidak bisa ditulis: {e}");
    let mut baru = fs::File::create("data.jsonl.baru").map_err(galat)?;
    baru.write_all(isi.as_bytes()).map_err(galat)?;
    baru.sync_data().map_err(galat)?;
    drop(baru);
    fs::rename("data.jsonl.baru", "data.jsonl").map_err(galat)?;
    n.catatan = fs::OpenOptions::new()
        .append(true)
        .open("data.jsonl")
        .map_err(galat)?;
    Ok(())
}

// padatkan membuang riwayat kegiatan dari data.jsonl dan hanya menyisakan yang dibutuhkan untuk memulihkan keadaan:
// satu baris keadaan per peserta, lalu kiriman jawaban dan skor esainya apa adanya.
fn padatkan(n: &mut Negara) -> Result<(u64, u64), String> {
    let lama = fs::read_to_string("data.jsonl").unwrap_or_default();
    let mut semua: Vec<(&String, &Peserta)> = n.peserta.iter().collect();
    semua.sort_by_key(|(_, p)| p.no);
    let mut baris = Vec::new();
    for (id, p) in semua {
        baris.push(json!({ "t": "masuk", "id": id, "nama": p.nama, "nomor": p.nomor, "kelas": p.kelas, "w": p.masuk }).to_string());
        if let Some(w) = &p.unduh {
            baris.push(json!({ "t": "unduh", "id": id, "w": w }).to_string());
        }
        if p.bekerja {
            baris.push(
                json!({ "t": "mulai", "id": id, "ms": p.mulai_ms, "w": p.unduh }).to_string(),
            );
        }
        if p.langgar > 0 {
            baris.push(json!({ "t": "langgar", "id": id, "jumlah": p.langgar, "jenis": p.sebab, "kunci": false, "w": "" }).to_string());
        }
        if p.kunci || p.buka > 0 {
            baris.push(json!({ "t": "kunci", "id": id, "kunci": p.kunci, "dasar": p.dasar, "buka": p.buka, "w": "" }).to_string());
        }
    }
    for b in lama.lines() {
        let v: Value = serde_json::from_str(b).unwrap_or(Value::Null);
        let ada = v["id"]
            .as_str()
            .is_some_and(|id| n.peserta.contains_key(id));
        if ada && (v["t"] == "kirim" || v["t"] == "skor") {
            baris.push(b.to_string());
        }
    }
    tulis_ulang(n, &baris)?;
    let baru: usize = baris.iter().map(|b| b.len() + 1).sum();
    Ok((lama.len() as u64, baru as u64))
}

// kalimat_log mengubah satu baris data.jsonl menjadi kalimat untuk halaman staf.
fn kalimat_log(v: &Value, nilai: bool) -> Option<String> {
    let oleh = v["oleh"].as_str().unwrap_or("staf");
    Some(match v["t"].as_str()? {
        "masuk" => "Masuk ke ujian".to_string(),
        "unduh" => "Mengunduh soal".to_string(),
        "mulai" => "Mulai mengerjakan".to_string(),
        "langgar" => format!(
            "Pelanggaran ke-{}: {}{}",
            v["jumlah"],
            v["jenis"].as_str().unwrap_or(""),
            if v["kunci"] == true {
                ". Ujian terkunci"
            } else {
                ""
            }
        ),
        "kunci" if v["kunci"] == true => format!("Dikunci oleh {oleh}"),
        "kunci" => format!("Kunci dibuka oleh {oleh}"),
        "sambung" => {
            let d = v["lama"].as_i64().unwrap_or(0);
            let lama = if d >= 120 {
                format!("{} menit", d / 60)
            } else {
                format!("{d} detik")
            };
            format!("Tersambung lagi setelah {lama} tanpa jaringan")
        }
        "kirim" if v["oleh"].is_string() => format!("Jawaban dikumpulkan oleh {oleh}"),
        "pindah" => "Pindah ke perangkat lain".to_string(),
        "lepas" => format!("Perangkat dilepas oleh {oleh}"),
        "kirim" if nilai => format!(
            "Mengirim jawaban, benar {} dari {}",
            v["benar"], v["jumlah"]
        ),
        "kirim" => "Mengirim jawaban".to_string(),
        "skor" if nilai => format!(
            "Esai nomor {} diberi skor {} oleh {oleh}",
            v["no"], v["skor"]
        ),
        _ => return None,
    })
}

// izin_peran memberi sebutan dan daftar izin sebuah peran, bawaan atau buatan admin.
fn izin_peran(n: &Negara, peran: &str) -> (String, Vec<String>) {
    if let Some(x) = PERAN.iter().find(|x| x.0 == peran) {
        return (x.1.to_string(), x.2.iter().map(|i| i.to_string()).collect());
    }
    let x = n.peran.iter().find(|x| x["id"] == peran);
    let izin = x
        .and_then(|x| x["izin"].as_array())
        .into_iter()
        .flatten()
        .filter_map(|i| i.as_str().map(String::from))
        .collect();
    (x.map_or(peran.to_string(), |x| teks(x, "nama", 30)), izin)
}

fn daftar_peran(n: &Negara) -> Vec<Value> {
    let bawaan = PERAN
        .iter()
        .map(|x| json!({ "id": x.0, "nama": x.1, "izin": x.2, "bawaan": true }));
    bawaan.chain(n.peran.iter().cloned()).collect()
}

// tepat memeriksa satu jawaban yang sudah dirapikan saat dikirim terhadap kuncinya.
fn tepat(k: &Kunci, j: &Value) -> bool {
    let daftar = |j: &Value| -> Vec<i64> {
        j.as_array()
            .into_iter()
            .flatten()
            .filter_map(Value::as_i64)
            .collect()
    };
    match k {
        Kunci::Satu(_, k) => j.as_i64() == Some(*k),
        Kunci::Banyak(_, k) | Kunci::Jodoh(_, k) => daftar(j) == *k,
        Kunci::Isian(k) => j.as_str().is_some_and(|x| k.contains(&ratakan(x))),
        Kunci::Esai => false,
    }
}

// laporan merangkum hasil: per kelas, sebaran nilai, daftar nilai, dan analisis tiap butir soal. Analisis butir
// dihitung dari jawaban yang tersimpan di data.jsonl, jadi tidak ada yang perlu disimpan di ingatan.
fn laporan(n: &Negara, kelas: Option<&str>) -> Value {
    let masuk = |p: &Peserta| kelas.is_none_or(|k| p.kelas.eq_ignore_ascii_case(k));
    let mut semua: Vec<&Peserta> = n.peserta.values().filter(|p| masuk(p)).collect();
    semua.sort_by(|a, b| (&a.kelas, &a.nomor, &a.nama).cmp(&(&b.kelas, &b.nomor, &b.nama)));
    let angka = |p: &Peserta| nilai(p).as_f64();
    let satu = |x: f64| (x * 10.0).round() / 10.0;
    let mut per: Vec<(String, Vec<&Peserta>)> = Vec::new();
    for p in &semua {
        match per.iter_mut().find(|x| x.0 == p.kelas) {
            Some(x) => x.1.push(p),
            None => per.push((p.kelas.clone(), vec![p])),
        }
    }
    let kkm = n.lain["kkm"].as_f64().unwrap_or(0.0);
    let ringkas = |nama: &str, d: &[&Peserta]| {
        let x: Vec<f64> = d
            .iter()
            .filter(|p| p.kirim.is_some())
            .filter_map(|p| angka(p))
            .collect();
        let rata = (!x.is_empty()).then(|| satu(x.iter().sum::<f64>() / x.len() as f64));
        json!({ "kelas": nama, "masuk": d.len(), "selesai": d.iter().filter(|p| p.kirim.is_some()).count(), "rata": rata,
            "tuntas": x.iter().filter(|v| **v >= kkm).count(),
            "tinggi": x.iter().cloned().reduce(f64::max), "rendah": x.iter().cloned().reduce(f64::min),
            "langgar": d.iter().map(|p| p.langgar).sum::<i64>(), "terkunci": d.iter().filter(|p| p.kunci).count() })
    };
    let mut sebaran = [0u32; 10];
    let kkm_angka = n.lain["kkm"].as_i64().unwrap_or(0);
    for x in semua
        .iter()
        .filter(|p| p.kirim.is_some())
        .filter_map(|p| angka(p))
    {
        sebaran[((x / 10.0) as usize).min(9)] += 1;
    }
    // Jawaban terakhir tiap peserta, lalu dihitung per butir.
    let isi = fs::read_to_string("data.jsonl").unwrap_or_default();
    let mut jawaban: HashMap<String, Value> = HashMap::new();
    for v in isi
        .lines()
        .filter_map(|b| serde_json::from_str::<Value>(b).ok())
    {
        if v["t"] == "kirim" {
            let id = teks(&v, "id", 64);
            if n.peserta.get(&id).is_some_and(&masuk) {
                jawaban.insert(id, v["jawaban"].clone());
            }
        }
    }
    let soal = muat("soal.json").unwrap_or(Value::Null);
    let butir: Vec<Value> = n.ujian.soal.iter().enumerate().map(|(i, k)| {
        let no = (i + 1).to_string();
        let (mut dijawab, mut benar) = (jawaban.values().filter(|j| !j[&no].is_null()).count(), 0usize);
        let mut skor = Value::Null;
        if matches!(k, Kunci::Esai) {
            let tulis = semua.iter().filter(|p| p.esai.iter().any(|e| e.0 == i + 1));
            dijawab = tulis.clone().count();
            let x: Vec<i64> = tulis.filter_map(|p| p.skor.get(&(i + 1)).copied()).collect();
            if !x.is_empty() {
                skor = json!(satu(x.iter().sum::<i64>() as f64 / x.len() as f64));
            }
        } else {
            benar = jawaban.values().filter(|j| tepat(k, &j[&no])).count();
        }
        let s = &soal["soal"][i];
        json!({ "no": i + 1, "tanya": teks(s, "tanya", 200), "jenis": s["jenis"].as_str().unwrap_or("pg"), "dijawab": dijawab, "benar": benar, "skor": skor })
    }).collect();
    let peserta: Vec<Value> = semua.iter().map(|p| json!({ "nomor": p.nomor, "nama": p.nama, "kelas": p.kelas, "kirim": p.kirim,
        "benar": p.benar, "jumlah": p.jumlah, "nilai": nilai(p), "esai": belum(p), "langgar": p.langgar,
        "menit": p.mulai.zip(p.selesai).map(|(a, b)| ((b - a).max(0) as f64 / 60_000.0).round()) })).collect();
    let kelas: Vec<Value> = per.iter().map(|(k, d)| ringkas(k, d)).collect();
    json!({ "judul": n.ujian.judul, "menit": n.ujian.menit, "soal": n.ujian.soal.len(), "dibuat": waktu_lokal(), "kkm": kkm_angka,
        "semua": ringkas("Semua", &semua), "kelas": kelas, "sebaran": sebaran, "butir": butir, "peserta": peserta })
}

fn tertutup(daftar: &[String], kelas: &str) -> bool {
    daftar
        .iter()
        .any(|k| k == "*" || k.eq_ignore_ascii_case(kelas))
}

// setelan_lain mengambil setelan tambahan dari isi berkas atau kiriman halaman staf, dengan nilai yang sudah dirapikan.
fn setelan_lain(v: &Value) -> Value {
    let jam = |k: &str| {
        let x = teks(v, k, 16);
        if x.len() == 16 && x.as_bytes()[10] == b'T' {
            x
        } else {
            String::new()
        }
    };
    json!({ "buka": jam("buka"), "tutup": jam("tutup"), "kkm": v["kkm"].as_i64().unwrap_or(0).clamp(0, 100),
        "acak": v["acak"] == true, "penuh": v["penuh"] == true })
}

// kalimat_jejak menamai perbuatan staf untuk jejak staf. Yang tidak perlu dicatat mengembalikan None.
fn kalimat_jejak(cara: &str, b: &[&str]) -> Option<String> {
    let kerja = match cara {
        "POST" => "menambah",
        "PUT" => "mengubah",
        _ => "menghapus",
    };
    let ekor = b.get(1).copied().unwrap_or("");
    Some(match b {
        ["sandi"] => "mengganti sandinya sendiri".to_string(),
        ["terbit"] => "menerbitkan ujian".to_string(),
        ["peserta", no, "buka"] => format!("membuka kunci peserta urut {no}"),
        ["peserta", no, "kunci"] => format!("mengunci peserta urut {no}"),
        ["peserta", no, "kumpul"] => format!("mengumpulkan jawaban peserta urut {no}"),
        ["peserta", no, "lepas"] => format!("melepas perangkat peserta urut {no}"),
        ["kumpul"] => "mengumpulkan jawaban banyak peserta".to_string(),
        ["pintu"] => "membuka atau menutup ujian".to_string(),
        ["koreksi"] => "memberi skor esai".to_string(),
        ["cadangan"] => "memulihkan cadangan hasil".to_string(),
        ["hasil"] => "menghapus semua hasil".to_string(),
        ["log"] => "menghapus log kegiatan peserta".to_string(),
        ["setelan"] => "mengubah setelan".to_string(),
        ["daftar"] => "mengganti daftar peserta".to_string(),
        ["bank", ..] => format!("{kerja} soal {ekor}").trim().to_string(),
        ["akun", ..] => format!("{kerja} akun {ekor}").trim().to_string(),
        ["peran", ..] => format!("{kerja} peran {ekor}").trim().to_string(),
        ["arsip", ..] => format!("menghapus arsip {ekor}"),
        _ => return None,
    })
}

// arsipkan menyimpan laporan dan seluruh hasil ujian yang sekarang ke folder arsip, sebelum hasilnya dihapus.
// Yang diarsipkan hanya ujian yang sudah ada kirimannya.
// Ok(false) berarti tidak ada yang perlu diarsipkan. Kalau gagal, pemanggil tidak boleh menghapus hasilnya.
fn arsipkan(n: &Negara) -> Result<bool, String> {
    if !n.peserta.values().any(|p| p.kirim.is_some()) {
        return Ok(false);
    }
    let w = waktu_lokal();
    let judul: String = n
        .ujian
        .judul
        .to_lowercase()
        .chars()
        .map(|c| if c.is_ascii_alphanumeric() { c } else { '-' })
        .take(40)
        .collect();
    let dasar = format!(
        "arsip/{}-{}",
        w.replace([' ', ':'], "-"),
        judul.trim_matches('-')
    );
    // Dua arsip dalam menit yang sama tidak boleh saling menimpa.
    let nama = (1..1000)
        .map(|i| {
            if i == 1 {
                format!("{dasar}.json")
            } else {
                format!("{dasar}-{i}.json")
            }
        })
        .find(|x| !std::path::Path::new(x).exists())
        .ok_or("arsip penuh")?;
    let sementara = "arsip.baru";
    fs::create_dir_all("arsip")
        .and_then(|_| {
            let mut f = BufWriter::new(fs::File::create(sementara)?);
            tulis_cadangan(n, &w, Some(laporan(n, None)), &mut f)?;
            f.into_inner()?.sync_data()?;
            fs::rename(sementara, nama)
        })
        .map(|_| true)
        .map_err(|e| {
            let _ = fs::remove_file(sementara);
            format!("arsip tidak tersimpan, jadi hasilnya tidak dihapus: {e}")
        })
}

// tulis_cadangan menulis seluruh log peserta sebagai satu JSON. Baris log disalin satu per satu, tidak dikumpulkan di
// ingatan, supaya ujian dengan ribuan peserta tetap hemat RAM.
fn tulis_cadangan(
    n: &Negara,
    w: &str,
    laporan: Option<Value>,
    keluar: &mut impl Write,
) -> std::io::Result<()> {
    write!(
        keluar,
        r#"{{"cadangan":"cbt","judul":{},"versi":{},"dibuat":{}"#,
        json!(n.ujian.judul),
        json!(n.ujian.versi),
        json!(w)
    )?;
    if let Some(l) = laporan {
        write!(keluar, r#","laporan":{l}"#)?;
    }
    keluar.write_all(br#","baris":["#)?;
    let mut koma = "";
    for baris in BufReader::new(fs::File::open("data.jsonl")?).lines() {
        let baris = baris?;
        // Baris yang terpotong karena listrik mati dilewati.
        if serde_json::from_str::<Value>(&baris).is_ok() {
            write!(keluar, "{koma}{baris}")?;
            koma = ",";
        }
    }
    keluar.write_all(b"]}")
}

fn hapus_hasil(n: &mut Negara) {
    n.peserta.clear();
    n.antre.clear();
    n.urut = 0;
    let _ = tulis_ulang(n, &[]);
    n.catat(json!({ "t": "hapus" }), true);
}

fn staf(n: &mut Negara, cara: &str, jalur: &str, izin: &str, badan: &[u8]) -> Jawab {
    let k = kini();
    n.sesi
        .retain(|_, s| k.saturating_sub(s.sentuh) < BATAS_SESI);
    let token = izin.strip_prefix("Bearer ").unwrap_or("");
    let Some(s) = n.sesi.get_mut(token) else {
        return galat(401, "masuk dulu");
    };
    s.sentuh = k;
    let s = s.clone();
    let peran = s.peran.as_str();
    let (sebutan, punya) = izin_peran(n, peran);
    let boleh = |x: &str| punya.iter().any(|i| i == x);
    let admin = boleh("kelola");
    let pengajar = admin || boleh("soal"); // yang boleh mengelola bank soal dan menerbitkan ujian
    let lihat_nilai = admin || boleh("nilai");
    let sekelas = !admin && boleh("kelas"); // hanya melihat peserta di kelasnya sendiri
    let tolak = || galat(403, "peranmu tidak boleh melakukan ini");
    let milik = |b: &Value| admin || b["pemilik"] == s.nama.as_str();
    let bagian: Vec<&str> = jalur["/api/staf/".len()..].split('/').collect();
    match (cara, bagian.as_slice()) {
        ("GET", ["saya"]) => js(
            json!({ "nama": s.nama, "tampil": s.tampil, "peran": peran, "sebutan": sebutan, "izin": punya, "kelas": s.kelas }),
            200,
        ),
        ("POST", ["keluar"]) => {
            n.sesi.remove(token);
            pesan("keluar")
        }
        ("PUT", ["sandi"]) => {
            let b = urai(badan);
            let baru = b["baru"].as_str().unwrap_or("");
            let Some(i) = n.akun.iter().position(|a| a["nama"] == s.nama.as_str()) else {
                return galat(
                    400,
                    "sandi akun admin diatur lewat variabel SANDI_GURU di panel",
                );
            };
            if !(6..=200).contains(&baru.chars().count()) {
                return galat(400, "sandi baru paling sedikit 6 huruf");
            }
            let garam = n.akun[i]["garam"].as_str().unwrap_or("");
            let lama = sandi::heks(&sandi::turunkan(
                b["lama"].as_str().unwrap_or("").as_bytes(),
                garam.as_bytes(),
                PUTARAN,
            ));
            if !sama(&lama, n.akun[i]["sandi"].as_str().unwrap_or("")) {
                return galat(403, "sandi lama salah");
            }
            let (garam, turunan) = sandi_baru(baru);
            n.akun[i]["garam"] = json!(garam);
            n.akun[i]["sandi"] = json!(turunan);
            match simpan("staf.json", &json!(n.akun)) {
                Ok(()) => pesan("sandi diganti"),
                Err(e) => galat(500, &e),
            }
        }

        // ---- pantau peserta ----
        ("GET", ["pantau"]) | ("GET", ["hasil.csv"]) => {
            n.rapikan(k);
            let mut semua: Vec<&Peserta> = n
                .peserta
                .values()
                .filter(|p| !sekelas || p.kelas.eq_ignore_ascii_case(&s.kelas))
                .collect();
            semua.sort_by(|a, b| (&a.kelas, &a.nomor, &a.nama).cmp(&(&b.kelas, &b.nomor, &b.nama)));
            if bagian[0] == "hasil.csv" {
                return if !lihat_nilai { tolak() } else { csv(&semua) };
            }
            // Pengawas hanya mengawasi: nilainya tidak ikut dikirim.
            let daftar: Vec<Value> = semua.iter().map(|p| json!({ "no": p.no, "nama": p.nama, "nomor": p.nomor, "kelas": p.kelas,
                "masuk": p.masuk, "unduh": p.unduh, "kirim": p.kirim, "jawab": p.jawab, "langgar": p.langgar, "sisa": p.langgar - p.dasar, "kunci": p.kunci, "sebab": p.sebab,
                "terlihat": (p.terlihat > 0).then(|| k.saturating_sub(p.terlihat) / 1000),
                "benar": if lihat_nilai { json!(p.benar) } else { Value::Null }, "jumlah": p.jumlah,
                "esai": belum(p), "lepas": p.lepas,
                "waktu": (p.mulai_ms > 0 && p.kirim.is_none()).then(|| (p.mulai_ms as i64 + n.ujian.menit * 60_000 - k as i64) / 1000),
                "nilai": if lihat_nilai { nilai(p) } else { Value::Null } })).collect();
            js(
                json!({ "judul": n.ujian.judul, "menit": n.ujian.menit, "soal": n.ujian.soal.len(), "ukuran": n.ujian.paket.len(),
                    "antre": n.antre.len(), "batas": n.batas, "daftar": !n.daftar.is_empty(), "tertutup": n.tertutup, "log": n.catatan.metadata().map_or(0, |m| m.len()), "kelas": n.kelas, "peserta": daftar }),
                200,
            )
        }
        // Log kegiatan satu peserta, dibaca langsung dari data.jsonl.
        ("GET", ["log", no]) => {
            let no: u64 = no.parse().unwrap_or(0);
            let Some((id, p)) = n.peserta.iter().find(|(_, p)| p.no == no) else {
                return galat(404, "peserta tidak ada");
            };
            if sekelas && !p.kelas.eq_ignore_ascii_case(&s.kelas) {
                return tolak();
            }
            let isi = fs::read_to_string("data.jsonl").unwrap_or_default();
            let semua: Vec<Value> = isi
                .lines()
                .filter_map(|b| serde_json::from_str(b).ok())
                .collect();
            // Peserta yang pindah perangkat punya id lama: lognya ikut ditampilkan.
            let mut milik = vec![id.clone()];
            for v in semua.iter().rev().filter(|v| v["t"] == "pindah") {
                if v["ke"]
                    .as_str()
                    .is_some_and(|k| milik.iter().any(|i| i == k))
                {
                    milik.push(teks(v, "id", 64));
                }
            }
            let log: Vec<Value> = semua
                .iter()
                .filter(|v| milik.iter().any(|i| v["id"] == i.as_str()))
                .filter_map(|v| Some(json!({ "w": v["w"], "ket": kalimat_log(v, lihat_nilai)? })))
                .collect();
            js(
                json!({ "nama": p.nama, "nomor": p.nomor, "kelas": p.kelas, "log": log }),
                200,
            )
        }
        ("DELETE", ["log"]) => {
            if !admin {
                return tolak();
            }
            match padatkan(n) {
                Ok((lama, baru)) => js(
                    json!({ "pesan": format!("log dihapus, {} KB menjadi {} KB", lama.div_ceil(1024), baru.div_ceil(1024)), "ukuran": baru }),
                    200,
                ),
                Err(e) => galat(500, &e),
            }
        }
        // Mengumpulkan jawaban terakhir yang dikabarkan perangkat siswa: satu peserta, semua yang waktunya habis,
        // atau semua yang belum mengirim.
        ("POST", ["peserta", _, "kumpul"]) | ("POST", ["kumpul"]) => {
            if !admin && !boleh("kunci") {
                return tolak();
            }
            let satu: Option<u64> = (bagian.len() == 3).then(|| bagian[1].parse().unwrap_or(0));
            let habis = urai(badan)["habis"] == true;
            let tenggat = n.ujian.menit as u64 * 60_000 + 60_000;
            let pilih: Vec<(String, Value, u64)> = n
                .peserta
                .iter()
                .filter(|(_, p)| p.unduh.is_some() && p.kirim.is_none())
                .filter(|(_, p)| !sekelas || p.kelas.eq_ignore_ascii_case(&s.kelas))
                .filter(|(_, p)| satu.is_none_or(|no| p.no == no))
                .filter(|(_, p)| {
                    satu.is_some() || !habis || (p.mulai_ms > 0 && k > p.mulai_ms + tenggat)
                })
                .map(|(id, p)| (id.clone(), p.draf.clone(), p.mulai_ms))
                .collect();
            if satu.is_some() && pilih.is_empty() {
                return galat(404, "peserta itu tidak sedang mengerjakan");
            }
            for (id, draf, mulai) in &pilih {
                kumpulkan(
                    n,
                    id,
                    draf,
                    (*mulai > 0).then_some(*mulai as i64),
                    Some(k as i64),
                    Some(&s.nama),
                );
            }
            pesan(&format!("{} peserta dikumpulkan", pilih.len()))
        }
        ("POST", ["peserta", no, "lepas"]) => {
            if !admin && !boleh("kunci") {
                return tolak();
            }
            let no: u64 = no.parse().unwrap_or(0);
            let Some((id, p)) = n.peserta.iter_mut().find(|(_, p)| p.no == no) else {
                return galat(404, "peserta tidak ada");
            };
            p.lepas = true;
            let (baris, ket) = (
                json!({ "t": "lepas", "id": id, "oleh": s.nama, "w": waktu_lokal() }),
                format!("{} boleh masuk dari perangkat lain", p.nama),
            );
            n.catat(baris, false);
            pesan(&ket)
        }

        // Buka dan tutup ujian, per kelas atau semuanya ("*"). Kelas yang ditutup tidak bisa masuk atau mengunduh soal,
        // dan yang sedang mengerjakan tertahan sampai dibuka lagi. Jawaban mereka tidak hilang.
        ("POST", ["pintu"]) => {
            if !admin && !boleh("kunci") {
                return tolak();
            }
            let b = urai(badan);
            let (kelas, tutup) = (teks(&b, "kelas", 30), b["tutup"] == true);
            if kelas.is_empty() || (sekelas && !kelas.eq_ignore_ascii_case(&s.kelas)) {
                return tolak();
            }
            let lama = n.tertutup.clone();
            if kelas == "*" {
                n.tertutup = if tutup {
                    vec!["*".to_string()]
                } else {
                    Vec::new()
                };
            } else if tutup {
                if !tertutup(&n.tertutup, &kelas) {
                    n.tertutup.push(kelas.clone());
                }
            } else {
                // Membuka satu kelas saat semuanya ditutup: yang lain tetap tertutup, disebut satu per satu.
                if n.tertutup.iter().any(|k| k == "*") {
                    let mut semua = n.kelas.clone();
                    let lain: Vec<String> = n
                        .peserta
                        .values()
                        .map(|p| p.kelas.clone())
                        .chain(n.daftar.iter().map(|d| teks(d, "kelas", 30)))
                        .collect();
                    for k in lain {
                        if !k.is_empty() && !semua.iter().any(|x| x.eq_ignore_ascii_case(&k)) {
                            semua.push(k);
                        }
                    }
                    n.tertutup = semua;
                }
                n.tertutup.retain(|k| !k.eq_ignore_ascii_case(&kelas));
            }
            let mut semua = n.lain.clone();
            (semua["batas"], semua["kelas"], semua["tertutup"]) =
                (json!(n.batas), json!(n.kelas), json!(n.tertutup));
            if let Err(e) = simpan("setelan.json", &semua) {
                n.tertutup = lama;
                return galat(500, &e);
            }
            let apa = if kelas == "*" {
                "semua kelas".to_string()
            } else {
                format!("kelas {kelas}")
            };
            js(
                json!({ "pesan": format!("ujian {apa} {}", if tutup { "ditutup" } else { "dibuka" }), "tertutup": n.tertutup }),
                200,
            )
        }

        // ---- daftar peserta resmi ----
        ("GET", ["daftar"]) if admin => js(json!({ "daftar": n.daftar }), 200),
        ("PUT", ["daftar"]) if admin => {
            let b = urai(badan);
            let mut baru: Vec<Value> = Vec::new();
            for d in b["daftar"].as_array().into_iter().flatten() {
                let (nomor, nama) = (teks(d, "nomor", 20), teks(d, "nama", 60));
                if nomor.is_empty() || nama.is_empty() {
                    return galat(400, "tiap peserta harus punya nomor dan nama");
                }
                if baru.iter().any(|x| {
                    x["nomor"]
                        .as_str()
                        .is_some_and(|x| x.eq_ignore_ascii_case(&nomor))
                }) {
                    return galat(400, &format!("nomor {nomor} ada dua kali"));
                }
                let mut sandi = teks(d, "sandi", 40).to_uppercase();
                if sandi.is_empty() {
                    sandi = acak(3).to_uppercase();
                }
                baru.push(json!({ "nomor": nomor, "nama": nama, "kelas": teks(d, "kelas", 30), "sandi": sandi }));
            }
            if baru.len() > 5000 {
                return galat(400, "daftar peserta paling banyak 5000");
            }
            if let Err(e) = simpan("peserta.json", &json!(baru)) {
                return galat(500, &e);
            }
            n.daftar = baru;
            js(
                json!({ "pesan": format!("{} peserta di daftar", n.daftar.len()), "daftar": n.daftar }),
                200,
            )
        }

        // ---- arsip ujian yang sudah lewat ----
        ("GET", ["arsip"]) if lihat_nilai && !sekelas => {
            let mut berkas: Vec<Value> = fs::read_dir("arsip").into_iter().flatten().flatten()
                .filter_map(|e| Some(json!({ "nama": e.file_name().to_str()?.to_string(), "ukuran": e.metadata().ok()?.len() })))
                .collect();
            berkas.sort_by(|a, b| b["nama"].as_str().cmp(&a["nama"].as_str()));
            js(json!({ "arsip": berkas }), 200)
        }
        (cara @ ("GET" | "DELETE"), ["arsip", nama]) if lihat_nilai && !sekelas => {
            let sah = nama.ends_with(".json")
                && nama.bytes().all(|c| {
                    c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'-' || c == b'.'
                })
                && !nama.contains("..");
            if !sah {
                return galat(404, "arsip tidak ada");
            }
            let jalur = format!("arsip/{nama}");
            if cara == "DELETE" {
                if !admin {
                    return tolak();
                }
                return match fs::remove_file(&jalur) {
                    Ok(()) => pesan("arsip dihapus"),
                    Err(_) => galat(404, "arsip tidak ada"),
                };
            }
            match fs::read(&jalur) {
                Ok(isi) => Jawab {
                    status: 200,
                    jenis: "application/json",
                    tajuk: "Cache-Control: no-store\r\n",
                    isi,
                },
                Err(_) => galat(404, "arsip tidak ada"),
            }
        }

        // ---- jejak staf ----
        ("GET", ["jejak"]) if admin => {
            let isi = fs::read_to_string("staf.jsonl").unwrap_or_default();
            let semua: Vec<Value> = isi
                .lines()
                .filter_map(|b| serde_json::from_str(b).ok())
                .collect();
            let awal = semua.len().saturating_sub(300);
            js(
                json!({ "jejak": semua[awal..], "jumlah": semua.len(), "ukuran": isi.len() }),
                200,
            )
        }
        ("DELETE", ["jejak"]) if admin => {
            let _ = fs::remove_file("staf.jsonl");
            pesan("jejak staf dihapus")
        }

        ("POST", ["peserta", no, aksi @ ("buka" | "kunci")]) => {
            if !admin && !boleh("kunci") {
                return tolak();
            }
            let no: u64 = no.parse().unwrap_or(0);
            let Some((id, p)) = n.peserta.iter_mut().find(|(_, p)| p.no == no) else {
                return galat(404, "peserta tidak ada");
            };
            p.kunci = *aksi == "kunci";
            if !p.kunci {
                (p.dasar, p.buka) = (p.langgar, p.buka + 1);
            }
            let baris = json!({ "t": "kunci", "id": id, "kunci": p.kunci, "dasar": p.dasar, "buka": p.buka, "oleh": s.nama, "w": waktu_lokal() });
            let ket = format!(
                "ujian {} {}",
                p.nama,
                if p.kunci { "dikunci" } else { "dibuka lagi" }
            );
            n.catat(baris, true);
            pesan(&ket)
        }
        ("DELETE", ["hasil"]) => {
            if !admin {
                return tolak();
            }
            let arsip = match arsipkan(n) {
                Ok(ada) => ada,
                Err(e) => return galat(500, &e),
            };
            hapus_hasil(n);
            pesan(if arsip {
                "semua peserta dan hasil dihapus, salinannya ada di arsip"
            } else {
                "semua peserta dan hasil dihapus"
            })
        }

        // ---- koreksi esai ----
        ("GET", ["koreksi"]) if pengajar => {
            let mut daftar: Vec<(usize, &str, Value)> = Vec::new();
            for p in n.peserta.values() {
                for (no, jawab) in &p.esai {
                    daftar.push((*no, &p.nama, json!({ "peserta": p.no, "nama": p.nama, "nomor": p.nomor, "kelas": p.kelas, "soal": no,
                        "tanya": n.ujian.esai.get(no), "jawab": jawab, "skor": p.skor.get(no) })));
                }
            }
            daftar.sort_by(|a, b| (a.0, a.1).cmp(&(b.0, b.1)));
            let daftar: Vec<Value> = daftar.into_iter().map(|d| d.2).collect();
            js(json!({ "judul": n.ujian.judul, "esai": daftar }), 200)
        }
        ("POST", ["koreksi"]) if pengajar => {
            let b = urai(badan);
            let (no, skor) = (
                b["soal"].as_u64().unwrap_or(0) as usize,
                b["skor"].as_i64().unwrap_or(-1),
            );
            if !(0..=100).contains(&skor) {
                return galat(400, "skor harus 0 sampai 100");
            }
            let Some((id, p)) = n
                .peserta
                .iter_mut()
                .find(|(_, p)| Some(p.no) == b["peserta"].as_u64())
            else {
                return galat(404, "peserta tidak ada");
            };
            if !p.esai.iter().any(|(x, _)| *x == no) {
                return galat(404, "jawaban esai itu tidak ada");
            }
            p.skor.insert(no, skor);
            let baris = json!({ "t": "skor", "id": id, "no": no, "skor": skor, "oleh": s.nama, "w": waktu_lokal() });
            let jawab = json!({ "pesan": "skor disimpan", "nilai": nilai(p) });
            n.catat(baris, true);
            js(jawab, 200)
        }

        // ---- akun staf ----
        ("GET", ["akun"]) if admin => {
            let daftar: Vec<Value> = n.akun.iter().map(|a| json!({ "nama": a["nama"], "tampil": a["tampil"], "peran": a["peran"], "kelas": a["kelas"] })).collect();
            js(
                json!({ "akun": daftar, "kelas": n.kelas, "peran": daftar_peran(n) }),
                200,
            )
        }
        ("POST", ["akun"]) | ("PUT", ["akun", _]) if admin => {
            let b = urai(badan);
            let baru = cara == "POST";
            let nama = if baru {
                teks(&b, "nama", 40).to_lowercase()
            } else {
                bagian[1].to_string()
            };
            let letak = n.akun.iter().position(|a| a["nama"] == nama.as_str());
            if baru {
                let sah = (3..=30).contains(&nama.len())
                    && nama.bytes().all(|c| {
                        c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'.' || c == b'-'
                    });
                if !sah {
                    return galat(
                        400,
                        "nama pengguna 3 sampai 30 huruf kecil, angka, titik, atau tanda hubung",
                    );
                }
                if nama == "admin" || letak.is_some() {
                    return galat(409, "nama pengguna itu sudah dipakai");
                }
                if n.akun.len() >= 500 {
                    return galat(400, "akun staf paling banyak 500");
                }
            } else if letak.is_none() {
                return galat(404, "akun tidak ada");
            }
            let mut a = letak
                .map(|i| n.akun[i].clone())
                .unwrap_or_else(|| json!({ "nama": nama }));
            for kunci in ["tampil", "peran", "kelas"] {
                if b.get(kunci).is_some() || baru {
                    a[kunci] = json!(teks(&b, kunci, 60));
                }
            }
            if a["tampil"] == "" {
                a["tampil"] = json!(nama);
            }
            let pilihan = a["peran"].as_str().unwrap_or("");
            if !PERAN.iter().any(|x| x.0 == pilihan) && !n.peran.iter().any(|x| x["id"] == pilihan)
            {
                return galat(400, "peran itu tidak ada");
            }
            if a["kelas"] == "" && izin_peran(n, pilihan).1.iter().any(|i| i == "kelas") {
                return galat(
                    400,
                    "peran ini hanya melihat kelasnya sendiri, jadi kelasnya harus diisi",
                );
            }
            let sandi = b["sandi"].as_str().unwrap_or("");
            if baru || !sandi.is_empty() {
                if !(6..=200).contains(&sandi.chars().count()) {
                    return galat(400, "sandi paling sedikit 6 huruf");
                }
                let (garam, turunan) = sandi_baru(sandi);
                a["garam"] = json!(garam);
                a["sandi"] = json!(turunan);
            }
            let lama = n.akun.clone();
            match letak {
                Some(i) => n.akun[i] = a,
                None => n.akun.push(a),
            }
            if let Err(e) = simpan("staf.json", &json!(n.akun)) {
                n.akun = lama;
                return galat(500, &e);
            }
            n.sesi.retain(|_, x| x.nama != nama); // peran atau sandinya berubah: harus masuk lagi
            pesan(if baru { "akun dibuat" } else { "akun disimpan" })
        }
        ("DELETE", ["akun", nama]) if admin => {
            let lama = n.akun.clone();
            n.akun.retain(|a| a["nama"] != *nama);
            if n.akun.len() == lama.len() {
                return galat(404, "akun tidak ada");
            }
            if let Err(e) = simpan("staf.json", &json!(n.akun)) {
                n.akun = lama;
                return galat(500, &e);
            }
            n.sesi.retain(|_, x| x.nama != *nama);
            pesan("akun dihapus")
        }

        // ---- peran buatan admin ----
        ("GET", ["peran"]) if admin => {
            let izin: Vec<Value> = IZIN
                .iter()
                .map(|(id, ket)| json!({ "id": id, "ket": ket }))
                .collect();
            js(json!({ "peran": daftar_peran(n), "izin": izin }), 200)
        }
        ("POST", ["peran"]) | ("PUT", ["peran", _]) if admin => {
            let b = urai(badan);
            let nama = teks(&b, "nama", 30);
            let baru = cara == "POST";
            let id: String = if baru {
                let x: String = nama
                    .to_lowercase()
                    .chars()
                    .map(|c| if c.is_ascii_alphanumeric() { c } else { '-' })
                    .take(20)
                    .collect();
                x.trim_matches('-').to_string()
            } else {
                bagian[1].to_string()
            };
            let letak = n.peran.iter().position(|x| x["id"] == id.as_str());
            if nama.is_empty() || id.is_empty() {
                return galat(400, "nama peran harus diisi dengan huruf atau angka");
            }
            if baru && (letak.is_some() || PERAN.iter().any(|x| x.0 == id)) {
                return galat(409, "peran dengan nama itu sudah ada");
            }
            if !baru && letak.is_none() {
                return galat(404, "peran bawaan tidak bisa diubah");
            }
            if baru && n.peran.len() >= 30 {
                return galat(400, "peran buatan paling banyak 30");
            }
            let izin: Vec<&str> = IZIN
                .iter()
                .map(|x| x.0)
                .filter(|i| {
                    b["izin"]
                        .as_array()
                        .is_some_and(|a| a.iter().any(|x| x == i))
                })
                .collect();
            let butir = json!({ "id": id, "nama": nama, "izin": izin });
            let lama = n.peran.clone();
            match letak {
                Some(i) => n.peran[i] = butir,
                None => n.peran.push(butir),
            }
            if let Err(e) = simpan("peran.json", &json!(n.peran)) {
                n.peran = lama;
                return galat(500, &e);
            }
            js(json!({ "pesan": "peran disimpan", "id": id }), 200)
        }
        ("DELETE", ["peran", id]) if admin => {
            if n.akun.iter().any(|a| a["peran"] == *id) {
                return galat(409, "peran ini masih dipakai akun staf");
            }
            let lama = n.peran.clone();
            n.peran.retain(|x| x["id"] != *id);
            if n.peran.len() == lama.len() {
                return galat(404, "peran bawaan tidak bisa dihapus");
            }
            if let Err(e) = simpan("peran.json", &json!(n.peran)) {
                n.peran = lama;
                return galat(500, &e);
            }
            pesan("peran dihapus")
        }

        // ---- laporan dan cadangan ----
        ("GET", ["laporan"]) if lihat_nilai => {
            js(laporan(n, sekelas.then_some(s.kelas.as_str())), 200)
        }
        ("GET", ["cadangan"]) if admin => {
            let mut isi = Vec::new();
            match tulis_cadangan(n, &waktu_lokal(), None, &mut isi) {
                Ok(()) => Jawab {
                    status: 200,
                    jenis: "application/json",
                    tajuk: "Cache-Control: no-store\r\n",
                    isi,
                },
                Err(e) => galat(500, &format!("log tidak bisa dibaca: {e}")),
            }
        }
        // Memulihkan cadangan mengganti semua peserta dan hasil yang sekarang.
        ("POST", ["cadangan"]) if admin => {
            let b = urai(badan);
            let Some(isi) = b["baris"].as_array().filter(|_| b["cadangan"] == "cbt") else {
                return galat(400, "berkas itu bukan cadangan hasil ujian");
            };
            if isi.len() > 200_000 || isi.iter().any(|x| !x["t"].is_string()) {
                return galat(400, "isi cadangan tidak dikenali");
            }
            let baris: Vec<String> = isi.iter().map(Value::to_string).collect();
            if let Err(e) = tulis_ulang(n, &baris) {
                return galat(500, &e);
            }
            n.peserta.clear();
            n.antre.clear();
            n.urut = 0;
            putar_ulang(&mut n.peserta, &mut n.urut);
            let beda = if b["versi"] == n.ujian.versi.as_str() {
                ""
            } else {
                ". Cadangan ini dari ujian lain, analisis butir bisa tidak cocok"
            };
            pesan(&format!("{} peserta dipulihkan{beda}", n.peserta.len()))
        }

        // ---- setelan ----
        ("GET", ["setelan"]) if admin => {
            let mut j = n.lain.clone();
            (j["batas"], j["kelas"]) = (json!(n.batas), json!(n.kelas));
            js(j, 200)
        }
        ("PUT", ["setelan"]) if admin => {
            let b = urai(badan);
            let Some(batas) = b["batas"].as_i64().filter(|x| (0..=20).contains(x)) else {
                return galat(400, "batas pelanggaran harus angka 0 sampai 20");
            };
            let kelas = daftar_kelas(&b["kelas"]);
            let lain = setelan_lain(&b);
            let mut semua = lain.clone();
            (semua["batas"], semua["kelas"], semua["tertutup"]) =
                (json!(batas), json!(kelas), json!(n.tertutup));
            if let Err(e) = simpan("setelan.json", &semua) {
                return galat(500, &e);
            }
            (n.batas, n.kelas, n.lain) = (batas, kelas, lain);
            pesan("setelan disimpan")
        }

        // ---- bank soal ----
        ("GET", ["bank"]) if pengajar => {
            let daftar: Vec<Value> = n.bank.iter().filter(|b| milik(b)).map(|b| json!({ "id": b["id"], "mapel": b["mapel"],
                "tanya": b["tanya"].as_str().unwrap_or("").chars().take(160).collect::<String>(), "jenis": b.get("jenis").and_then(Value::as_str).unwrap_or("pg"),
                "gambar": b.get("gambar").is_some(), "pemilik": b["pemilik"], "ubah": b["ubah"] })).collect();
            js(json!({ "soal": daftar }), 200)
        }
        ("GET", ["bank", id]) if pengajar => {
            match n
                .bank
                .iter()
                .find(|b| b["id"].as_u64() == id.parse().ok() && milik(b))
            {
                Some(b) => js(b.clone(), 200),
                None => galat(404, "soal tidak ada"),
            }
        }
        // Menerima satu soal, atau berkas berisi banyak soal: { "mapel": "...", "soal": [ ... ] }.
        ("POST", ["bank"]) if pengajar => {
            let v = urai(badan);
            let banyak = v.get("soal").and_then(Value::as_array);
            let daftar: Vec<&Value> = match banyak {
                Some(a) => a.iter().collect(),
                None => vec![&v],
            };
            if daftar.is_empty() || n.bank.len() + daftar.len() > MAKS_BANK {
                return galat(400, &format!("bank soal paling banyak {MAKS_BANK} butir"));
            }
            let mapel = teks(&v, "mapel", 60);
            let mapel = if mapel.is_empty() {
                teks(&v, "judul", 60)
            } else {
                mapel
            };
            let awal = (n.bank.len(), n.bank_urut);
            for (i, x) in daftar.iter().enumerate() {
                let no = if banyak.is_some() {
                    format!("soal ke-{}", i + 1)
                } else {
                    "soal".into()
                };
                match butir_bank(x, &no, &mapel, &s.nama, n.bank_urut + 1) {
                    Ok(b) => {
                        n.bank_urut += 1;
                        n.bank.push(b);
                    }
                    Err(e) => {
                        n.bank.truncate(awal.0);
                        n.bank_urut = awal.1;
                        return galat(400, &e);
                    }
                }
            }
            if let Err(e) = simpan("bank.json", &json!(n.bank)) {
                n.bank.truncate(awal.0);
                n.bank_urut = awal.1;
                return galat(500, &e);
            }
            js(
                json!({ "pesan": format!("{} soal masuk bank", daftar.len()), "id": n.bank_urut }),
                200,
            )
        }
        ("PUT" | "DELETE", ["bank", id]) if pengajar => {
            let Some(i) = n
                .bank
                .iter()
                .position(|b| b["id"].as_u64() == id.parse().ok() && milik(b))
            else {
                return galat(404, "soal tidak ada");
            };
            let lama = n.bank[i].clone();
            if cara == "DELETE" {
                n.bank.remove(i);
            } else {
                let pemilik = lama["pemilik"].as_str().unwrap_or("admin").to_string();
                match butir_bank(
                    &urai(badan),
                    "soal",
                    "",
                    &pemilik,
                    lama["id"].as_u64().unwrap_or(0),
                ) {
                    Ok(b) => n.bank[i] = b,
                    Err(e) => return galat(400, &e),
                }
            }
            if let Err(e) = simpan("bank.json", &json!(n.bank)) {
                if cara == "DELETE" {
                    n.bank.insert(i, lama);
                } else {
                    n.bank[i] = lama;
                }
                return galat(500, &e);
            }
            pesan(if cara == "DELETE" {
                "soal dihapus"
            } else {
                "soal disimpan"
            })
        }
        // Menerbitkan ujian: soal pilihan dari bank menjadi ujian yang dipakai siswa.
        ("POST", ["terbit"]) if pengajar => {
            let b = urai(badan);
            let sedang = n
                .peserta
                .values()
                .filter(|p| p.unduh.is_some() && p.kirim.is_none())
                .count();
            if sedang > 0 && b["paksa"] != true {
                return galat(409, &format!("{sedang} siswa sedang mengerjakan ujian yang sekarang dan tidak akan bisa mengirim jawabannya"));
            }
            let mut soal = Vec::new();
            for id in b["soal"].as_array().into_iter().flatten() {
                match n.bank.iter().find(|x| x["id"] == *id && milik(x)) {
                    Some(x) => soal.push(x.clone()),
                    None => {
                        return galat(400, &format!("soal nomor {id} tidak ada di bank soalmu"))
                    }
                }
            }
            if b["acak"] == true {
                for i in (1..soal.len()).rev() {
                    let r = u64::from_str_radix(&acak(8), 16).unwrap_or(0) as usize;
                    soal.swap(i, r % (i + 1));
                }
            }
            // Sisi kanan soal menjodohkan diacak di sini, sekali, supaya pasangannya tidak sejajar di layar siswa.
            for x in soal.iter_mut().filter(|x| x["jenis"] == "jodoh") {
                let kanan = x["kanan"].as_array().cloned().unwrap_or_default();
                let mut letak: Vec<usize> = (0..kanan.len()).collect();
                for i in (1..letak.len()).rev() {
                    let r = u64::from_str_radix(&acak(8), 16).unwrap_or(0) as usize;
                    letak.swap(i, r % (i + 1));
                }
                let kunci: Vec<Value> = x["kunci"]
                    .as_array()
                    .into_iter()
                    .flatten()
                    .map(|k| json!(letak.iter().position(|l| Some(*l as u64) == k.as_u64())))
                    .collect();
                x["kanan"] = letak.iter().map(|l| kanan[*l].clone()).collect();
                x["kunci"] = json!(kunci);
            }
            let ujian = json!({ "judul": b["judul"], "menit": b["menit"], "soal": soal });
            match periksa_ujian(&ujian) {
                Err(e) => galat(400, &e),
                Ok((u, lengkap)) => {
                    if b["kosongkan"] == true {
                        // Hasil ujian yang lama disimpan dulu, selagi soalnya masih ada.
                        if let Err(e) = arsipkan(n) {
                            return galat(500, &e);
                        }
                    }
                    if let Err(e) = simpan("soal.json", &lengkap) {
                        return galat(500, &e);
                    }
                    n.ujian = u;
                    if b["kosongkan"] == true {
                        hapus_hasil(n);
                    }
                    pesan(&format!(
                        "ujian \"{}\" terbit, {} soal",
                        n.ujian.judul,
                        n.ujian.soal.len()
                    ))
                }
            }
        }
        (
            _,
            ["akun", ..]
            | ["peran", ..]
            | ["setelan"]
            | ["bank", ..]
            | ["terbit"]
            | ["koreksi"]
            | ["laporan"]
            | ["cadangan"]
            | ["daftar"]
            | ["arsip", ..]
            | ["jejak"],
        ) => tolak(),
        _ => galat(404, "alamat tidak ada"),
    }
}

// ---- HTTP ----

fn urai_persen(s: &str) -> Option<String> {
    let (b, mut out, mut i) = (s.as_bytes(), Vec::new(), 0);
    while i < b.len() {
        if b[i] == b'%' {
            out.push(u8::from_str_radix(s.get(i + 1..i + 3)?, 16).ok()?);
            i += 3;
        } else {
            out.push(b[i]);
            i += 1;
        }
    }
    String::from_utf8(out).ok()
}

fn berkas(jalur: &str) -> Jawab {
    let teks = |status, pesan: &str| Jawab {
        status,
        jenis: "text/plain; charset=utf-8",
        tajuk: "",
        isi: pesan.as_bytes().to_vec(),
    };
    if jalur.contains("..") || jalur.contains('\0') || jalur.contains('\\') {
        return teks(400, "Alamat tidak sah");
    }
    let mut j = jalur.to_string();
    if j.ends_with('/') {
        j.push_str("index.html");
    }
    if j == "/admin" || j == "/guru" {
        j = "/admin.html".into();
    }
    let jenis = match j.rsplit('.').next() {
        Some("html") => "text/html; charset=utf-8",
        Some("css") => "text/css; charset=utf-8",
        Some("js") => "text/javascript; charset=utf-8",
        Some("svg") => "image/svg+xml",
        Some("png") => "image/png",
        Some("json") => "application/json",
        _ => "application/octet-stream",
    };
    match fs::read(format!("publik{j}")) {
        // no-cache: halaman selalu ditanyakan lagi ke server kalau ada jaringan, dan diambil dari simpanan kalau tidak ada.
        Ok(isi) => Jawab {
            status: 200,
            jenis,
            tajuk: "Cache-Control: no-cache\r\n",
            isi,
        },
        Err(_) => teks(404, "Halaman tidak ada"),
    }
}

fn layani(n: &Mutex<Negara>, s: TcpStream) -> Option<()> {
    s.set_read_timeout(Some(Duration::from_secs(10))).ok()?;
    s.set_write_timeout(Some(Duration::from_secs(10))).ok()?;
    let _ = s.set_nodelay(true);
    let mut r = BufReader::new(s.try_clone().ok()?);
    let mut baris = String::new();
    r.by_ref().take(8192).read_line(&mut baris).ok()?;
    let mut bagian = baris.split_whitespace();
    let (cara, sasaran) = (bagian.next()?.to_string(), bagian.next()?.to_string());
    let (mut panjang, mut izin) = (0usize, String::new());
    for _ in 0..100 {
        let mut t = String::new();
        r.by_ref().take(8192).read_line(&mut t).ok()?;
        let t = t.trim_end();
        if t.is_empty() {
            break;
        }
        if let Some((k, v)) = t.split_once(':') {
            match k.to_ascii_lowercase().as_str() {
                "content-length" => panjang = v.trim().parse().ok()?,
                "authorization" => izin = v.trim().to_string(),
                _ => {}
            }
        }
    }
    let (mentah, tanya) = sasaran.split_once('?').unwrap_or((&sasaran, ""));
    let jawab = match urai_persen(mentah) {
        None => Jawab {
            status: 400,
            jenis: "text/plain; charset=utf-8",
            tajuk: "",
            isi: b"Alamat tidak sah".to_vec(),
        },
        Some(jalur) => {
            let batas = if demo::nyala() {
                if jalur.starts_with("/api/staf/bank") {
                    512 << 10
                } else {
                    32 << 10
                }
            } else if jalur.starts_with("/api/staf/bank") || jalur == "/api/staf/cadangan" {
                MAKS_SOAL
            } else if jalur == "/api/kirim" || jalur == "/api/kabar" {
                256 << 10
            } else {
                64 << 10
            };
            if panjang > batas {
                galat(400, "kiriman terlalu besar")
            } else {
                let mut badan = vec![0; panjang];
                r.read_exact(&mut badan).ok()?;
                if jalur.starts_with("/api/") {
                    api(n, &cara, &jalur, tanya, &izin, &badan)
                } else {
                    berkas(&jalur)
                }
            }
        }
    };
    let ket = match jawab.status {
        200 => "OK",
        400 => "Bad Request",
        401 => "Unauthorized",
        403 => "Forbidden",
        404 => "Not Found",
        409 => "Conflict",
        500 => "Internal Server Error",
        429 => "Too Many Requests",
        503 => "Service Unavailable",
        _ => "Error",
    };
    let mut w = s;
    let kepala = format!("HTTP/1.1 {} {ket}\r\nContent-Type: {}\r\nContent-Length: {}\r\n{}Connection: close\r\n\r\n", jawab.status, jawab.jenis, jawab.isi.len(), jawab.tajuk);
    w.write_all(kepala.as_bytes()).ok()?;
    w.write_all(&jawab.isi).ok()?;
    w.flush().ok()
}

// muat_negara membaca semua data dari folder aplikasi.
fn muat_negara(sandi: String, kode: String) -> Result<Negara, String> {
    let ujian = muat_ujian()?;
    let _ = fs::remove_file("data.jsonl.baru"); // sisa penghapusan log yang terputus di tengah jalan
    let (mut peserta, mut urut) = (HashMap::new(), 0);
    putar_ulang(&mut peserta, &mut urut);
    let catatan = fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open("data.jsonl")
        .map_err(|e| format!("data.jsonl tidak bisa dibuka: {e}"))?;
    let daftar = |nama: &str| -> Option<Vec<Value>> { muat(nama)?.as_array().cloned() };
    let akun = daftar("staf.json").unwrap_or_default();
    // Bank soal yang belum ada diisi dengan soal ujian yang sedang dipakai, supaya ada yang bisa langsung dilihat.
    let bank = daftar("bank.json").unwrap_or_else(|| {
        let v = muat("soal.json").unwrap_or(Value::Null);
        let mapel = teks(&v, "judul", 60);
        let bank: Vec<Value> = v["soal"]
            .as_array()
            .map(|a| {
                a.iter()
                    .enumerate()
                    .filter_map(|(i, s)| butir_bank(s, "", &mapel, "admin", i as u64 + 1).ok())
                    .collect()
            })
            .unwrap_or_default();
        let _ = simpan("bank.json", &json!(bank));
        bank
    });
    let bank_urut = bank
        .iter()
        .filter_map(|b| b["id"].as_u64())
        .max()
        .unwrap_or(0);
    let setelan = muat("setelan.json").unwrap_or(Value::Null);
    Ok(Negara {
        ujian,
        peserta,
        urut,
        akun,
        peran: daftar("peran.json").unwrap_or_default(),
        daftar: daftar("peserta.json").unwrap_or_default(),
        lain: setelan_lain(&setelan),
        tertutup: daftar_kelas(&setelan["tertutup"]),
        bank,
        bank_urut,
        batas: setelan["batas"].as_i64().unwrap_or(3).clamp(0, 20),
        kelas: daftar_kelas(&setelan["kelas"]),
        sesi: HashMap::new(),
        gagal: HashMap::new(),
        antre: Vec::new(),
        catatan,
        sandi,
        kode,
        demo: demo::Demo::default(),
    })
}

fn main() {
    let gagal = |e: String| -> ! {
        eprintln!("gagal: {e}");
        std::process::exit(1)
    };
    if std::env::var("MODE_DEMO").is_ok_and(|x| x.trim() == "1") {
        if let Err(e) = demo::mulai() {
            gagal(e);
        }
    }
    let mut sandi = std::env::var("SANDI_GURU")
        .unwrap_or_default()
        .trim()
        .to_string();
    if demo::nyala() {
        sandi = demo::SANDI.into();
    }
    if sandi.is_empty() {
        sandi = fs::read_to_string("sandi-guru.txt")
            .unwrap_or_default()
            .trim()
            .to_string();
        if sandi.is_empty() {
            sandi = acak(5);
            let _ = fs::write("sandi-guru.txt", &sandi);
        }
        println!("Halaman staf ada di /admin. Nama pengguna: admin, sandi: {sandi} (ganti lewat variabel SANDI_GURU)");
    }
    let kode = std::env::var("KODE_UJIAN")
        .unwrap_or_default()
        .trim()
        .to_string();
    let mut n = match muat_negara(sandi, kode) {
        Ok(n) => n,
        Err(e) => gagal(e),
    };
    demo::tandai(&mut n);
    let port: u16 = std::env::var("PORT")
        .ok()
        .and_then(|p| p.parse().ok())
        .unwrap_or(3000);
    let dengar = Arc::new(TcpListener::bind(("0.0.0.0", port)).expect("port tidak bisa dipakai"));
    println!(
        "Jalan di port {port}: {} soal, paket {} KB, {} peserta dipulihkan, {} soal di bank, {} akun staf",
        n.ujian.soal.len(),
        n.ujian.paket.len().div_ceil(1024),
        n.peserta.len(),
        n.bank.len(),
        n.akun.len() + 1
    );
    let negara = Arc::new(Mutex::new(n));
    let pekerja: Vec<_> = (0..PEKERJA)
        .map(|_| {
            let (dengar, negara) = (dengar.clone(), negara.clone());
            std::thread::Builder::new()
                .stack_size(1 << 20) // hanya halaman yang tersentuh yang memakai RAM
                .spawn(move || loop {
                    if let Ok((s, _)) = dengar.accept() {
                        layani(&negara, s);
                    }
                })
                .expect("pekerja tidak bisa dibuat")
        })
        .collect();
    for p in pekerja {
        let _ = p.join();
    }
}
