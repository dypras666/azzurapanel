#!/bin/sh
# Pasang atau perbarui AzzuraPanel di Debian 13 / Armbian. Aman dijalankan berulang kali.
# Taruh program "azzurapanel" di folder yang sama, lalu jalankan sebagai root: sh pasang.sh
#
# Yang dipasang hanya panelnya. Bagian lain (MariaDB, container, firewall, dan seterusnya) dipilih di panel saat
# pertama dibuka, dan paket Debian-nya baru diunduh saat itu. Untuk langsung memasangnya dari sini:
#
#   AZZURA_MODUL=database,container sh pasang.sh
#
# Pilihannya: aplikasi, database, container, domain, terminal, optimasi, pembaruan. Tanpa AZZURA_MODUL, yang menyala
# sejak awal adalah terminal, optimasi, dan pembaruan (pembaruan keamanan Debian otomatis), dan di pemasangan pertama
# juga hotspot darurat: kalau STB yang punya WiFi tidak dapat jaringan, ia memancarkan WiFi sendiri supaya panel tetap
# bisa dibuka. AZZURA_MODUL= (kosong) berarti panel saja.
# AZZURA_PEMBARUAN=1 dipakai pembaruan otomatis: tidak ada paket yang dipasang dan kode awal tidak ditampilkan.
set -eu
cd "$(dirname "$0")"
gagal() { echo "GAGAL: $1" >&2; exit 1; }
[ "$(id -u)" = 0 ] || gagal "jalankan sebagai root"
[ -f azzurapanel ] || gagal "program azzurapanel tidak ada di folder ini"
chmod 755 azzurapanel
VERSI=$(./azzurapanel versi) || gagal "program azzurapanel ini bukan untuk jenis prosesor server ini"
command -v systemctl >/dev/null 2>&1 || gagal "systemd tidak ada di sistem ini"

perbarui=${AZZURA_PEMBARUAN:-0}
paket='' nyala=''
for m in $(printf %s "${AZZURA_MODUL:-}" | tr ',' ' '); do
	case $m in
		database | container) paket="$paket-$m" ;;
		terminal) nyala="$nyala azzuraterminal.socket" ;;
		optimasi) nyala="$nyala azzuraoptimasi.service" ;;
		pembaruan) nyala="$nyala azzurakeamanan.timer" ;;
		aplikasi | domain) ;; # tidak butuh paket Debian, jadi sudah menyala sejak awal
		firewall | waf) gagal "AZZURA_MODUL: $m dinyalakan dari halaman Plugin di panel, supaya port yang sedang dipakai tidak ikut tertutup" ;;
		*) gagal "AZZURA_MODUL: bagian \"$m\" tidak dikenal. Pilihannya: aplikasi, database, container, domain, terminal, optimasi, pembaruan" ;;
	esac
done
# Bagian yang menyala sejak awal dinyalakan satu kali saja, yaitu saat berkas layanannya pertama kali dipasang.
# Kalau nanti dimatikan dari panel, pembaruan berikutnya tidak menyalakannya lagi.
if [ -z "${AZZURA_MODUL+x}" ]; then
	[ -e /etc/systemd/system/azzuraoptimasi.service ] || nyala="$nyala azzuraoptimasi.service"
	[ -e /etc/systemd/system/azzuraterminal.socket ] || nyala="$nyala azzuraterminal.socket"
	[ -e /etc/systemd/system/azzurakeamanan.timer ] || nyala="$nyala azzurakeamanan.timer"
fi
# Hotspot darurat hanya disiapkan di pemasangan yang benar-benar baru, dan hanya kalau servernya punya WiFi.
hotspot=tidak
if [ -z "${AZZURA_MODUL+x}" ] && [ "$perbarui" != 1 ] && [ ! -e /var/lib/azzurapanel/panel.json ]; then
	for w in /sys/class/net/wl*; do
		if [ -e "$w/phy80211" ] || [ -e "$w/wireless" ]; then hotspot=ya; fi
	done
fi

# Salin hanya kalau isinya berbeda. Hasilnya 0 kalau ada yang berubah.
salin() { # asal tujuan mode
	cmp -s "$1" "$2" && return 1
	mkdir -p "$(dirname "$2")"
	install -m "$3" "$1" "$2.baru"
	mv -f "$2.baru" "$2"
}

