#!/bin/sh
# Sekali jalan setelah Armbian menyala pertama kali di STB: nama, jam, alamat tetap, dan masuk hanya dengan kunci SSH.
# Pakai: sh siapkan-stb.sh NAMA ALAMAT_MAC
set -eu
nama=$1 mac=$2
gagal() { echo "GAGAL: $1" >&2; exit 1; }
[ "$(id -u)" = 0 ] || gagal "jalankan sebagai root"
echo "$nama" | grep -Eq '^[a-z][a-z0-9-]{0,30}$' || gagal "nama tidak sah"
echo "$mac" | grep -Eiq '^([0-9a-f]{2}:){5}[0-9a-f]{2}$' || gagal "alamat MAC tidak sah"
# Tanpa kunci ini, mematikan sandi akan mengunci semua orang di luar.
grep -q '^ssh-' /root/.ssh/authorized_keys || gagal "kunci SSH belum terpasang"

# Skrip nyala pertama Armbian mengganti kunci host dan alamat MAC, jadi ditunggu sampai selesai.
sedang() {
	case "$(systemctl show -p ActiveState -p SubState --value "$1" | tr '\n' ' ')" in activating* | "active running "*) return 0 ;; esac
	return 1
}
i=0
while sedang armbian-firstrun.service || sedang armbian-resize-filesystem.service; do
	i=$((i + 1))
	[ $i -lt 120 ] || gagal "persiapan pertama Armbian belum selesai setelah 4 menit"
	sleep 2
done

hostnamectl set-hostname "$nama"
sed -i -E "s/^(127\.0\.1\.1[[:space:]]+).*/\1$nama/; s/^(::1[[:space:]]+localhost[[:space:]]+)[^[:space:]]+/\1$nama/" /etc/hosts
timedatectl set-timezone Asia/Jakarta

# Masuk hanya dengan kunci. Sandi root bawaan Armbian dibuang.
cat > /etc/ssh/sshd_config.d/10-azzurapanel.conf <<'E'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
E
sshd -t
systemctl reload ssh
usermod -p '*' root

# Layar TV: tanpa login otomatis dan tanpa pertanyaan pertama kali.
rm -f /root/.not_logged_in_yet /etc/systemd/system/getty@.service.d/override.conf /etc/systemd/system/serial-getty@.service.d/override.conf
systemctl daemon-reload
systemctl stop armbian-firstrun-gui.service 2>/dev/null || true
printf '%s \\l\n' "$nama" > /etc/issue

# Repositori uji Armbian dimatikan: pembaruan kernelnya harian dan bisa membuat STB gagal menyala.
# Pembaruan keamanan Debian tetap jalan.
for f in /etc/apt/sources.list.d/armbian.sources /etc/apt/sources.list.d/armbian-config.sources; do
	[ -f "$f" ] && ! grep -q '^Enabled:' "$f" && sed -i '1i Enabled: no' "$f"
done

# Alamat MAC asli STB, supaya router selalu memberi IP yang sama. Dipasang lewat berkas .link, karena setelan
# netplan bawaan Armbian untuk semua kabel jaringan terbaca lebih dulu daripada setelan khusus eth0.
jalur=$(udevadm info -q property -p /sys/class/net/eth0 | sed -n 's/^ID_PATH=//p')
[ -n "$jalur" ] || gagal "kartu jaringan eth0 tidak ketemu"
cat > /etc/systemd/network/10-azzura-eth0.link <<E
[Match]
Path=$jalur

[Link]
NamePolicy=keep kernel
MACAddress=$mac
E
rm -f /etc/netplan/20-eth-fixed-mac.yaml # MAC acak dari skrip nyala pertama Armbian
cat > /etc/netplan/20-azzura.yaml <<'E'
network:
  version: 2
  ethernets:
    all-eth-interfaces:
      dhcp-identifier: mac
E
chmod 600 /etc/netplan/20-azzura.yaml
netplan generate
sync
echo "selesai, STB perlu dinyalakan ulang supaya alamatnya berlaku"
