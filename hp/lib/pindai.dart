// Mencari AzzuraPanel di jaringan: setiap alamat di subnet dicoba di port panel, lalu dikenali dari jawaban
// /api/v1/saya. Berkas ini hanya memakai dart:io, supaya bisa diuji tanpa HP.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

const portPanel = 8088;

/// Satu panel yang ketemu.
class Panel {
  const Panel(this.host, this.siap, [this.port = portPanel]);

  final String host;

  /// false kalau panel belum pernah disiapkan (sandi pertama belum dibuat).
  final bool siap;
  final int port;

  String get alamat => 'http://$host:$port';
}

final _polaSiap = RegExp(r'"siap"\s*:\s*(true|false)');
final _polaMasuk = RegExp(r'"masuk"\s*:\s*(true|false)');
final _polaIP = RegExp(r'^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$');
final _polaNama = RegExp(r'^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$');

List<int>? _angkaIP(String ip) {
  final m = _polaIP.firstMatch(ip);
  if (m == null) return null;
  final out = [for (var i = 1; i <= 4; i++) int.parse(m[i]!)];
  return out.any((x) => x > 255) ? null : out;
}

/// Benar kalau ip ada di rentang jaringan rumah (10.x, 172.16-31.x, 192.168.x).
bool pribadi(String ip) {
  final a = _angkaIP(ip);
  if (a == null) return false;
  return a[0] == 10 || a[0] == 172 && a[1] >= 16 && a[1] <= 31 || a[0] == 192 && a[1] == 168;
}

/// Nama subnet yang dipindai untuk alamat HP ini, misalnya 192.168.1.0/24.
String namaSubnet(String ip) {
  final a = _angkaIP(ip);
  return a == null ? ip : '${a[0]}.${a[1]}.${a[2]}.0/24';
}

/// Semua alamat yang perlu dicoba di subnet /24 milik ip, tanpa alamat HP sendiri. Alamat yang biasa dipakai
/// router (.1 dan .254) ditaruh paling depan: kalau HP tersambung ke hotspot STB, di situlah STB-nya.
List<String> daftarAlamat(String ip) {
  final a = _angkaIP(ip);
  if (a == null) return const [];
  final awal = '${a[0]}.${a[1]}.${a[2]}.';
  return [
    for (final x in [1, 254])
      if (x != a[3]) '$awal$x',
    for (var x = 2; x < 254; x++)
      if (x != a[3]) '$awal$x',
  ];
}

/// Menjawab apakah jawaban HTTP ini datang dari AzzuraPanel. Kalau bukan, hasilnya null.
bool? bacaJawaban(String jawaban) {
  if (!RegExp(r'^HTTP/1\.[01] 200\b').hasMatch(jawaban)) return null;
  final batas = jawaban.indexOf('\r\n\r\n');
  if (batas < 0) return null;
  final isi = jawaban.substring(batas + 4);
  final siap = _polaSiap.firstMatch(isi);
  if (siap == null || !_polaMasuk.hasMatch(isi)) return null;
  return siap[1] == 'true';
}

/// Mencoba satu alamat. Hasilnya null kalau di sana tidak ada panel.
Future<Panel?> periksa(
  String host, {
  int port = portPanel,
  Duration sambung = const Duration(milliseconds: 700),
  Duration baca = const Duration(milliseconds: 2500),
}) async {
  Socket? s;
  try {
    s = await Socket.connect(host, port, timeout: sambung);
    s.write('GET /api/v1/saya HTTP/1.1\r\nHost: $host:$port\r\nAccept: application/json\r\nConnection: close\r\n\r\n');
    final isi = BytesBuilder(copy: false);
    await for (final b in s.timeout(baca)) {
      isi.add(b);
      if (isi.length >= 8192) break;
    }
    final siap = bacaJawaban(utf8.decode(isi.takeBytes(), allowMalformed: true));
    return siap == null ? null : Panel(host, siap, port);
  } catch (_) {
    return null;
  } finally {
    s?.destroy();
  }
}

/// Mencoba semua alamat, beberapa sekaligus. [ketemu] dipanggil untuk setiap panel, [kemajuan] setiap satu
/// alamat selesai. Kalau [batal] menjawab true, sisa alamat tidak dicoba dan hasilnya tidak dilaporkan.
Future<void> pindai(
  List<String> alamat, {
  required void Function(Panel) ketemu,
  void Function(int selesai)? kemajuan,
  bool Function()? batal,
  int serentak = 64,
  int port = portPanel,
}) async {
  var berikut = 0, selesai = 0;
  bool berhenti() => batal?.call() ?? false;
  Future<void> pekerja() async {
    while (berikut < alamat.length && !berhenti()) {
      final p = await periksa(alamat[berikut++], port: port);
      if (berhenti()) return;
      if (p != null) ketemu(p);
      kemajuan?.call(++selesai);
    }
  }

  await Future.wait([for (var i = 0; i < min(serentak, alamat.length); i++) pekerja()]);
}

/// Merapikan alamat yang diketik orang: boleh dengan http://, port, atau garis miring. Hasilnya null kalau salah.
String? rapikanHost(String ketikan) {
  var s = ketikan.trim().toLowerCase();
  s = s.replaceFirst(RegExp(r'^https?://'), '');
  final garis = s.indexOf('/');
  if (garis >= 0) s = s.substring(0, garis);
  final titikDua = s.lastIndexOf(':');
  if (titikDua >= 0) s = s.substring(0, titikDua);
  if (_angkaIP(s) != null) return s;
  // Yang seluruhnya angka dan titik tetapi bukan IP yang benar tidak dianggap nama.
  if (RegExp(r'^[0-9.]+$').hasMatch(s) || !_polaNama.hasMatch(s)) return null;
  return s;
}
