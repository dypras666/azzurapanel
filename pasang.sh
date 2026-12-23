#!/bin/bash
# Pemasang AzzuraPanel satu baris, untuk Debian 13 (trixie) dan turunannya seperti Armbian, di prosesor arm64.
#
#   curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo bash
#
# Skrip ini mengunduh rilis AzzuraPanel, mencocokkan sha256-nya, lalu menjalankan pemasang yang ada di dalam
# arsip. Aman dijalankan lagi: panel diperbarui ke rilis terbaru, datanya tidak disentuh.
#
# Yang bisa diatur lewat variabel. Kalau memakai sudo, tulis variabelnya setelah kata sudo:
#
#   AZZURA_VERSI=1.2.3   memasang rilis tertentu, bukan yang terbaru
#   AZZURA_MODUL=a,b     bagian panel yang langsung dinyalakan, diteruskan ke pemasang di dalam arsip
#   AZZURA_PAKSA=1       tetap memasang di sistem yang bukan Debian 13, dengan risiko sendiri
#   AZZURA_SUMBER=URL    mengambil berkas rilis dari alamat lain, untuk uji
#   AZZURA_UJI=1         uji tanpa root: mengunduh dan memeriksa saja, tidak memasang apa pun
#
#   curl -fsSL .../pasang.sh | sudo AZZURA_MODUL=aplikasi,database bash
#
# Seluruh isinya ada di dalam fungsi dan baru dipanggil di baris paling akhir, jadi unduhan yang terpotong
# tidak menjalankan setengah skrip.
set -euo pipefail

gagal() {
	printf '%sGAGAL:%s %s\n' "${W_MERAH:-}" "${W_POLOS:-}" "$*" >&2
	exit 1
}

awas() { printf '%sPERHATIAN:%s %s\n' "${W_KUNING:-}" "${W_POLOS:-}" "$*" >&2; }

langkah() { printf '%s==>%s %s\n' "${W_TEBAL:-}" "${W_POLOS:-}" "$*"; }

# tolak dipakai untuk syarat sistem. Saat uji (AZZURA_UJI=1) syarat yang tidak terpenuhi cukup dicatat,
# supaya bagian unduh dan periksa bisa dicoba di komputer mana saja.
tolak() {
	if [ "${UJI:-0}" = 1 ]; then
		awas "$* (diabaikan karena AZZURA_UJI=1)"
		return 0
	fi
	gagal "$@"
}

# Warna hanya dipakai kalau keluarannya terminal.
siapkan_warna() {
	W_TEBAL="" W_MERAH="" W_KUNING="" W_POLOS=""
	if [ -t 1 ] && [ -t 2 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-dumb}" != dumb ]; then
		W_TEBAL=$'\033[1m' W_MERAH=$'\033[1;31m' W_KUNING=$'\033[1;33m' W_POLOS=$'\033[0m'
	fi
}

bersihkan() {
	if [ -n "${SEMENTARA:-}" ] && [ -d "$SEMENTARA" ]; then
		rm -rf -- "$SEMENTARA"
	fi
}

bantuan() {
	cat <<'E'
Pemasang AzzuraPanel. Jalankan sebagai root tanpa argumen:

  curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo bash

Pengaturan lewat variabel, ditulis setelah kata sudo:

  AZZURA_VERSI=1.2.3   memasang rilis tertentu, bukan yang terbaru
  AZZURA_MODUL=a,b     bagian panel yang langsung dinyalakan
  AZZURA_PAKSA=1       tetap memasang di sistem yang bukan Debian 13
  AZZURA_SUMBER=URL    mengambil berkas rilis dari alamat lain, untuk uji
  AZZURA_UJI=1         mengunduh dan memeriksa saja, tidak memasang apa pun
E
}

