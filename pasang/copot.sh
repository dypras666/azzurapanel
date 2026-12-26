#!/bin/sh
# Mencopot AzzuraPanel. Jalankan sebagai root: sh /opt/azzurapanel/copot.sh
#
# Yang dibuang: panel, layanannya, Bun, PHP, mesin Next.js, alat bangun Go, cloudflared, dan skrip plugin. Aturan firewall dan setelan optimasi ikut dilepas.
# Yang dibiarkan: data panel, kode aplikasi, data plugin, container, serta MariaDB dan isinya.
#
#   AZZURA_HAPUS_DATA=1 sh /opt/azzurapanel/copot.sh
#
# ikut menghapus data panel (/var/lib/azzurapanel), kode aplikasi (/srv/aplikasi), data plugin (/srv/plugin), dan
# container milik plugin. Database MariaDB dan paket Debian tidak pernah dihapus skrip ini.
set -eu
gagal() { echo "GAGAL: $1" >&2; exit 1; }
[ "$(id -u)" = 0 ] || gagal "jalankan sebagai root"
hapus=${AZZURA_HAPUS_DATA:-0}

echo "Menghentikan AzzuraPanel"
# Aplikasi, pemasangan, dan plugin yang sedang jalan.
for u in $(systemctl list-units --all --plain --no-legend 'azzura-app@*' 'azzura-siap@*' 'azzura-go@*' 'azzura-perintah@*' 'azzura-bun@*' 'azzura-plugin@*' 'azzuramodul@*' 'azzuraterminal@*' 'azzurapenyimpanan@*' 'azzurapenyimpanan-atur@*' 2>/dev/null | sed -n 's/^\([^ ]*\.service\).*/\1/p'); do
	systemctl -q disable --now "$u" 2>/dev/null || systemctl -q stop "$u" 2>/dev/null || true
done
# Menghentikan firewall melepas aturannya, menghentikan optimasi mengembalikan setelan kernel yang semula.
for u in azzuraterminal.socket azzuradesktop.service azzurawifi.service azzurakeamanan.timer azzurakeamanan.service azzuraperbarui.service azzurapanel-tunnel.service azzurapanel-tunnel-cepat.service \
	azzurapanel.service azzurapanel.socket azzurafirewall.service azzuraoptimasi.service; do
	systemctl -q disable --now $u 2>/dev/null || true
done

if [ "$hapus" = 1 ] && command -v podman >/dev/null 2>&1; then
	for c in $(podman ps -a --format '{{.Names}}' 2>/dev/null | grep -E '^plugin-[a-z][a-z0-9-]*$' || true); do
		echo "Menghapus container $c"
		podman rm -f "$c" >/dev/null 2>&1 || true
	done
fi

# Semua jalur ditulis lengkap, supaya tidak ada perintah hapus yang bergantung pada isi variabel.
cd /etc/systemd/system
rm -f azzurapanel.socket azzurapanel.service azzura-app@.service azzura-siap@.service azzura-go@.service azzura-perintah@.service azzura-bun@.service azzura-plugin@.service \
	azzuramodul@.service azzuraoptimasi.service azzuraperbarui.service azzurafirewall.service azzurakeamanan.service \
	azzurakeamanan.timer azzuradesktop.service azzurawifi.service azzurawifi-pindai.service azzuraterminal.socket azzuraterminal@.service azzurapenyimpanan@.service azzurapenyimpanan-atur@.service \
	azzurapanel-tunnel.service azzurapanel-tunnel-cepat.service
rm -rf /etc/systemd/system/azzura-.service.d /etc/systemd/system/azzurapanel-.service.d
rm -f /etc/systemd/system/podman.service.d/azzurapanel.conf
rmdir /etc/systemd/system/podman.service.d 2>/dev/null || true
# Tautan aplikasi yang ikut menyala saat STB menyala.
rm -f /etc/systemd/system/multi-user.target.wants/azzura-app@*.service
# Tautan lokasi penyimpanan. Disk dan NAS yang sedang terpasang dibiarkan, beserta isinya.
rm -f /etc/systemd/system/multi-user.target.wants/azzurapenyimpanan@*.service /etc/systemd/system/dev-disk-by*.device.wants/azzurapenyimpanan@*.service
rmdir /etc/systemd/system/dev-disk-by*.device.wants 2>/dev/null || true
rm -f /etc/issue.d/azzurapanel.issue /usr/local/bin/azzurapanel /usr/local/bin/azzurapanel.lama
cd /
rm -rf /opt/azzurapanel /run/azzurapanel
systemctl daemon-reload
systemctl reset-failed 'azzura*' 2>/dev/null || true

if [ "$hapus" = 1 ]; then
	echo "Menghapus data panel, kode aplikasi, dan data plugin"
	rm -rf /var/lib/azzurapanel /srv/aplikasi /srv/plugin
	for p in azzura-app azzura-tunnel azzura-layar; do
		if getent passwd $p >/dev/null; then userdel $p 2>/dev/null || true; fi
	done
fi

echo
echo "AzzuraPanel sudah dicopot."
if [ -n "$(ls -A /srv/penyimpanan 2>/dev/null)" ]; then
	echo "Disk USB dan NAS di /srv/penyimpanan tidak dihapus isinya, tetapi tidak lagi dipasang sendiri saat server menyala."
fi
if [ "$hapus" != 1 ]; then
	echo "Yang masih ada: data panel di /var/lib/azzurapanel, kode aplikasi di /srv/aplikasi, dan data plugin di /srv/plugin."
	echo "Memasang AzzuraPanel lagi akan memakai data itu kembali."
fi
[ ! -e /etc/mysql/mariadb.conf.d/90-azzurapanel.cnf ] || echo "MariaDB dan isinya tidak disentuh. Setelan hematnya ada di /etc/mysql/mariadb.conf.d/90-azzurapanel.cnf."
[ ! -e /etc/mysql/mariadb.conf.d/91-azzurapanel-replikasi.cnf ] || echo "Replikasi MariaDB masih terbuka. Setelannya ada di /etc/mysql/mariadb.conf.d/91-azzurapanel-replikasi.cnf."
if command -v podman >/dev/null 2>&1 && [ -n "$(podman ps -a -q 2>/dev/null)" ]; then
	echo "Container yang ada tetap berjalan. Daftarnya: podman ps -a"
fi
