// Mode demo (MODE_DEMO=1): aplikasi terbuka untuk siapa saja, akun dan sandinya diumumkan, dan semua isinya kembali ke
// folder awal/ setiap satu jam (DEMO_MENIT mengubah jedanya). Tidak ada pengatur waktu: umurnya diperiksa saat ada permintaan masuk.
use super::*;
use std::sync::atomic::{AtomicBool, Ordering};

pub const SANDI: &str = "demo1234";
const JEDA_TOMBOL: u64 = 60 * 1000;
const MAKS_LOG: usize = 3 << 20;
const MAKS_PESERTA: usize = 300;
const MAKS_BUTIR: usize = 300;
const MAKS_AKUN: usize = 40;
const MAKS_ARSIP: usize = 30;
const MAKS_SESI: usize = 500;
const TANDA: &str = "demo.tanda";
const ISI: [&str; 8] = [
    "data.jsonl",
    "bank.json",
    "soal.json",
    "staf.json",
    "peran.json",
    "peserta.json",
    "setelan.json",
    "staf.jsonl",
];

static NYALA: AtomicBool = AtomicBool::new(false);

fn umur() -> u64 {
    let menit = std::env::var("DEMO_MENIT")
        .ok()
        .and_then(|x| x.trim().parse::<u64>().ok());
    menit.unwrap_or(60).clamp(1, 1440) * 60_000
}

pub fn nyala() -> bool {
    NYALA.load(Ordering::Relaxed)
}

#[derive(Default)]
pub struct Demo {
    sejak: u64,
    akun: Vec<String>, // akun dari folder awal, tidak bisa diubah supaya pengunjung lain tetap bisa masuk
    contoh: u64,       // peserta dengan nomor urut sampai sini berasal dari folder awal
    log: usize,
}

impl Demo {
    // Log dibatasi, supaya permintaan yang berulang-ulang tidak memenuhi penyimpanan sebelum waktunya kembali ke awal.
    pub fn boleh_catat(&mut self, panjang: usize) -> bool {
        self.log += panjang;
        !nyala() || self.log < MAKS_LOG
    }
}

// mulai menyalakan mode demo. Folder yang sudah berisi ujian sungguhan ditolak, karena isinya akan terhapus.
pub fn mulai() -> Result<(), String> {
    if !std::path::Path::new("awal/soal.json").exists() {
        return Err("mode demo butuh folder awal/ berisi data awalnya".into());
    }
    let terpakai = ISI
        .iter()
        .any(|x| fs::metadata(x).is_ok_and(|m| m.len() > 0))
        || fs::read_dir("arsip").is_ok_and(|mut x| x.next().is_some());
    if terpakai && !std::path::Path::new(TANDA).exists() {
        return Err("folder ini sudah berisi data ujian. Mode demo akan menghapusnya, jadi pasang di aplikasi lain".into());
    }
    fs::write(
        TANDA,
        "Folder ini dipakai mode demo. Semua datanya terhapus setiap jam.\n",
    )
    .map_err(|e| e.to_string())?;
    NYALA.store(true, Ordering::Relaxed);
    salin()
}

// salin mengganti semua data dengan isi folder awal. Waktu di log awal ditulis relatif: "@-1500" berarti 1500 detik lalu.
fn salin() -> Result<(), String> {
    let _ = fs::remove_dir_all("arsip");
    for nama in ISI {
        let Ok(isi) = fs::read_to_string(format!("awal/{nama}")) else {
            let _ = fs::remove_file(nama);
            continue;
        };
        let isi = if nama.ends_with(".jsonl") {
            geser(&isi, kini())
        } else {
            isi
        };
        fs::write(nama, isi).map_err(|e| format!("{nama} tidak tersimpan: {e}"))?;
    }
    Ok(())
}

fn geser(isi: &str, k: u64) -> String {
    let mut keluar = String::new();
    for baris in isi.lines() {
        let Ok(Value::Object(mut b)) = serde_json::from_str::<Value>(baris) else {
            continue;
        };
        for (kunci, nilai) in b.iter_mut() {
            let detik = nilai
                .as_str()
                .and_then(|x| x.strip_prefix("@-"))
                .and_then(|x| x.parse::<u64>().ok());
            if let Some(d) = detik {
                let ms = k.saturating_sub(d * 1000);
                *nilai = if kunci == "w" {
                    json!(waktu(ms))
                } else {
                    json!(ms)
                };
            }
        }
        keluar.push_str(&Value::Object(b).to_string());
        keluar.push('\n');
    }
    keluar
}

pub fn tandai(n: &mut Negara) {
    n.demo = Demo {
        sejak: kini(),
        akun: n
            .akun
            .iter()
            .filter_map(|a| a["nama"].as_str().map(String::from))
            .collect(),
        contoh: n.urut,
        log: 0,
    };
}

fn kembalikan(n: &mut Negara) -> Result<(), String> {
    salin()?;
    let mut baru = muat_negara(SANDI.into(), String::new())?;
    tandai(&mut baru);
    // Yang masuk dengan akun demo tidak perlu masuk lagi.
    baru.sesi = std::mem::take(&mut n.sesi);
    baru.sesi
        .retain(|_, s| s.nama == "admin" || baru.demo.akun.contains(&s.nama));
    *n = baru;
    Ok(())
}