# baca_os membaca berkas os-release tanpa menjalankan isinya. Hasilnya di OS_ID, OS_MIRIP, OS_KODE, OS_VERSI, OS_NAMA.
baca_os() {
	local berkas=$1 baris kunci nilai
	OS_ID="" OS_MIRIP="" OS_KODE="" OS_VERSI="" OS_NAMA=""
	[ -r "$berkas" ] || return 1
	while IFS= read -r baris || [ -n "$baris" ]; do
		baris=${baris%$'\r'}
		kunci=${baris%%=*}
		nilai=${baris#*=}
		nilai=${nilai#[\"\']}
		nilai=${nilai%[\"\']}
		case "$kunci" in
			ID) OS_ID=$nilai ;;
			ID_LIKE) OS_MIRIP=$nilai ;;
			VERSION_CODENAME) OS_KODE=$nilai ;;
			VERSION_ID) OS_VERSI=$nilai ;;
			PRETTY_NAME) OS_NAMA=$nilai ;;
		esac
	done <"$berkas"
}

# debian13 benar kalau yang terbaca baca_os adalah Debian 13 (trixie) atau turunannya, misalnya Armbian.
debian13() {
	case " ${OS_ID:-} ${OS_MIRIP:-} " in
		*" debian "*) ;;
		*) return 1 ;;
	esac
	if [ "${OS_KODE:-}" = trixie ]; then
		return 0
	fi
	# Tanpa nama sandi, yang dilihat nomor versinya.
	local nomor=${OS_VERSI:-}
	[ -z "${OS_KODE:-}" ] && [ "${OS_ID:-}" = debian ] && [ "${nomor%%.*}" = 13 ]
}

# versi_systemd mencetak nomor versi systemd, misalnya 257.
versi_systemd() {
	local keluaran nomor
	keluaran=$(systemctl --version 2>/dev/null) || return 1
	# Baris pertamanya seperti: systemd 257 (257.8-1~deb13u2)
	read -r _ nomor _ <<<"$keluaran" || return 1
	nomor=${nomor%%[!0-9]*}
	[ -n "$nomor" ] || return 1
	printf '%s\n' "$nomor"
}

# ruang_kosong_mb mencetak ruang kosong di sebuah folder, dalam MB.
ruang_kosong_mb() {
	local keluaran kb
	local -a kolom=()
	keluaran=$(df -Pk "$1" 2>/dev/null) || return 1
	# Baris kedua. Kolomnya dihitung dari kanan (KB kosong, persen terpakai, titik kait), karena nama perangkat
	# di kolom pertama bisa memuat spasi.
	{
		read -r _
		read -r -a kolom
	} <<<"$keluaran" || return 1
	[ "${#kolom[@]}" -ge 6 ] || return 1
	kb=${kolom[${#kolom[@]} - 3]}
	[[ $kb =~ ^[0-9]+$ ]] || return 1
	printf '%s\n' "$((kb / 1024))"
}

periksa_sistem() {
	local inti mesin nomor kosong

	[ "$(id -u)" = 0 ] || tolak "pemasang harus dijalankan sebagai root. Tambahkan sudo di depan bash"

	inti=$(uname -s)
	[ "$inti" = Linux ] || tolak "AzzuraPanel hanya untuk Linux, sedangkan sistem ini $inti"

	mesin=$(uname -m)
	case "$mesin" in
		aarch64 | arm64) ARSITEKTUR=arm64 ;;
		x86_64 | amd64) ARSITEKTUR=amd64 ;;
		armv6* | armv7* | armv8l | armhf)
			gagal "sistem ini 32-bit ($mesin). AzzuraPanel butuh Armbian atau Debian 64-bit (arm64)"
			;;
		*) gagal "prosesor $mesin belum didukung. AzzuraPanel dibuat untuk arm64" ;;
	esac

	baca_os "$BERKAS_OS" || true
	if ! debian13; then
		if [ "${AZZURA_PAKSA:-}" = 1 ]; then
			awas "sistem ini ${OS_NAMA:-tidak dikenal}, bukan Debian 13 (trixie). Dilanjutkan karena AZZURA_PAKSA=1"
		else
			tolak "AzzuraPanel dibuat untuk Debian 13 (trixie) dan turunannya seperti Armbian, sedangkan sistem ini ${OS_NAMA:-tidak dikenal}. Untuk tetap mencoba dengan risiko sendiri, tambahkan AZZURA_PAKSA=1 di depan bash"
		fi
	fi
	if ! command -v apt-get >/dev/null 2>&1 || ! command -v dpkg-query >/dev/null 2>&1; then
		tolak "apt-get dan dpkg-query tidak ada. AzzuraPanel memasang kebutuhannya lewat apt"
	fi

	nomor=""
	if [ ! -d "$TANDA_SYSTEMD" ]; then
		tolak "systemd tidak berjalan di sistem ini, padahal semua layanan AzzuraPanel dijalankan systemd"
	elif ! nomor=$(versi_systemd); then
		tolak "versi systemd tidak terbaca"
	elif [ "$nomor" -lt "$SYSTEMD_MIN" ]; then
		tolak "systemd $nomor terlalu lama, butuh versi $SYSTEMD_MIN atau yang lebih baru"
	fi

	kosong=""
	if ! kosong=$(ruang_kosong_mb /); then
		tolak "ruang kosong di penyimpanan tidak terbaca"
	elif [ "$kosong" -lt "$RUANG_MIN_MB" ]; then
		tolak "ruang kosong di / tinggal $kosong MB, butuh sekitar $RUANG_MIN_MB MB"
	fi

	langkah "Sistem: ${OS_NAMA:-tidak dikenal}, $ARSITEKTUR, systemd ${nomor:-tidak ada}, ruang kosong ${kosong:-?} MB"
}

