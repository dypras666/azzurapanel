// Ujian berbasis komputer (CBT) yang sama dengan contoh cbt-offline, ditulis dengan Rust dan dipasang di panel
// sebagai program jadi (jenis biner). API-nya sama persis, jadi halaman siswa dan guru di ../cbt-offline/publik
// dipakai apa adanya.
//
// Bedanya dengan versi Bun: datanya dicatat ke data.jsonl (satu baris per kejadian), bukan SQLite, dan paket soal
// dikirim dengan Content-Encoding deflate. Setelan lewat variabel lingkungan: PORT, KODE_UJIAN, SANDI_GURU
// (kalau kosong dibuatkan, disimpan di sandi-guru.txt, dan ditulis ke log), SELISIH_JAM (bawaan 7, WIB).
use serde_json::{json, Map, Value};
use std::collections::HashMap;
use std::fs;
use std::hash::{BuildHasher, Hasher};
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::sync::{Arc, Mutex};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

const BATAS_GILIRAN: u64 = 20_000;
const BATAS_DIAM: u64 = 30_000;
const MAKS_ANTRE: usize = 500;
const MAKS_SOAL: usize = 8 << 20;
const PEKERJA: usize = 4;

struct Ujian {
    judul: String,
    menit: i64,
    soal: Vec<(usize, i64)>, // (jumlah pilihan, kunci), urut menurut id mulai 1
    versi: String,
    paket: Vec<u8>, // paket soal tanpa kunci, sudah dimampatkan
}

