// Panel demo di situs: panel yang sama dengan data contoh, berjalan sepenuhnya di WebView tanpa server.
const _situs = 'https://dypras666.github.io/azzurapanel/';

/// Alamat panel demo. Bahasanya mengikuti bahasa HP, dengan aturan yang sama seperti di situs.
String alamatDemo(String bahasa) {
  final id = const {'id', 'in', 'ms', 'jv', 'su'}.contains(bahasa);
  return '${_situs}demo/?bahasa=${id ? 'id' : 'en'}';
}

/// Yang dilakukan aplikasi saat halaman demo menuju alamat lain.
enum ArahDemo {
  lanjut, // masih di dalam demo
  pulang, // tautan kembali ke situs: kembali ke layar utama
  luar, // dibuka di peramban
  tolak, // unduhan dan pratinjau dari memori halaman, tidak bisa dibuka di WebView
}

ArahDemo arahDemo(String tujuan) {
  final t = Uri.tryParse(tujuan);
  if (t == null) return ArahDemo.tolak;
  if (t.scheme == 'about') return ArahDemo.lanjut;
  if (!t.isScheme('https') && !t.isScheme('http')) return ArahDemo.tolak;
  final situs = Uri.parse(_situs);
  if (t.origin != situs.origin || !t.path.startsWith(situs.path)) return ArahDemo.luar;
  return t.path.startsWith('${situs.path}demo/') ? ArahDemo.lanjut : ArahDemo.pulang;
}