# siapkan_alat memastikan curl dan sertifikat HTTPS ada. Yang kurang dipasang lewat apt.
siapkan_alat() {
	local alat
	local -a kurang=()
	command -v curl >/dev/null 2>&1 || kurang+=(curl)
	if [ "${UJI:-0}" != 1 ] && [ ! -s /etc/ssl/certs/ca-certificates.crt ]; then
		kurang+=(ca-certificates)
	fi
	if [ "${#kurang[@]}" -gt 0 ]; then
		[ "${UJI:-0}" != 1 ] || gagal "perintah ${kurang[*]} tidak ada"
		langkah "Memasang ${kurang[*]}"
		export DEBIAN_FRONTEND=noninteractive
		apt-get -qq -o DPkg::Lock::Timeout=120 update </dev/null ||
			gagal "daftar paket Debian tidak bisa diambil. Periksa sambungan internet, lalu coba lagi"
		apt-get -qq -y -o DPkg::Lock::Timeout=120 -o Dpkg::Use-Pty=0 --no-install-recommends install "${kurang[@]}" </dev/null ||
			gagal "${kurang[*]} tidak bisa dipasang lewat apt"
	fi
	for alat in curl tar gzip sha256sum mktemp; do
		command -v "$alat" >/dev/null 2>&1 || gagal "perintah $alat tidak ada. Pasang dulu, lalu jalankan lagi pemasang ini"
	done
}

# buat_folder_sementara membuat folder kerja di penyimpanan, bukan di /tmp yang memakai RAM. Dihapus saat skrip selesai.
buat_folder_sementara() {
	local induk=$INDUK_SEMENTARA
	if [ "${UJI:-0}" = 1 ] && [ ! -d "$induk" ]; then
		induk=${TMPDIR:-/tmp}
	fi
	SEMENTARA=$(mktemp -d "$induk/azzurapanel.XXXXXXXX") || gagal "folder sementara tidak bisa dibuat di $induk"
	# Program di dalam arsip dijalankan dari folder ini.
	printf '#!/bin/sh\nexit 0\n' >"$SEMENTARA/coba"
	chmod 700 "$SEMENTARA/coba"
	"$SEMENTARA/coba" 2>/dev/null || gagal "program tidak bisa dijalankan dari $induk. Folder itu mungkin dipasang dengan pilihan noexec"
	rm -f -- "$SEMENTARA/coba"
}