db=tidak panel=tidak tunnel=tidak unit=tidak
# Setelan MariaDB hanya diperbarui kalau bagian database sudah pernah dinyalakan. Saat pertama dinyalakan, panel yang menaruhnya.
maria=/etc/mysql/mariadb.conf.d/90-azzurapanel.cnf
if [ -e $maria ]; then
	salin mariadb.cnf $maria 644 && db=ya
fi
salin podman.conf /etc/systemd/system/podman.service.d/azzurapanel.conf 644 && unit=ya
for u in azzurapanel.socket azzurapanel.service; do
	salin $u "/etc/systemd/system/$u" 644 && unit=ya panel=ya
done
for u in azzura-app@.service azzura-siap@.service azzura-go@.service azzura-perintah@.service azzura-bun@.service azzura-plugin@.service azzuramodul@.service \
	azzuraoptimasi.service azzuraperbarui.service azzurafirewall.service azzurakeamanan.service azzurakeamanan.timer \
	azzurawifi.service azzurawifi-pindai.service azzuradesktop.service azzuraterminal.socket azzuraterminal@.service \
	azzurapenyimpanan@.service azzurapenyimpanan-atur@.service; do
	salin $u "/etc/systemd/system/$u" 644 && unit=ya
done
salin pasir.conf /etc/systemd/system/azzura-.service.d/pasir.conf 644 && unit=ya
for u in azzurapanel-tunnel.service azzurapanel-tunnel-cepat.service; do
	salin $u "/etc/systemd/system/$u" 644 && unit=ya tunnel=ya
done
salin tunnel.conf /etc/systemd/system/azzurapanel-.service.d/pasir.conf 644 && unit=ya tunnel=ya

# Panel berbicara ke GitHub, Docker Hub, dan Cloudflare lewat HTTPS, jadi daftar sertifikat harus ada.
if [ ! -s /etc/ssl/certs/ca-certificates.crt ] && [ "$perbarui" != 1 ]; then
	echo "Memasang ca-certificates"
	export DEBIAN_FRONTEND=noninteractive
	apt-get -qq -o DPkg::Lock::Timeout=300 update
	apt-get -qq -y -o DPkg::Lock::Timeout=300 -o Dpkg::Use-Pty=0 --no-install-recommends install ca-certificates
fi

salin azzurapanel /usr/local/bin/azzurapanel 755 && panel=ya
salin copot.sh /opt/azzurapanel/copot.sh 755 || true

# Aplikasi Bun dan skrip plugin berjalan sebagai pengguna biasa tanpa login. Berkas baru di foldernya selalu bisa
# ditulis panel dan pengguna itu.
getent passwd azzura-app >/dev/null || useradd --system --user-group --no-create-home --home-dir /srv/aplikasi --shell /usr/sbin/nologin azzura-app
install -d -o root -g azzura-app -m 2750 /srv/aplikasi /srv/plugin
install -d -m 755 /opt/azzurapanel/bun /opt/azzurapanel/next /opt/azzurapanel/go /opt/azzurapanel/php /opt/azzurapanel/cloudflared /opt/azzurapanel/plugin
# Simpanan bangun aplikasi Go, ditulis layanan azzura-go@ sebagai pengguna aplikasi.
install -d -o azzura-app -g azzura-app -m 755 /opt/azzurapanel/go/simpanan
# cloudflared punya pengguna sendiri, supaya hanya ia yang bisa memakai soket khusus ke panel.
getent passwd azzura-tunnel >/dev/null || useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin azzura-tunnel

# Mode desktop berjalan sebagai pengguna sendiri yang tidak punya hak apa pun selain memakai layar.
getent passwd azzura-layar >/dev/null || useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin azzura-layar

