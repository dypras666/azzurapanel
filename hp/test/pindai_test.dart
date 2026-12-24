import 'dart:io';

import 'package:azzurapanel/pindai.dart';
import 'package:flutter_test/flutter_test.dart';

/// Server tiruan di 127.0.0.1 yang menjawab setiap permintaan dengan [isi].
Future<HttpServer> _server(String isi, {int status = 200}) async {
  final s = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
  s.listen((r) {
    r.response
      ..statusCode = status
      ..headers.contentType = ContentType.json
      ..write(isi);
    r.response.close();
  });
  return s;
}

void main() {
  test('daftarAlamat memuat seluruh /24 tanpa alamat sendiri, router lebih dulu', () {
    final l = daftarAlamat('192.0.2.37');
    expect(l.length, 253);
    expect(l.take(3), ['192.0.2.1', '192.0.2.254', '192.0.2.2']);
    expect(l.contains('192.0.2.37'), isFalse);
    expect(l.contains('192.0.2.0'), isFalse);
    expect(l.contains('192.0.2.255'), isFalse);
    expect(l.toSet().length, l.length);
    expect(daftarAlamat('192.0.2.1').first, '192.0.2.254');
    expect(daftarAlamat('bukan-ip'), isEmpty);
    expect(daftarAlamat('192.0.2.300'), isEmpty);
  });

  test('pribadi hanya menerima rentang jaringan rumah', () {
    for (final ip in ['10.0.0.5', '172.16.0.1', '172.31.255.254', '192.168.43.1']) {
      expect(pribadi(ip), isTrue, reason: ip);
    }
    for (final ip in ['172.15.0.1', '172.32.0.1', '192.0.2.1', '203.0.113.9', '100.64.0.1', '127.0.0.1', 'azzura']) {
      expect(pribadi(ip), isFalse, reason: ip);
    }
    expect(namaSubnet('192.168.43.17'), '192.168.43.0/24');
  });

  test('bacaJawaban mengenali panel dari isi /api/v1/saya', () {
    const kepala = 'HTTP/1.1 200 OK\r\nContent-Type: application/json; charset=utf-8\r\n\r\n';
    expect(bacaJawaban('$kepala{"masuk":false,"siap":true}\n'), isTrue);
    expect(bacaJawaban('$kepala{"masuk": false, "siap": false}'), isFalse);
    expect(bacaJawaban('$kepala{"siap":true}'), isNull);
    expect(bacaJawaban('$kepala<html>router</html>'), isNull);
    expect(bacaJawaban('HTTP/1.1 401 Unauthorized\r\n\r\n{"masuk":false,"siap":true}'), isNull);
    expect(bacaJawaban('HTTP/1.1 200 OK\r\n"siap":true,"masuk":false'), isNull);
    expect(bacaJawaban('SSH-2.0-OpenSSH'), isNull);
    expect(bacaJawaban(''), isNull);
  });

  test('rapikanHost menerima alamat yang diketik dengan berbagai bentuk', () {
    expect(rapikanHost(' 192.168.1.10 '), '192.168.1.10');
    expect(rapikanHost('http://192.168.1.10:8088/#/ringkasan'), '192.168.1.10');
    expect(rapikanHost('HTTPS://Azzura.local:8443/'), 'azzura.local');
    expect(rapikanHost('azzura'), 'azzura');
    expect(rapikanHost('192.168.1.300'), isNull);
    expect(rapikanHost('192.168.1'), isNull);
    expect(rapikanHost('alamat salah'), isNull);
    expect(rapikanHost(''), isNull);
  });

  test('periksa menemukan panel dan menolak layanan lain', () async {
    final panel = await _server('{"masuk":false,"siap":false}\n');
    final lain = await _server('{"status":"ok"}');
    final galat = await _server('{"masuk":false,"siap":true}', status: 421);
    addTearDown(() => Future.wait([panel.close(force: true), lain.close(force: true), galat.close(force: true)]));

    final p = await periksa('127.0.0.1', port: panel.port);
    expect(p, isNotNull);
    expect(p!.siap, isFalse);
    expect(p.alamat, 'http://127.0.0.1:${panel.port}');
    expect(await periksa('127.0.0.1', port: lain.port), isNull);
    expect(await periksa('127.0.0.1', port: galat.port), isNull);

    final tutup = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final portTutup = tutup.port;
    await tutup.close();
    expect(await periksa('127.0.0.1', port: portTutup), isNull);
  });

  test('periksa tidak menunggu selamanya pada layanan yang diam', () async {
    final diam = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    final terbuka = <Socket>[];
    diam.listen(terbuka.add);
    addTearDown(() async {
      for (final s in terbuka) {
        s.destroy();
      }
      await diam.close();
    });
    final mulai = DateTime.now();
    expect(await periksa('127.0.0.1', port: diam.port, baca: const Duration(milliseconds: 300)), isNull);
    expect(DateTime.now().difference(mulai), lessThan(const Duration(seconds: 2)));
  });

  test('pindai melaporkan panel, kemajuan, dan berhenti saat dibatalkan', () async {
    final panel = await _server('{"masuk":false,"siap":true}');
    addTearDown(() => panel.close(force: true));
    final alamat = ['127.0.0.1', '127.0.0.2', '127.0.0.3'];

    final ketemu = <Panel>[];
    var selesai = 0;
    await pindai(alamat, port: panel.port, serentak: 2, ketemu: ketemu.add, kemajuan: (n) => selesai = n);
    expect(selesai, 3);
    expect(ketemu.map((p) => p.host), contains('127.0.0.1'));

    ketemu.clear();
    selesai = 0;
    await pindai(alamat, port: panel.port, batal: () => true, ketemu: ketemu.add, kemajuan: (n) => selesai = n);
    expect(ketemu, isEmpty);
    expect(selesai, 0);
  });
}