pub fn periksa(n: &mut Negara) {
    if !nyala() {
        return;
    }
    if kini().saturating_sub(n.demo.sejak) >= umur() {
        if let Err(e) = kembalikan(n) {
            eprintln!("demo tidak bisa dikembalikan: {e}");
            n.demo.sejak = kini(); // dicoba lagi di putaran berikutnya, bukan di setiap permintaan
        }
    }
    if n.sesi.len() > MAKS_SESI {
        if let Some(tua) = n
            .sesi
            .iter()
            .min_by_key(|(_, s)| s.sentuh)
            .map(|(t, _)| t.clone())
        {
            n.sesi.remove(&tua);
        }
    }
    // Peserta contoh tidak punya perangkat sungguhan. Sebagian dibuat tampak online, satu dibiarkan terputus.
    let k = kini();
    for p in n
        .peserta
        .values_mut()
        .filter(|p| p.no <= n.demo.contoh && p.no % 5 != 0)
    {
        p.terlihat = k;
    }
}

// kabar untuk halaman siswa dan halaman masuk staf.
pub fn kabar(n: &Negara) -> Value {
    if !nyala() {
        return Value::Null;
    }
    let mut akun = vec![json!({ "nama": "admin", "sebutan": "Admin" })];
    for a in n.akun.iter().filter(|a| {
        a["nama"]
            .as_str()
            .is_some_and(|x| n.demo.akun.iter().any(|y| y == x))
    }) {
        akun.push(json!({ "nama": a["nama"], "sebutan": izin_peran(n, a["peran"].as_str().unwrap_or("")).0 }));
    }
    let sisa = umur().saturating_sub(kini().saturating_sub(n.demo.sejak)) / 1000;
    json!({ "sisa": sisa, "sandi": SANDI, "akun": akun })
}

// tamu mengganti nama dan nomor yang diketik pengunjung, supaya tidak ada nama orang yang tampil ke pengunjung lain.
pub fn tamu(n: &Negara, id: &str) -> Result<(String, String), Jawab> {
    match n.peserta.get(id) {
        Some(p) => Ok((p.nama.clone(), p.nomor.clone())),
        None if n.peserta.len() >= MAKS_PESERTA => {
            Err(galat(503, "demo sedang penuh, coba lagi nanti"))
        }
        None => Ok((format!("Tamu {}", n.urut + 1), format!("T{}", n.urut + 1))),
    }
}

// staf menangani tombol "kembalikan ke awal" dan menolak yang bisa mengganggu pengunjung lain.
pub fn staf(
    n: &mut Negara,
    cara: &str,
    bagian: &[&str],
    izin: &str,
    badan: &[u8],
) -> Option<Jawab> {
    if !nyala()
        || cara == "GET"
        || !n
            .sesi
            .contains_key(izin.strip_prefix("Bearer ").unwrap_or(""))
    {
        return None;
    }
    let tolak = |x: &str| Some(galat(403, x));
    match (cara, bagian) {
        ("POST", ["ulang"]) => {
            if kini().saturating_sub(n.demo.sejak) < JEDA_TOMBOL {
                return Some(galat(429, "baru saja dikembalikan, tunggu satu menit"));
            }
            Some(match kembalikan(n) {
                Ok(()) => pesan("semua isi demo kembali ke awal"),
                Err(e) => galat(500, &e),
            })
        }
        ("PUT", ["sandi"]) => tolak("di demo, sandi tidak bisa diganti"),
        ("PUT" | "DELETE", ["akun", nama]) if n.demo.akun.iter().any(|x| x == nama) => tolak(
            "akun demo ini dipakai pengunjung lain, jadi tidak bisa diubah. Coba tambah akun baru",
        ),
        ("POST", ["akun"]) if n.akun.len() >= MAKS_AKUN => tolak("akun di demo sudah penuh"),
        ("POST", ["cadangan"]) => tolak("di demo, memulihkan cadangan dimatikan"),
        ("DELETE", ["hasil"]) | ("POST", ["terbit"])
            if fs::read_dir("arsip").is_ok_and(|x| x.count() >= MAKS_ARSIP) =>
        {
            tolak("arsip di demo sudah penuh, tunggu sampai kembali ke awal")
        }
        ("POST" | "PUT", ["bank", ..]) => {
            let b = urai(badan);
            let satu = std::slice::from_ref(&b);
            let soal = b["soal"].as_array().map_or(satu, |a| a.as_slice());
            if cara == "POST" && n.bank.len() + soal.len() > MAKS_BUTIR {
                return tolak("bank soal di demo sudah penuh");
            }
            // Hanya gambar yang sudah ada di bank yang diterima.
            let asing = soal
                .iter()
                .filter_map(|s| s["gambar"].as_str())
                .any(|g| !g.is_empty() && !n.bank.iter().any(|x| x["gambar"] == g));
            if asing {
                return tolak(
                    "di demo, gambar baru tidak disimpan karena halamannya terbuka untuk umum",
                );
            }
            None
        }
        _ => None,
    }
}

#[cfg(test)]
mod uji {
    use super::*;

    #[test]
    fn waktu_relatif_digeser() {
        let k = 1_800_000_000_000;
        let v: Value = serde_json::from_str(&geser(
            "{\"t\":\"mulai\",\"ms\":\"@-60\",\"w\":\"@-60\",\"nama\":\"@budi\"}\nrusak\n",
            k,
        ))
        .unwrap();
        assert_eq!(v["ms"], json!(k - 60_000));
        assert_eq!(v["w"], json!(waktu(k - 60_000)));
        assert_eq!(v["nama"], "@budi");
    }
}