# unduh ALAMAT TUJUAN BATAS_BYTE [tampil]: mengambil satu berkas. Dari alamat https tidak pernah turun ke http.
unduh() {
	local alamat=$1 tujuan=$2 batas=$3 tampil=${4:-}
	local -a pilihan=(--fail --location --retry 3 --retry-delay 2 --connect-timeout 20 --max-time 1800 --max-filesize "$batas")
	case "$alamat" in
		https://*) pilihan+=(--proto '=https' --proto-redir '=https' --tlsv1.2) ;;
	esac
	if [ -n "$tampil" ] && [ -t 2 ]; then
		pilihan+=(--progress-bar)
	else
		pilihan+=(--silent --show-error)
	fi
	curl "${pilihan[@]}" --output "$tujuan" "$alamat"
}

# sha256_tercatat DAFTAR NAMA: mencetak sha256 yang dicatat SHA256SUMS untuk satu berkas.
# Gagal kalau barisnya tidak ada, ada lebih dari satu, atau isinya bukan sha256.
sha256_tercatat() {
	local daftar=$1 nama=$2 baris jumlah berkas ketemu="" banyak=0
	while IFS= read -r baris || [ -n "$baris" ]; do
		baris=${baris%$'\r'}
		jumlah=${baris%% *}
		berkas=${baris#* }
		berkas=${berkas# }
		berkas=${berkas#\*}
		if [ "$berkas" = "$nama" ]; then
			ketemu=$jumlah
			banyak=$((banyak + 1))
		fi
	done <"$daftar"
	[ "$banyak" -eq 1 ] || return 1
	[[ $ketemu =~ ^[0-9a-f]{64}$ ]] || return 1
	printf '%s\n' "$ketemu"
}

sha256_berkas() {
	local keluaran
	keluaran=$(sha256sum <"$1") || return 1
	printf '%s\n' "${keluaran%% *}"
}

# periksa_arsip ARSIP: isinya harus satu folder azzurapanel/ saja, berupa berkas dan folder biasa.
periksa_arsip() {
	local arsip=$1 daftar baris
	daftar=$(tar -tzf "$arsip" 2>/dev/null) || gagal "arsip rilis tidak bisa dibuka"
	[ -n "$daftar" ] || gagal "arsip rilis kosong"
	while IFS= read -r baris; do
		case "$baris" in
			azzurapanel | azzurapanel/*) ;;
			*) gagal "arsip rilis berisi jalur di luar folder azzurapanel/: $baris" ;;
		esac
		case "/$baris/" in
			*/../*) gagal "arsip rilis berisi jalur yang tidak wajar: $baris" ;;
		esac
	done <<<"$daftar"
	daftar=$(tar -tvzf "$arsip" 2>/dev/null) || gagal "arsip rilis tidak bisa dibuka"
	while IFS= read -r baris; do
		case "$baris" in
			-* | d*) ;;
			*) gagal "arsip rilis berisi tautan atau berkas khusus: $baris" ;;
		esac
	done <<<"$daftar"
}

utama() {
	local rilis="https://github.com/dypras666/azzurapanel/releases"
	local sumber versi arsip tercatat nyata pemasang kode

	UJI=${AZZURA_UJI:-0}
	SYSTEMD_MIN=254
	RUANG_MIN_MB=300
	BERKAS_OS=/etc/os-release
	TANDA_SYSTEMD=/run/systemd/system
	INDUK_SEMENTARA=/var/tmp
	ARSITEKTUR=""
	SEMENTARA=""
	siapkan_warna

	if [ "$#" -gt 0 ]; then
		bantuan
		case "$1" in
			-h | --help | --bantuan) return 0 ;;
			*) return 2 ;;
		esac
	fi

	trap bersihkan EXIT
	trap 'exit 129' HUP
	trap 'exit 130' INT
	trap 'exit 143' TERM

	if [ "$UJI" = 1 ]; then
		awas "AZZURA_UJI=1: hanya mengunduh dan memeriksa, tidak memasang apa pun"
	fi

	versi=${AZZURA_VERSI:-}
	versi=${versi#v}
	if [ -n "${AZZURA_SUMBER:-}" ]; then
		sumber=${AZZURA_SUMBER%/}
		[ -z "$versi" ] || awas "AZZURA_VERSI diabaikan karena AZZURA_SUMBER diisi"
	elif [ -n "$versi" ]; then
		[[ $versi =~ ^[0-9]+(\.[0-9]+){1,3}$ ]] || gagal "AZZURA_VERSI harus berupa nomor versi seperti 1.2.3"
		sumber="$rilis/download/v$versi"
	else
		sumber="$rilis/latest/download"
	fi
	case "$sumber" in
		https://?*) ;;
		http://?*) awas "berkas rilis diambil lewat HTTP biasa dari $sumber. Itu hanya pantas untuk uji" ;;
		*) gagal "AZZURA_SUMBER harus diawali https://" ;;
	esac

	periksa_sistem
	siapkan_alat
	buat_folder_sementara

	arsip="azzurapanel-linux-$ARSITEKTUR.tar.gz"
	langkah "Mengunduh $arsip dari $sumber"
	unduh "$sumber/SHA256SUMS" "$SEMENTARA/SHA256SUMS" 65536 ||
		gagal "daftar sha256 tidak terunduh dari $sumber. Periksa sambungan internet${versi:+ dan nomor versinya}, lalu coba lagi"
	if ! tercatat=$(sha256_tercatat "$SEMENTARA/SHA256SUMS" "$arsip"); then
		if [ "$ARSITEKTUR" = amd64 ]; then
			gagal "rilis ini tidak menyediakan berkas untuk prosesor x86_64 (amd64). AzzuraPanel dirilis untuk arm64, misalnya STB dengan Armbian"
		fi
		gagal "SHA256SUMS tidak mencatat $arsip dengan benar, jadi unduhannya tidak bisa dipastikan asli"
	fi
	unduh "$sumber/$arsip" "$SEMENTARA/$arsip" 209715200 tampil ||
		gagal "$arsip tidak terunduh. Periksa sambungan internet, lalu coba lagi"
	nyata=$(sha256_berkas "$SEMENTARA/$arsip") || gagal "sha256 unduhan tidak bisa dihitung"
	if [ "$nyata" != "$tercatat" ]; then
		gagal "sha256 $arsip tidak cocok dengan SHA256SUMS, jadi tidak dipasang. Unduhannya rusak atau bukan berkas rilis yang asli. Coba jalankan lagi"
	fi
	langkah "sha256 cocok: $nyata"

	periksa_arsip "$SEMENTARA/$arsip"
	mkdir "$SEMENTARA/isi"
	tar -xzf "$SEMENTARA/$arsip" -C "$SEMENTARA/isi" --no-same-owner || gagal "arsip rilis tidak bisa dibuka"
	pemasang="$SEMENTARA/isi/azzurapanel/pasang.sh"
	if [ ! -f "$pemasang" ] || [ ! -f "$SEMENTARA/isi/azzurapanel/azzurapanel" ]; then
		gagal "arsip rilis tidak berisi azzurapanel/pasang.sh dan program azzurapanel"
	fi

	if [ "$UJI" = 1 ]; then
		langkah "AZZURA_UJI=1: unduhan dan isi arsip lolos pemeriksaan. Tidak ada yang dipasang"
		return 0
	fi

	if [ -n "${AZZURA_MODUL+x}" ]; then
		export AZZURA_MODUL
	fi
	chmod 755 "$pemasang"
	langkah "Menjalankan pemasang AzzuraPanel"
	kode=0
	"$pemasang" </dev/null || kode=$?
	if [ "$kode" -ne 0 ]; then
		printf '%sGAGAL:%s pemasang berhenti dengan kode %s. Perbaiki penyebab di atas, lalu jalankan lagi pemasang ini\n' "${W_MERAH:-}" "${W_POLOS:-}" "$kode" >&2
	fi
	return "$kode"
}

utama "$@"
