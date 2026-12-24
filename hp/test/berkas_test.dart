import 'package:azzurapanel/berkas.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  const panel = 'http://192.0.2.10:8088';

  test('alamat unduhan panel dikenali beserta nama berkasnya', () {
    expect(namaUnduhan(panel, '$panel/api/v1/fm/unduh?jalur=aplikasi%2Fkasir%2Flaporan%20mei.csv'), 'laporan mei.csv');
    expect(namaUnduhan(panel, '$panel/api/v1/cadangan/blog-2026.sql.gz/unduh'), 'blog-2026.sql.gz');
    expect(namaUnduhan(panel, '$panel/api/v1/fm/unduh?jalur=plugin%2Fx%2Fa%3Ab.txt'), 'a_b.txt');
    expect(namaUnduhan(panel, '$panel/api/v1/fm/unduh?jalur=aplikasi%2F..'), 'unduhan');
  });

  test('alamat lain tidak dianggap unduhan', () {
    for (final x in [
      '$panel/#/fm',
      '$panel/api/v1/saya',
      'http://192.0.2.10:3000/api/v1/fm/unduh?jalur=a',
      'http://203.0.113.5:8088/api/v1/fm/unduh?jalur=a',
      'blob:$panel/123',
      'bukan alamat',
    ]) {
      expect(namaUnduhan(panel, x), isNull, reason: x);
    }
  });

  test('saringan jenis hanya dipakai kalau semuanya jenis MIME', () {
    expect(jenisBerkas(['image/png,image/jpeg', 'image/webp']), ['image/png', 'image/jpeg', 'image/webp']);
    expect(jenisBerkas(['.zip', '.tgz']), isEmpty);
    expect(jenisBerkas(['image/*', '.zip']), isEmpty);
    expect(jenisBerkas(['']), isEmpty);
  });
}
