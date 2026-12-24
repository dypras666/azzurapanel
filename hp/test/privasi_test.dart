import 'package:azzurapanel/main.dart';
import 'package:azzurapanel/tautan.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  final dibuka = <Object?>[];
  final disalin = <Object?>[];
  late bool adaPeramban;

  Future<void> tampilkan(WidgetTester uji) async {
    SharedPreferences.setMockInitialValues({});
    dibuka.clear();
    disalin.clear();
    final pesan = uji.binding.defaultBinaryMessenger;
    pesan.setMockMethodCallHandler(const MethodChannel('azzurapanel/jaringan'), (_) async => <String>[]);
    pesan.setMockMethodCallHandler(const MethodChannel('azzurapanel/tautan'), (p) async {
      dibuka.add(p.arguments);
      return adaPeramban;
    });
    pesan.setMockMethodCallHandler(SystemChannels.platform, (p) async {
      if (p.method == 'Clipboard.setData') disalin.add((p.arguments as Map)['text']);
      return null;
    });
    await uji.pumpWidget(const Aplikasi());
    await uji.pump(); // pencarian STB terus berputar di uji, jadi tidak ditunggu sampai diam
    await uji.ensureVisible(find.text('Kebijakan privasi'));
    await uji.pump();
    await uji.tap(find.text('Kebijakan privasi'));
    await uji.pump();
    await uji.pump(const Duration(milliseconds: 500));
  }

  testWidgets('kebijakan privasi dibuka di peramban', (uji) async {
    adaPeramban = true;
    await tampilkan(uji);
    expect(dibuka, [alamatPrivasi]);
    expect(disalin, isEmpty);
  });

  testWidgets('tanpa peramban, alamatnya disalin', (uji) async {
    adaPeramban = false;
    await tampilkan(uji);
    expect(disalin, [alamatPrivasi]);
    expect(find.textContaining('disalin'), findsOneWidget);
  });
}
