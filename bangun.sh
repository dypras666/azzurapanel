#!/usr/bin/env bash
# Membuat berkas rilis AzzuraPanel di folder dist/. Dipakai di Linux dan di Git Bash (Windows).
#
#   ./bangun.sh                             arm64 saja
#   ARSITEKTUR="arm64 amd64" ./bangun.sh    beberapa arsitektur sekaligus
#   TAG=v1.0.0 ./bangun.sh                  gagal kalau tag tidak sama dengan versi di panel/inti.go
#   LEWATI_UJI=1 ./bangun.sh                tanpa gofmt, go vet, dan go test
#
# Isi dist/ setelah selesai:
#   azzurapanel-linux-<arsitektur>.tar.gz   satu folder azzurapanel/: program, isi folder pasang/, dan LICENSE
#   pasang.sh                               pemasang satu baris, sama dengan yang ada di akar repo
#   SHA256SUMS                              sha256 arsip dan pasang.sh, dalam format sha256sum
#   versi.txt                               nomor versi saja
#
# Arsip dibuat supaya isinya sama setiap kali dibangun dari sumber dan versi Go yang sama: urutan berkas tetap,
# waktu berkas diambil dari SOURCE_DATE_EPOCH, pemiliknya 0:0, dan izin berkas ditulis langsung (755 untuk
# program dan skrip, 644 untuk yang lain), karena izin berkas di Windows tidak bisa dipercaya.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "${BASH_SOURCE[0]}")" || exit 1

gagal() {
	printf 'GAGAL: %s\n' "$*" >&2
	exit 1
}

langkah() { printf '\n== %s\n' "$*"; }

# Program dan skrip mendapat izin 755. Skrip dikenali dari namanya atau dari dua huruf pertamanya (#!).
bisa_jalan() {
	local awal
	case "$1" in
		*/azzurapanel/azzurapanel | *.sh) return 0 ;;
	esac
	awal=$(od -An -tx1 -N2 "$1" | tr -d ' \n')
	[ "$awal" = 2321 ]
}

# ada_cr benar kalau sebuah berkas teks memuat akhir baris Windows (CRLF). Berkas biner tidak diperiksa.
# Dihitung dengan tr, karena grep di Git Bash membuang CR sebelum mencocokkan.
ada_cr() {
	[ "$(tr -dc '\000' <"$1" | wc -c)" -eq 0 ] && [ "$(tr -dc '\r' <"$1" | wc -c)" -gt 0 ]
}

# ---- yang dibutuhkan ----

for alat in go gofmt tar gzip sha256sum find sort od; do
	command -v "$alat" >/dev/null 2>&1 || gagal "perintah $alat tidak ditemukan"
done
versi_tar=$(tar --version 2>/dev/null || true)
case "$versi_tar" in
	*'GNU tar'*) ;;
	*) gagal "butuh GNU tar. Di Windows jalankan dari Git Bash" ;;
esac
for berkas in go.mod tanam.go panel/inti.go LICENSE pasang.sh pasang/pasang.sh; do
	[ -f "$berkas" ] || gagal "berkas $berkas tidak ada. Jalankan dari salinan repo yang lengkap"
done

# ---- versi dan pilihan ----

VERSI=$(sed -n 's/^const Versi = "\([^"]*\)".*$/\1/p' panel/inti.go)
[[ $VERSI =~ ^[0-9]+(\.[0-9]+){1,3}$ ]] || gagal 'nomor versi tidak terbaca dari baris const Versi = "..." di panel/inti.go'
if [ -n "${TAG:-}" ] && [ "$TAG" != "v$VERSI" ]; then
	gagal "tag $TAG tidak sama dengan versi di panel/inti.go (v$VERSI). Samakan dulu, baru buat tagnya"
fi

read -r -a diminta <<<"${ARSITEKTUR:-arm64}"
DAFTAR=()
for a in "${diminta[@]}"; do
	case "$a" in
		arm64 | amd64) ;;
		*) gagal "arsitektur $a tidak dikenal. Pilihannya: arm64 dan amd64" ;;
	esac
	case " ${DAFTAR[*]:-} " in
		*" $a "*) ;;
		*) DAFTAR+=("$a") ;;
	esac
done
[ "${#DAFTAR[@]}" -gt 0 ] || gagal "ARSITEKTUR kosong. Contoh: ARSITEKTUR=\"arm64 amd64\""

# Waktu semua berkas di dalam arsip. Bawaannya 1 Januari 2026 00:00 UTC.
SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-1767225600}
[[ $SOURCE_DATE_EPOCH =~ ^[0-9]+$ ]] || gagal "SOURCE_DATE_EPOCH harus berupa angka detik"

