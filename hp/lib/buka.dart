import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:webview_flutter_android/webview_flutter_android.dart';

import 'berkas.dart';
import 'demo.dart';
import 'tautan.dart';
import 'tema.dart';

/// Menampilkan panel satu STB, atau panel demo di situs, di dalam aplikasi.
class LayarPanel extends StatefulWidget {
  const LayarPanel({super.key, required this.alamat, this.demo = false});

  final String alamat;
  final bool demo;

  @override
  State<LayarPanel> createState() => _LayarPanelState();
}

class _LayarPanelState extends State<LayarPanel> {
  late final WebViewController _web;
  bool _memuat = true, _gagal = false;

  @override
  void initState() {
    super.initState();
    _web = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setNavigationDelegate(
        NavigationDelegate(
          onNavigationRequest: _arahkan,
          onPageFinished: (_) {
            if (mounted) setState(() => _memuat = false);
          },
          onWebResourceError: (galat) {
            if (mounted && (galat.isForMainFrame ?? false)) setState(() => _gagal = true);
          },
        ),
      )
      ..loadRequest(Uri.parse(widget.alamat));
    final android = _web.platform;
    if (android is AndroidWebViewController) {
      android.setOnShowFileSelector((p) async {
        try {
          return await pilihBerkas(accept: p.acceptTypes, banyak: p.mode == FileSelectorMode.openMultiple);
        } on PlatformException catch (e) {
          _pesan(e.message ?? 'Pemilih berkas tidak bisa dibuka');
          return const [];
        }
      });
    }
  }

  // Unduhan dari panel disimpan ke HP. Yang lain dibuka seperti biasa.
  NavigationDecision _arahkan(NavigationRequest r) {
    if (widget.demo) return _arahkanDemo(r);
    final nama = _web.platform is AndroidWebViewController ? namaUnduhan(widget.alamat, r.url) : null;
    if (nama == null) return NavigationDecision.navigate;
    _unduh(r.url, nama);
    return NavigationDecision.prevent;
  }

  NavigationDecision _arahkanDemo(NavigationRequest r) {
    final arah = r.isMainFrame ? arahDemo(r.url) : ArahDemo.lanjut;
    switch (arah) {
      case ArahDemo.lanjut:
        return NavigationDecision.navigate;
      case ArahDemo.pulang:
        if (mounted) Navigator.of(context).pop();
      case ArahDemo.luar:
        _bukaLuar(r.url);
      case ArahDemo.tolak:
        _pesan('Berkas contoh tidak bisa dibuka di demo');
    }
    return NavigationDecision.prevent;
  }

  Future<void> _bukaLuar(String alamat) async {
    if (!await bukaDiPeramban(alamat)) _pesan('Peramban tidak bisa dibuka');
  }

  Future<void> _unduh(String alamat, String nama) async {
    _pesan('Mengunduh $nama…');
    try {
      final jadi = await unduhBerkas(alamat, nama);
      _pesan(jadi ? '$nama tersimpan di HP' : 'Unduhan $nama dibatalkan');
    } on PlatformException catch (e) {
      _pesan('$nama gagal diunduh. ${e.message ?? ''}'.trim());
    }
  }

  void _pesan(String teks) {
    if (!mounted) return;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(teks)));
  }

  Future<void> _kembali() async {
    final nav = Navigator.of(context);
    if (!_gagal && await _web.canGoBack()) {
      await _web.goBack();
    } else {
      nav.pop();
    }
  }

  @override
  Widget build(BuildContext context) {
    final w = Warna.dari(context);
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (sudah, _) {
        if (!sudah) _kembali();
      },
      child: Scaffold(
        // Ikon bilah status mengikuti tema, supaya tetap terbaca di atas latar panel.
        appBar: AppBar(
          toolbarHeight: 0,
          backgroundColor: w.latar,
          systemOverlayStyle: (Theme.of(context).brightness == Brightness.dark ? SystemUiOverlayStyle.light : SystemUiOverlayStyle.dark)
              .copyWith(statusBarColor: Colors.transparent, systemNavigationBarColor: Colors.transparent),
        ),
        backgroundColor: w.latar,
        body: SafeArea(
          child: _gagal
              ? _Gagal(
                  judul: widget.demo ? 'Demo tidak bisa dibuka' : 'Panel tidak bisa dibuka',
                  sebab: widget.demo
                      ? 'Demo dimuat dari internet. Periksa sambungan HP, lalu coba lagi.'
                      : '${widget.alamat} tidak menjawab. STB mungkin mati atau sudah pindah jaringan.',
                  tombol: widget.demo ? 'Kembali' : 'Cari lagi',
                  kembali: () => Navigator.of(context).pop(),
                )
              : Stack(
                  children: [
                    WebViewWidget(controller: _web),
                    if (_memuat) Center(child: CircularProgressIndicator(color: w.aksen)),
                  ],
                ),
        ),
      ),
    );
  }
}

class _Gagal extends StatelessWidget {
  const _Gagal({required this.judul, required this.sebab, required this.tombol, required this.kembali});

  final String judul, sebab, tombol;
  final VoidCallback kembali;

  @override
  Widget build(BuildContext context) {
    final w = Warna.dari(context);
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              judul,
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w600),
            ),
            const SizedBox(height: 6),
            Text(
              sebab,
              textAlign: TextAlign.center,
              style: TextStyle(fontSize: 15, height: 1.5, color: w.redup),
            ),
            const SizedBox(height: 18),
            FilledButton(onPressed: kembali, child: Text(tombol)),
          ],
        ),
      ),
    );
  }
}
