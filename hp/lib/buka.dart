import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:webview_flutter_android/webview_flutter_android.dart';

import 'berkas.dart';
import 'tema.dart';

/// Menampilkan panel satu STB di dalam aplikasi.
class LayarPanel extends StatefulWidget {
  const LayarPanel({super.key, required this.alamat});

  final String alamat;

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
    final nama = _web.platform is AndroidWebViewController ? namaUnduhan(widget.alamat, r.url) : null;
    if (nama == null) return NavigationDecision.navigate;
    _unduh(r.url, nama);
    return NavigationDecision.prevent;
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
              ? _Gagal(alamat: widget.alamat, kembali: () => Navigator.of(context).pop())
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
  const _Gagal({required this.alamat, required this.kembali});

  final String alamat;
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
            const Text('Panel tidak bisa dibuka', style: TextStyle(fontSize: 22, fontWeight: FontWeight.w600)),
            const SizedBox(height: 6),
            Text(
              '$alamat tidak menjawab. STB mungkin mati atau sudah pindah jaringan.',
              textAlign: TextAlign.center,
              style: TextStyle(fontSize: 15, height: 1.5, color: w.redup),
            ),
            const SizedBox(height: 18),
            FilledButton(onPressed: kembali, child: const Text('Cari lagi')),
          ],
        ),
      ),
    );
  }
}