# Go yang lebih lama dari permintaan go.mod memberi pesan kesalahan yang membingungkan, jadi diperiksa di sini.
butuh_go=$(sed -n 's/^go \([0-9][0-9.]*\)[[:space:]]*$/\1/p' go.mod)
punya_go=$(go env GOVERSION 2>/dev/null || true)
punya_go=${punya_go#go}
if [[ $butuh_go =~ ^([0-9]+)\.([0-9]+) ]]; then
	b1=${BASH_REMATCH[1]} b2=${BASH_REMATCH[2]}
	if [[ $punya_go =~ ^([0-9]+)\.([0-9]+)(\.[0-9]+)?$ ]]; then
		if ((BASH_REMATCH[1] < b1 || (BASH_REMATCH[1] == b1 && BASH_REMATCH[2] < b2))); then
			gagal "Go $punya_go terlalu lama, go.mod meminta Go $butuh_go atau yang lebih baru"
		fi
	fi
fi

langkah "AzzuraPanel $VERSI untuk linux: ${DAFTAR[*]} (Go ${punya_go:-tidak dikenal})"

# Hasil lama dibuang lebih dulu, dan bangun yang gagal di tengah jalan tidak meninggalkan apa pun di dist/,
# supaya tidak ada berkas rilis yang basi atau setengah jadi.
KERJA=dist/.kerja
rm -rf dist
selesai() {
	local kode=$?
	rm -rf -- "$KERJA"
	if [ "$kode" -ne 0 ]; then
		rm -rf dist
	fi
}
trap selesai EXIT

# ---- uji ----

bash -n pasang.sh
for skrip in pasang/*.sh; do
	bash -n "$skrip"
done

if [ "${LEWATI_UJI:-}" = 1 ]; then
	langkah "gofmt, go vet, dan go test dilewati karena LEWATI_UJI=1"
else
	langkah "gofmt -l ."
	tak_rapi=$(gofmt -l .)
	if [ -n "$tak_rapi" ]; then
		printf '%s\n' "$tak_rapi" >&2
		gagal "berkas di atas belum dirapikan. Jalankan: gofmt -w ."
	fi
	langkah "go vet ./..."
	go vet ./...
	langkah "go test ./..."
	go test ./...
fi

# ---- isi folder pasang/ ----

mkdir -p "$KERJA"

lain=$(find pasang -mindepth 1 ! -type f ! -type d)
[ -z "$lain" ] || gagal "di folder pasang/ hanya boleh ada berkas dan folder biasa. Yang bukan: $lain"

# Skrip dan unit systemd yang berakhiran baris Windows (CRLF) tidak jalan di Linux.
crlf() { gagal "$1 memakai akhir baris Windows (CRLF). Ubah ke LF, misalnya dengan: git config core.autocrlf input, lalu ambil ulang berkasnya"; }
if ada_cr pasang.sh; then crlf pasang.sh; fi

find pasang -type f | sort >"$KERJA/sumber"
: >"$KERJA/isi"
while IFS= read -r f; do
	nama=${f#pasang/}
	case "$nama" in
		.* | */.* | *~) continue ;; # berkas tersembunyi dan cadangan editor
		azzurapanel | LICENSE)
			printf 'Catatan: %s dilewati. Arsip memakai hasil bangun dan LICENSE dari akar repo.\n' "$f"
			continue
			;;
		*[!A-Za-z0-9@._/-]*) gagal "nama berkas $f memuat huruf yang tidak boleh ada di arsip" ;;
	esac
	if ada_cr "$f"; then crlf "$f"; fi
	printf '%s\n' "$nama" >>"$KERJA/isi"
done <"$KERJA/sumber"

# ---- bangun dan kemas ----

TAR_TETAP=(--format=ustar --owner=0 --group=0 --numeric-owner "--mtime=@$SOURCE_DATE_EPOCH" --no-recursion)

for a in "${DAFTAR[@]}"; do
	langkah "Membangun linux/$a"
	akar="$KERJA/$a/azzurapanel"
	mkdir -p "$akar"
	while IFS= read -r nama; do
		mkdir -p "$(dirname "$akar/$nama")"
		cp "pasang/$nama" "$akar/$nama"
	done <"$KERJA/isi"
	cp LICENSE "$akar/LICENSE"
	# GOARM64 dan GOAMD64 dikunci ke tingkat paling dasar, supaya program jalan di prosesor lama seperti Cortex-A53.
	GOOS=linux GOARCH="$a" CGO_ENABLED=0 GOARM64=v8.0 GOAMD64=v1 \
		go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$akar/azzurapanel" ./panel

	# Dua daftar, karena tar hanya menerima satu izin untuk sekali jalan: folder, program, dan skrip dulu, lalu sisanya.
	(cd "$KERJA/$a" && find azzurapanel -type d | sort) >"$KERJA/$a.755"
	(cd "$KERJA/$a" && find azzurapanel -type f | sort) >"$KERJA/$a.berkas"
	: >"$KERJA/$a.644"
	while IFS= read -r f; do
		if bisa_jalan "$KERJA/$a/$f"; then
			printf '%s\n' "$f" >>"$KERJA/$a.755"
		else
			printf '%s\n' "$f" >>"$KERJA/$a.644"
		fi
	done <"$KERJA/$a.berkas"
	(
		cd "$KERJA/$a" || exit 1
		tar -cf "../$a.tar" "${TAR_TETAP[@]}" --mode=0755 -T "../$a.755"
		tar -rf "../$a.tar" "${TAR_TETAP[@]}" --mode=0644 -T "../$a.644"
	)
	gzip -9 -n <"$KERJA/$a.tar" >"dist/azzurapanel-linux-$a.tar.gz"
	TZ=UTC0 tar -tvzf "dist/azzurapanel-linux-$a.tar.gz" --numeric-owner
done

# ---- berkas pendamping ----

cp pasang.sh dist/pasang.sh
printf '%s\n' "$VERSI" >dist/versi.txt
for f in dist/azzurapanel-linux-*.tar.gz dist/pasang.sh; do
	jumlah=$(sha256sum <"$f")
	jumlah=${jumlah%% *}
	[[ $jumlah =~ ^[0-9a-f]{64}$ ]] || gagal "sha256 $f tidak terbaca"
	printf '%s  %s\n' "$jumlah" "${f#dist/}"
done >dist/SHA256SUMS

rm -rf -- "$KERJA"
langkah "Selesai. Isi dist/ untuk AzzuraPanel $VERSI, ukuran dalam byte lalu sha256:"
wc -c dist/*
cat dist/SHA256SUMS