# Disiapkan sebelum panel pertama kali jalan. Kalau gagal, panelnya tetap dipasang.
hotspot_nama='' hotspot_sandi=''
if [ $hotspot = ya ]; then
	echo "Menyiapkan hotspot darurat"
	export DEBIAN_FRONTEND=noninteractive
	if { apt-get -qq -o DPkg::Lock::Timeout=300 update &&
		apt-get -qq -y -o DPkg::Lock::Timeout=300 -o Dpkg::Use-Pty=0 --no-install-recommends install hostapd wpasupplicant iw nftables; } &&
		hasil=$(/usr/local/bin/azzurapanel wifi siapkan); then
		hotspot_nama=${hasil% *} hotspot_sandi=${hasil##* }
	else
		echo "Hotspot darurat belum bisa disiapkan. Nyalakan nanti dari halaman WiFi (plugin AzzWifi Manager)."
	fi
fi

# Alamat panel ditampilkan di layar TV, di atas tulisan login.
antarmuka=$(ip -o -4 route show default 2>/dev/null | sed -n 's/.* dev \([^ ]*\).*/\1/p' | head -n 1)
if [ -n "$antarmuka" ]; then
	mkdir -p /etc/issue.d
	printf '\n  AzzuraPanel: http://\\4{%s}:8088\n\n' "$antarmuka" > /etc/issue.d/azzurapanel.issue
fi

# Memuat ulang systemd butuh lebih dari satu detik di STB, jadi hanya dikerjakan kalau ada yang berubah.
layanan="azzurapanel.socket azzurapanel.service"
# shellcheck disable=SC2086
if [ $unit = ya ] || systemctl show -P NeedDaemonReload $layanan azzurapanel-tunnel.service | grep -q yes; then
	systemctl daemon-reload
fi
# shellcheck disable=SC2086
[ "$(systemctl is-enabled $layanan 2>/dev/null | grep -cx enabled)" = 2 ] || systemctl -q enable $layanan
if [ -n "$nyala" ]; then
	# shellcheck disable=SC2086
	systemctl -q enable --now $nyala
	# Setelan RAM dari optimasi baru dipakai MariaDB setelah ia dimulai ulang.
	case $nyala in *optimasi*) db=ya ;; esac
fi
# Di pemasangan baru MariaDB belum ada, jadi hanya dimulai ulang kalau memang sedang jalan.
if [ $db = ya ] && systemctl -q is-active mariadb.service; then
	systemctl restart mariadb.service
fi
# Soketnya tidak bisa dinyalakan selama panel versi lama masih jalan.
systemctl -q is-active azzurapanel.socket || systemctl stop azzurapanel.service
if [ $panel = ya ]; then
	systemctl restart azzurapanel.service
else
	systemctl start azzurapanel.service
fi
[ $tunnel = tidak ] || systemctl try-restart azzurapanel-tunnel.service

i=0
until /usr/local/bin/azzurapanel sehat 2>/dev/null; do
	i=$((i + 1))
	[ $i -lt 100 ] || { journalctl --no-pager -n 20 -u azzurapanel.service; gagal "panel tidak menjawab"; }
	sleep 0.2
done

if [ -n "$paket" ]; then
	echo "Memasang bagian: $(printf %s "${paket#-}" | tr '-' ' ')"
	/usr/local/bin/azzurapanel modul "${paket#-}" || gagal "bagian ${paket#-} belum terpasang. Panelnya sendiri sudah jalan, jadi bagian itu bisa dinyalakan lagi dari halaman Plugin"
fi

ip=$(ip -o -4 addr show dev "${antarmuka:-lo}" | sed -n 's/.* inet \([0-9.]*\).*/\1/p' | head -n 1)
echo
if [ "$perbarui" != 1 ] && kode=$(/usr/local/bin/azzurapanel kode 2>/dev/null); then
	echo "AzzuraPanel $VERSI siap. Buka alamat ini dari HP atau PC di jaringan yang sama:"
	echo
	echo "  http://$ip:8088/#kode=$kode"
	echo
	echo "Kode di belakang tanda pagar hanya untuk membuat sandi pertama. Kalau lupa, jalankan: azzurapanel kode"
else
	echo "AzzuraPanel $VERSI jalan di http://$ip:8088"
fi
if [ -n "$hotspot_nama" ]; then
	echo
	echo "Kalau STB tidak dapat jaringan selama beberapa menit, misalnya setelah dipindah, ia memancarkan WiFi sendiri:"
	echo
	echo "  Nama WiFi  $hotspot_nama"
	echo "  Sandi      $hotspot_sandi"
	echo "  Panel      http://10.77.0.1:8088"
	echo
	echo "Catat sandinya. Untuk melihatnya lagi: azzurapanel info. Bisa diganti atau dimatikan di halaman WiFi."
fi