#[derive(Default, Clone)]
struct Peserta {
    nama: String,
    nomor: String,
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

struct Negara {
    ujian: Ujian,
    peserta: HashMap<String, Peserta>,
    antre: Vec<Tiket>,
    catatan: fs::File,
    sandi: String,
    kode: String,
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
    let selisih: i64 = std::env::var("SELISIH_JAM")
        .ok()
        .and_then(|x| x.parse().ok())
        .unwrap_or(7);
    let d = (kini() / 1000) as i64 + selisih * 3600;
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

// acak memakai benih acak pustaka standar (diambil dari sistem), cukup untuk nomor tiket dan sandi percobaan.
fn acak(bita: usize) -> String {
    let mut s = String::new();
    while s.len() < bita * 2 {
        let mut h = std::collections::hash_map::RandomState::new().build_hasher();
        h.write_u64(kini());
        s.push_str(&format!("{:016x}", h.finish()));
    }
    s.truncate(bita * 2);
    s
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
    for (i, s) in daftar.iter().enumerate() {
        let no = format!("soal ke-{}", i + 1);
        let tanya = s
            .get("tanya")
            .and_then(Value::as_str)
            .filter(|t| !t.trim().is_empty())
            .ok_or(format!("{no}: tanya wajib diisi"))?;
        let pilihan = s
            .get("pilihan")
            .and_then(Value::as_array)
            .filter(|p| {
                (2..=6).contains(&p.len())
                    && p.iter()
                        .all(|q| q.as_str().is_some_and(|t| !t.trim().is_empty()))
            })
            .ok_or(format!("{no}: pilihan harus 2 sampai 6 teks"))?;
        let kunci = s
            .get("kunci")
            .and_then(Value::as_i64)
            .filter(|k| *k >= 0 && (*k as usize) < pilihan.len())
            .ok_or(format!(
                "{no}: kunci harus nomor pilihan yang benar, dihitung dari 0"
            ))?;
        let mut butir = Map::new();
        butir.insert("id".into(), json!(i + 1));
        butir.insert("tanya".into(), json!(tanya));
        if let Some(g) = s.get("gambar") {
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
        butir.insert("pilihan".into(), json!(pilihan));
        polos.push(Value::Object(butir.clone()));
        butir.insert("kunci".into(), json!(kunci));
        lengkap.push(Value::Object(butir));
        soal.push((pilihan.len(), kunci));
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
            format!(r#"<rect x="{}" y="{}" width="34" height="{t}" rx="3" fill="hsl({} 60% 50%)"/><text x="{}" y="166" font-size="12" text-anchor="middle">{}</text><text x="{}" y="{}" font-size="11" text-anchor="middle">{v}</text>"#,
                20 + x, 150.0 - t, (i * 29 + j as i64 * 40) % 360, 37 + x, b"ABCDEF"[j] as char, 37 + x, 144.0 - t)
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
        if let Some(t) = self.antre.first_mut() {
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
        let posisi = self.antre.iter().position(|t| t.id == id).unwrap_or(0);
        let tunggu = if posisi == 0 {
            0
        } else {
            (300 + (posisi - 1) * 400).min(8000)
        };
        json!({ "tiket": id, "posisi": posisi, "antre": self.antre.len(), "tunggu": tunggu })
    }

    // giliran mengembalikan pemilik tiket kalau tiket itu memang yang paling depan dan jenisnya cocok.
    fn giliran(&mut self, id: &str, kirim: bool) -> Option<String> {
        let k = kini();
        self.rapikan(k);
        let t = self.antre.first_mut()?;
        if t.id != id || t.kirim != kirim {
            return None;
        }
        t.sentuh = k;
        Some(t.peserta.clone())
    }
}

fn putar_ulang(peserta: &mut HashMap<String, Peserta>) {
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
                let p = peserta.entry(id).or_insert_with(|| Peserta {
                    masuk: w,
                    ..Default::default()
                });
                p.nama = teks(&v, "nama", 60);
                p.nomor = teks(&v, "nomor", 20);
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
                }
            }
            Some("hapus") => peserta.clear(),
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
fn nilai(benar: Option<i64>, jumlah: Option<i64>) -> Value {
    match (benar, jumlah) {
        (Some(b), Some(j)) if j > 0 => {
            let n = (b as f64 / j as f64 * 1000.0).round() / 10.0;
            if n.fract() == 0.0 {
                json!(n as i64)
            } else {
                json!(n)
            }
        }
        _ => Value::Null,
    }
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
    let mut n = n.lock().unwrap_or_else(|e| e.into_inner());
    let n = &mut *n;
    match (cara, jalur) {
        ("GET", "/api/ujian") => js(
            json!({ "judul": n.ujian.judul, "menit": n.ujian.menit, "soal": n.ujian.soal.len(), "versi": n.ujian.versi, "ukuran": n.ujian.paket.len(), "kode": !n.kode.is_empty() }),
            200,
        ),
        ("POST", "/api/masuk") => {
            let b = urai(badan);
            let (id, nama, nomor) = (
                teks(&b, "id", 64),
                teks(&b, "nama", 60),
                teks(&b, "nomor", 20),
            );
            if !hex(&id, 32) || nama.is_empty() || nomor.is_empty() {
                return galat(400, "nama dan nomor peserta wajib diisi");
            }
            if !n.kode.is_empty() && !sama(&teks(&b, "kode", 64), &n.kode) {
                return galat(403, "kode ujian salah");
            }
            let w = waktu_lokal();
            let p = n.peserta.entry(id.clone()).or_insert_with(|| Peserta {
                masuk: w.clone(),
                ..Default::default()
            });
            (p.nama, p.nomor) = (nama.clone(), nomor.clone());
            let p = p.clone();
            n.catat(
                json!({ "t": "masuk", "id": id, "nama": nama, "nomor": nomor, "w": w }),
                false,
            );
            js(
                json!({ "versi": n.ujian.versi, "terkirim": p.kirim.is_some(), "nilai": nilai(p.benar, p.jumlah), "benar": p.benar, "jumlah": p.jumlah }),
                200,
            )
        }
        ("POST", "/api/antre") => {
            let b = urai(badan);
            let kirim = b["jenis"] == "kirim";
            let id = teks(&b, "peserta", 64);
            if !n.peserta.contains_key(&id) {
                return galat(401, "masuk dulu");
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
                return js(
                    json!({ "terkirim": true, "benar": p.benar, "jumlah": p.jumlah, "nilai": nilai(p.benar, p.jumlah) }),
                    200,
                );
            }
            let tiket = teks(&b, "tiket", 32);
            if n.giliran(&tiket, true).as_deref() != Some(id.as_str()) {
                return galat(429, "belum giliranmu");
            }
            if b["versi"].as_str() != Some(n.ujian.versi.as_str()) {
                n.lepas(&tiket);
                return galat(409, "soal di server sudah diganti, hubungi guru");
            }
            let (mut benar, mut bersih) = (0i64, Map::new());
            for (i, (pilihan, kunci)) in n.ujian.soal.iter().enumerate() {
                let no = (i + 1).to_string();
                if let Some(j) = b["jawaban"]
                    .get(&no)
                    .and_then(Value::as_i64)
                    .filter(|j| *j >= 0 && (*j as usize) < *pilihan)
                {
                    bersih.insert(no, json!(j));
                    benar += (j == *kunci) as i64;
                }
            }
            let angka = |x: &Value| {
                x.as_f64()
                    .filter(|f| f.is_finite())
                    .map(|f| f.trunc() as i64)
            };
            let (w, jumlah) = (waktu_lokal(), n.ujian.soal.len() as i64);
            let p = n.peserta.get_mut(&id).unwrap();
            (p.kirim, p.mulai, p.selesai, p.benar, p.jumlah) = (
                Some(w.clone()),
                angka(&b["mulai"]),
                angka(&b["selesai"]),
                Some(benar),
                Some(jumlah),
            );
            let baris = json!({ "t": "kirim", "id": id, "w": w, "mulai": p.mulai, "selesai": p.selesai, "jawaban": bersih, "benar": benar, "jumlah": jumlah });
            n.catat(baris, true);
            n.lepas(&tiket);
            js(
                json!({ "terkirim": true, "benar": benar, "jumlah": jumlah, "nilai": nilai(Some(benar), Some(jumlah)) }),
                200,
            )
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
        _ if jalur.starts_with("/api/guru/") => {
            if !sama(izin, &format!("Bearer {}", n.sandi)) {
                return galat(401, "sandi guru salah");
            }
            let mut semua: Vec<&Peserta> = n.peserta.values().collect();
            semua.sort_by(|a, b| (&a.nomor, &a.nama).cmp(&(&b.nomor, &b.nama)));
            match (cara, jalur) {
                ("GET", "/api/guru/rekap") => {
                    let daftar: Vec<Value> = semua.iter().map(|p| json!({ "nama": p.nama, "nomor": p.nomor, "masuk": p.masuk, "unduh": p.unduh, "kirim": p.kirim,
                        "mulai": p.mulai, "selesai": p.selesai, "benar": p.benar, "jumlah": p.jumlah, "nilai": nilai(p.benar, p.jumlah) })).collect();
                    let k = kini();
                    n.rapikan(k);
                    js(
                        json!({ "judul": n.ujian.judul, "menit": n.ujian.menit, "soal": n.ujian.soal.len(), "versi": n.ujian.versi, "ukuran": n.ujian.paket.len(), "antre": n.antre.len(), "peserta": daftar }),
                        200,
                    )
                }
                ("GET", "/api/guru/hasil.csv") => {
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
                        String::from("nomor,nama,unduh,kirim,benar,jumlah,nilai,menit\r\n");
                    for p in semua {
                        let menit = match (p.mulai, p.selesai) {
                            (Some(a), Some(b)) if a != 0 && b != 0 => {
                                ((b - a) as f64 / 60000.0).round().to_string()
                            }
                            _ => String::new(),
                        };
                        let nl = match nilai(p.benar, p.jumlah) {
                            Value::Null => String::new(),
                            v => v.to_string(),
                        };
                        let kolom = [
                            p.nomor.clone(),
                            p.nama.clone(),
                            p.unduh.clone().unwrap_or_default(),
                            p.kirim.clone().unwrap_or_default(),
                            pilih(p.benar),
                            pilih(p.jumlah),
                            nl,
                            menit,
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
                ("PUT", "/api/guru/soal") => {
                    let v = urai(badan);
                    match periksa_ujian(&v) {
                        Err(e) => galat(400, &e),
                        Ok((u, lengkap)) => {
                            if let Err(e) =
                                fs::write("soal.json", serde_json::to_vec_pretty(&lengkap).unwrap())
                            {
                                return galat(500, &format!("soal tidak tersimpan: {e}"));
                            }
                            n.ujian = u;
                            js(
                                json!({ "pesan": format!("{} soal disimpan", n.ujian.soal.len()), "versi": n.ujian.versi }),
                                200,
                            )
                        }
                    }
                }
                ("DELETE", "/api/guru/hasil") => {
                    n.peserta.clear();
                    n.antre.clear();
                    let _ = n.catatan.set_len(0);
                    n.catat(json!({ "t": "hapus" }), true);
                    js(json!({ "pesan": "semua peserta dan hasil dihapus" }), 200)
                }
                _ => galat(404, "alamat tidak ada"),
            }
        }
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
    if j == "/guru" {
        j = "/guru.html".into();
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
            let batas = if jalur == "/api/guru/soal" {
                MAKS_SOAL
            } else if jalur == "/api/kirim" {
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

fn main() {
    let ujian = muat_ujian().unwrap_or_else(|e| {
        eprintln!("gagal: {e}");
        std::process::exit(1)
    });
    let mut sandi = std::env::var("SANDI_GURU")
        .unwrap_or_default()
        .trim()
        .to_string();
    if sandi.is_empty() {
        sandi = fs::read_to_string("sandi-guru.txt")
            .unwrap_or_default()
            .trim()
            .to_string();
        if sandi.is_empty() {
            sandi = acak(5);
            let _ = fs::write("sandi-guru.txt", &sandi);
        }
        println!("Sandi halaman guru: {sandi} (ganti lewat variabel SANDI_GURU)");
    }
    let mut peserta = HashMap::new();
    putar_ulang(&mut peserta);
    let catatan = fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open("data.jsonl")
        .expect("data.jsonl tidak bisa dibuka");
    let port: u16 = std::env::var("PORT")
        .ok()
        .and_then(|p| p.parse().ok())
        .unwrap_or(3000);
    let dengar = Arc::new(TcpListener::bind(("0.0.0.0", port)).expect("port tidak bisa dipakai"));
    println!(
        "Jalan di port {port}: {} soal, paket {} KB, {} peserta dipulihkan",
        ujian.soal.len(),
        ujian.paket.len().div_ceil(1024),
        peserta.len()
    );
    let negara = Arc::new(Mutex::new(Negara {
        ujian,
        peserta,
        antre: Vec::new(),
        catatan,
        sandi,
        kode: std::env::var("KODE_UJIAN")
            .unwrap_or_default()
            .trim()
            .to_string(),
    }));
    let pekerja: Vec<_> = (0..PEKERJA)
        .map(|_| {
            let (dengar, negara) = (dengar.clone(), negara.clone());
            std::thread::Builder::new()
                .stack_size(256 << 10)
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
