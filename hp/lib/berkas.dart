// Mengunggah dan mengunduh berkas lewat halaman panel di Android. Di iOS WebView sudah bisa memilih berkas sendiri.
import 'package:flutter/services.dart';

const _kanal = MethodChannel('azzurapanel/berkas');

/// Nama berkas kalau [tujuan] adalah alamat unduhan milik panel di [panel], atau null kalau bukan.
///
/// Panel punya dua bentuk alamat unduhan: `/api/v1/fm/unduh?jalur=folder/nama` dan `/api/v1/cadangan/nama/unduh`.
String? namaUnduhan(String panel, String tujuan) {
  final p = Uri.tryParse(panel), t = Uri.tryParse(tujuan);
  if (p == null || t == null || !t.isScheme('http') && !t.isScheme('https')) return null;
  if (t.origin != p.origin) return null;
  final List<String> ruas;
  final String? jalur;
  try {
    ruas = t.pathSegments;
    jalur = t.queryParameters['jalur'];
  } on FormatException {
    return null;
  }
  if (ruas.length < 4 || ruas.first != 'api' || ruas.last != 'unduh') return null;
  final nama = (jalur ?? ruas[ruas.length - 2]).split('/').last.replaceAll(RegExp(r'[\x00-\x1f\\/:*?"<>|]'), '_');
  return nama.isEmpty || nama == '.' || nama == '..' ? 'unduhan' : nama;
}

/// Jenis berkas untuk pemilih Android dari isi `accept` di halaman. Kosong berarti semua berkas boleh dipilih.
///
/// Akhiran seperti `.sql` atau `.tgz` tidak punya jenis yang pasti di Android, jadi pemilihnya dibuka tanpa saringan.
List<String> jenisBerkas(List<String> accept) {
  final l = [for (final x in accept) ...x.split(',')].map((x) => x.trim()).where((x) => x.isNotEmpty).toList();
  return l.every((x) => x.contains('/')) ? l : const [];
}

/// Membuka pemilih berkas dan mengembalikan alamat `content://` yang dipilih.
Future<List<String>> pilihBerkas({required List<String> accept, required bool banyak}) async =>
    await _kanal.invokeListMethod<String>('pilih', {'jenis': jenisBerkas(accept), 'banyak': banyak}) ?? const [];

/// Mengunduh [alamat] ke HP. Jawabannya false kalau pengguna batal memilih tempat simpan.
Future<bool> unduhBerkas(String alamat, String nama) async =>
    await _kanal.invokeMethod<bool>('unduh', {'alamat': alamat, 'nama': nama}) ?? false;
