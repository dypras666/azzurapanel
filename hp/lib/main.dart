import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'buka.dart';
import 'demo.dart';
import 'jaringan.dart';
import 'pindai.dart';
import 'tautan.dart';
import 'tema.dart';

const _kunciTerakhir = 'terakhir';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  // Gambar latar mengisi layar sampai ke balik bilah status dan bilah bawah, seperti di panel.
  SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  runApp(const Aplikasi());
}

class Aplikasi extends StatelessWidget {
  const Aplikasi({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'AzzuraPanel',
      debugShowCheckedModeBanner: false,
      theme: tema(Brightness.light),
      darkTheme: tema(Brightness.dark),
      home: const LayarCari(),
    );
  }
}

/// Layar utama: mencari STB di jaringan dan menampilkan yang ketemu.
class LayarCari extends StatefulWidget {
  const LayarCari({super.key});

  @override
  State<LayarCari> createState() => _LayarCariState();
}

class _LayarCariState extends State<LayarCari> {
  final _temuan = <Panel>[];
  int _putaran = 0; // naik setiap pencarian baru, supaya hasil pencarian lama diabaikan
  bool _mencari = false, _adaJaringan = true;
  int _selesai = 0, _jumlah = 0;
  String _subnet = '';
  String? _terakhir;

  @override
  void initState() {
    super.initState();
    _mulai();
  }

  @override
  void dispose() {
    _putaran++;
    super.dispose();
  }

  Future<void> _mulai() async {
    final ini = ++_putaran;
    setState(() {
      _temuan.clear();
      _mencari = true;
      _adaJaringan = true;
      _selesai = _jumlah = 0;
    });
    final simpanan = await SharedPreferences.getInstance();
    final terakhir = simpanan.getString(_kunciTerakhir);
    if (ini != _putaran) return; // jangan mengikat Wi-Fi lagi setelah demo dibuka
    final sendiri = await alamatSendiri();
    if (ini != _putaran) return;
    final alamat = <String>{
      // Panel yang terakhir dibuka dicoba paling dulu, karena bisa saja ada di luar subnet yang dipindai.
      if (terakhir != null && sendiri.isNotEmpty) terakhir,
      for (final ip in sendiri) ...daftarAlamat(ip),
    }.toList();
    setState(() {
      _terakhir = terakhir;
      _adaJaringan = sendiri.isNotEmpty;
      _subnet = sendiri.map(namaSubnet).toSet().join(', ');
      _jumlah = alamat.length;
    });
    await pindai(
      alamat,
      batal: () => ini != _putaran,
      ketemu: (p) => setState(() => _temuan.add(p)),
      kemajuan: (n) => setState(() => _selesai = n),
    );
    if (ini == _putaran) setState(() => _mencari = false);
  }

