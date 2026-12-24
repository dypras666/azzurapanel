// Warna dan bentuk yang sama dengan panel web (web/gaya.css), untuk tema terang dan gelap.
import 'dart:ui';

import 'package:flutter/material.dart';

class Warna {
  const Warna({
    required this.latar,
    required this.bidang,
    required this.garis,
    required this.garisIsian,
    required this.teks,
    required this.redup,
    required this.aksen,
    required this.aksenTipis,
    required this.jalur,
    required this.kaca,
    required this.kacaGaris,
    required this.kacaTepi,
    required this.redupLatar,
  });

  final Color latar, bidang, garis, garisIsian, teks, redup, aksen, aksenTipis, jalur, kaca, kacaGaris, kacaTepi, redupLatar;

  static const tombolUtama = Color(0xff0a5fc4);
  static const titikBaik = Color(0xff0aac23);
  static const titikAwas = Color(0xfffbb315);

  static const terang = Warna(
    latar: Color(0xfff3f6fa),
    bidang: Color(0xffffffff),
    garis: Color(0xffdbe3ec),
    garisIsian: Color(0xff8494a5),
    teks: Color(0xff14202c),
    redup: Color(0xff53616f),
    aksen: Color(0xff0a5fc4),
    aksenTipis: Color(0xffe4effc),
    jalur: Color(0xffd5e5f8),
    kaca: Color(0xd6ffffff),
    kacaGaris: Color(0x99ffffff),
    kacaTepi: Color(0x1f0c203a),
    redupLatar: Color(0x00000000),
  );

  static const gelap = Warna(
    latar: Color(0xff0d1218),
    bidang: Color(0xff141b23),
    garis: Color(0xff25303c),
    garisIsian: Color(0xff5f7183),
    teks: Color(0xffe7edf3),
    redup: Color(0xff98a7b5),
    aksen: Color(0xff63acff),
    aksenTipis: Color(0xff15304f),
    jalur: Color(0xff1d3149),
    kaca: Color(0xc21a2029),
    kacaGaris: Color(0x24ffffff),
    kacaTepi: Color(0x73000000),
    redupLatar: Color(0x66030810),
  );

  static Warna dari(BuildContext context) => Theme.of(context).brightness == Brightness.dark ? gelap : terang;
}

ThemeData tema(Brightness terang) {
  final w = terang == Brightness.dark ? Warna.gelap : Warna.terang;
  final bentuk = RoundedRectangleBorder(borderRadius: BorderRadius.circular(8));
  const tebal = TextStyle(fontSize: 15, fontWeight: FontWeight.w600);
  OutlineInputBorder tepi(Color c, double lebar) => OutlineInputBorder(
    borderRadius: BorderRadius.circular(8),
    borderSide: BorderSide(color: c, width: lebar),
  );
  return ThemeData(
    useMaterial3: true,
    brightness: terang,
    colorScheme: ColorScheme.fromSeed(seedColor: Warna.tombolUtama, brightness: terang).copyWith(
      primary: w.aksen,
      surface: w.bidang,
      onSurface: w.teks,
      onSurfaceVariant: w.redup,
      outline: w.garisIsian,
      outlineVariant: w.garis,
    ),
    scaffoldBackgroundColor: w.latar,
    textTheme: Typography.material2021(platform: TargetPlatform.android).black.apply(bodyColor: w.teks, displayColor: w.teks),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: Warna.tombolUtama,
        foregroundColor: Colors.white,
        minimumSize: const Size(0, 46),
        shape: bentuk,
        textStyle: tebal,
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(foregroundColor: w.aksen, minimumSize: const Size(0, 44), shape: bentuk, textStyle: tebal),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: w.bidang,
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
      hintStyle: TextStyle(color: w.redup.withValues(alpha: .8)),
      border: tepi(w.garisIsian, 1),
      enabledBorder: tepi(w.garisIsian, 1),
      focusedBorder: tepi(w.aksen, 2),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: w.bidang,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(22)),
      titleTextStyle: TextStyle(color: w.teks, fontSize: 17, fontWeight: FontWeight.w600),
    ),
    snackBarTheme: const SnackBarThemeData(behavior: SnackBarBehavior.floating),
  );
}

/// Gambar latar bawaan panel: biru tua dengan pendar biru di kiri atas dan hijau toska di kanan bawah.
class Latar extends StatelessWidget {
  const Latar({super.key});

  @override
  Widget build(BuildContext context) {
    return Stack(
      fit: StackFit.expand,
      children: [
        const DecoratedBox(
          decoration: BoxDecoration(
            gradient: LinearGradient(begin: Alignment(-.6, -1), end: Alignment(.6, 1), colors: [Color(0xff0a1b3d), Color(0xff0b3f93)]),
          ),
        ),
        const DecoratedBox(
          decoration: BoxDecoration(
            gradient: RadialGradient(
              center: Alignment(-.84, -1.1),
              radius: 1.1,
              colors: [Color(0xff4a7dff), Color(0x004a7dff)],
              stops: [0, .6],
            ),
          ),
        ),
        const DecoratedBox(
          decoration: BoxDecoration(
            gradient: RadialGradient(
              center: Alignment(.76, 1.24),
              radius: 1.2,
              colors: [Color(0xff16bfae), Color(0x0016bfae)],
              stops: [0, .55],
            ),
          ),
        ),
        ColoredBox(color: Warna.dari(context).redupLatar),
      ],
    );
  }
}

/// Kartu kaca seperti di layar masuk panel.
class Kartu extends StatelessWidget {
  const Kartu({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final w = Warna.dari(context);
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(22),
        boxShadow: [
          BoxShadow(color: w.kacaTepi, spreadRadius: .5),
          const BoxShadow(color: Color(0x380c203a), blurRadius: 40, offset: Offset(0, 12)),
        ],
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(22),
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: 26, sigmaY: 26),
          child: Container(
            decoration: BoxDecoration(
              color: w.kaca,
              borderRadius: BorderRadius.circular(22),
              border: Border.all(color: w.kacaGaris),
            ),
            padding: const EdgeInsets.fromLTRB(24, 28, 24, 20),
            child: child,
          ),
        ),
      ),
    );
  }
}

/// Lambang AzzuraPanel, digambar dari bentuk yang sama dengan web/ikon.svg.
class Lambang extends StatelessWidget {
  const Lambang({super.key, this.ukuran = 56});

  final double ukuran;

  @override
  Widget build(BuildContext context) => CustomPaint(size: Size.square(ukuran), painter: _GambarLambang());
}

class _GambarLambang extends CustomPainter {
  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 48);
    canvas.drawRRect(
      RRect.fromRectAndRadius(const Rect.fromLTWH(0, 0, 48, 48), const Radius.circular(11)),
      Paint()..color = Warna.tombolUtama,
    );
    Paint garis(Color c, double tebal) => Paint()
      ..color = c
      ..style = PaintingStyle.stroke
      ..strokeWidth = tebal
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    canvas.drawPath(
      Path()
        ..moveTo(11, 36.5)
        ..lineTo(24, 11.5)
        ..lineTo(37, 36.5),
      garis(Colors.white, 4.4),
    );
    canvas.drawPath(
      Path()
        ..moveTo(16.5, 29)
        ..cubicTo(19, 26.4, 21.5, 26.4, 24, 29)
        ..cubicTo(26.5, 31.6, 29, 31.6, 31.5, 29),
      garis(const Color(0xff7cc4ff), 3.6),
    );
  }

  @override
  bool shouldRepaint(covariant CustomPainter lama) => false;
}