  Future<void> _buka(Panel p) async {
    (await SharedPreferences.getInstance()).setString(_kunciTerakhir, p.host);
    if (!mounted) return;
    setState(() => _terakhir = p.host);
    Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => LayarPanel(alamat: p.alamat)));
  }

  // Demo butuh internet, jadi pencarian dihentikan dan ikatan ke Wi-Fi dilepas: Wi-Fi itu bisa saja hotspot STB
  // yang tidak punya internet. Pencarian berikutnya memasang ikatannya lagi.
  Future<void> _bukaDemo() async {
    _putaran++;
    await lepasJaringan();
    if (!mounted) return;
    final alamat = alamatDemo(View.of(context).platformDispatcher.locale.languageCode);
    await Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => LayarPanel(alamat: alamat, demo: true)));
    if (mounted) _mulai();
  }

  void _pesan(String teks) {
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(teks)));
  }

  Future<void> _ketikAlamat() async {
    final isian = TextEditingController();
    final ketikan = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Ketik alamat'),
        content: TextField(
          controller: isian,
          autofocus: true,
          keyboardType: TextInputType.url,
          autocorrect: false,
          decoration: const InputDecoration(hintText: 'Alamat IP STB, misalnya 192.168.1.10'),
          onSubmitted: (s) => Navigator.pop(context, s),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(context, isian.text), child: const Text('Buka')),
        ],
      ),
    );
    if (ketikan == null || !mounted) return;
    final host = rapikanHost(ketikan);
    if (host == null) {
      _pesan('Alamat itu bukan alamat IP atau nama STB yang benar');
      return;
    }
    _pesan('Memeriksa $host…');
    final p = await periksa(host, sambung: const Duration(seconds: 3), baca: const Duration(seconds: 4));
    if (!mounted) return;
    if (p == null) {
      _pesan('Tidak ada AzzuraPanel di $host');
    } else {
      ScaffoldMessenger.of(context).hideCurrentSnackBar();
      _buka(p);
    }
  }

  (String, String) _judul() {
    if (!_adaJaringan) {
      return (
        'Belum tersambung ke Wi-Fi',
        'Sambungkan HP ke jaringan yang sama dengan STB, atau ke hotspot darurat STB (AzzuraPanel-…), lalu cari lagi.',
      );
    }
    if (_mencari) {
      return (
        _temuan.isEmpty ? 'Mencari STB…' : '${_temuan.length} STB ketemu',
        _subnet.isEmpty ? 'Memeriksa jaringan…' : 'Memeriksa jaringan $_subnet',
      );
    }
    if (_temuan.isEmpty) {
      return (
        'STB belum ketemu',
        'Tidak ada AzzuraPanel di $_subnet. Pastikan STB menyala dan HP ada di jaringan yang sama. '
            'Kalau STB baru dipindah, tunggu beberapa menit, lalu sambungkan HP ke WiFi AzzuraPanel-… yang dipancarkannya.',
      );
    }
    return ('${_temuan.length} STB ketemu', 'Ketuk untuk membuka panelnya.');
  }

  @override
  Widget build(BuildContext context) {
    final w = Warna.dari(context);
    final (judul, antar) = _judul();
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.light.copyWith(statusBarColor: Colors.transparent, systemNavigationBarColor: Colors.transparent),
      child: Scaffold(
        body: Stack(
          fit: StackFit.expand,
          children: [
            const Latar(),
            SafeArea(
              child: Center(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 400),
                    child: Kartu(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          const Center(child: Lambang()),
                          const SizedBox(height: 18),
                          Text(
                            judul,
                            textAlign: TextAlign.center,
                            style: const TextStyle(fontSize: 22, height: 1.25, fontWeight: FontWeight.w600, letterSpacing: -.26),
                          ),
                          const SizedBox(height: 6),
                          Text(
                            antar,
                            textAlign: TextAlign.center,
                            style: TextStyle(fontSize: 15, height: 1.5, color: w.redup),
                          ),
                          const SizedBox(height: 18),
                          if (_mencari) ...[
                            ClipRRect(
                              borderRadius: BorderRadius.circular(3),
                              child: LinearProgressIndicator(
                                value: _jumlah == 0 ? null : _selesai / _jumlah,
                                minHeight: 6,
                                color: w.aksen,
                                backgroundColor: w.jalur,
                              ),
                            ),
                            const SizedBox(height: 18),
                          ],
                          if (_temuan.isNotEmpty) ...[
                            _Daftar(temuan: _temuan, terakhir: _terakhir, buka: _buka, salin: _salin),
                            const SizedBox(height: 18),
                          ],
                          FilledButton(onPressed: _mencari ? null : _mulai, child: const Text('Cari lagi')),
                          const SizedBox(height: 4),
                          TextButton(onPressed: _ketikAlamat, child: const Text('Ketik alamat')),
                          TextButton(onPressed: _bukaDemo, child: const Text('Coba demo')),
                          TextButton(
                            onPressed: _bukaPrivasi,
                            style: TextButton.styleFrom(foregroundColor: w.redup, textStyle: const TextStyle(fontSize: 13)),
                            child: const Text('Kebijakan privasi'),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _bukaPrivasi() async {
    if (await bukaDiPeramban(alamatPrivasi)) return;
    await Clipboard.setData(const ClipboardData(text: alamatPrivasi));
    if (mounted) _pesan('Peramban tidak bisa dibuka. Alamat kebijakan privasi disalin.');
  }

  void _salin(Panel p) {
    Clipboard.setData(ClipboardData(text: p.alamat));
    _pesan('Alamat disalin: ${p.alamat}');
  }
}

/// Daftar STB yang ketemu, dengan bentuk yang sama seperti daftar di panel.
class _Daftar extends StatelessWidget {
  const _Daftar({required this.temuan, required this.terakhir, required this.buka, required this.salin});

  final List<Panel> temuan;
  final String? terakhir;
  final void Function(Panel) buka, salin;

  @override
  Widget build(BuildContext context) {
    final w = Warna.dari(context);
    return Material(
      color: w.bidang,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(10),
        side: BorderSide(color: w.garis),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        children: [
          for (final (i, p) in temuan.indexed) ...[
            if (i > 0) Divider(height: 1, thickness: 1, color: w.garis),
            InkWell(
              onTap: () => buka(p),
              onLongPress: () => salin(p),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
                child: Row(
                  children: [
                    Container(
                      width: 10,
                      height: 10,
                      decoration: BoxDecoration(color: p.siap ? Warna.titikBaik : Warna.titikAwas, shape: BoxShape.circle),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(p.host, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
                          Text(
                            [
                              p.siap ? 'Siap dipakai' : 'Belum disiapkan, ketuk untuk membuat sandi',
                              if (p.host == terakhir) 'Terakhir dibuka',
                            ].join(' · '),
                            style: TextStyle(fontSize: 13, color: w.redup),
                          ),
                        ],
                      ),
                    ),
                    Icon(Icons.chevron_right, color: w.redup),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
