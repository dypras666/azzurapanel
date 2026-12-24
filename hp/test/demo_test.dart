import 'package:azzurapanel/buka.dart';
import 'package:azzurapanel/demo.dart';
import 'package:azzurapanel/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:webview_flutter_platform_interface/webview_flutter_platform_interface.dart';

import 'web_tiruan.dart';

void main() {
  const situs = 'https://dypras666.github.io/azzurapanel/';

  test('bahasa demo mengikuti bahasa HP', () {
    for (final b in ['id', 'in', 'ms', 'jv', 'su']) {
      expect(alamatDemo(b), '${situs}demo/?bahasa=id');
    }
    expect(alamatDemo('en'), '${situs}demo/?bahasa=en');
    expect(alamatDemo('de'), '${situs}demo/?bahasa=en');
  });

  test('arah tautan dari demo', () {
    expect(arahDemo(alamatDemo('id')), ArahDemo.lanjut);
    expect(arahDemo('${situs}demo/#/database'), ArahDemo.lanjut);
    expect(arahDemo('about:blank'), ArahDemo.lanjut);
    expect(arahDemo(situs), ArahDemo.pulang);
    expect(arahDemo('${situs}en/'), ArahDemo.pulang);
    expect(arahDemo('https://dypras666.github.io/lain/'), ArahDemo.luar);
    expect(arahDemo('https://dypras666.github.io.contoh.test/azzurapanel/demo/'), ArahDemo.luar);
    expect(arahDemo('http://dypras666.github.io/azzurapanel/demo/'), ArahDemo.luar);
    expect(arahDemo('https://github.com/dypras666/azzurapanel'), ArahDemo.luar);
    expect(arahDemo('blob:https://dypras666.github.io/abc'), ArahDemo.tolak);
    expect(arahDemo('intent://buka#Intent;end'), ArahDemo.tolak);
  });

  group('tombol Coba demo', () {
    late WebTiruan web;

    Future<void> buka(WidgetTester uji) async {
      SharedPreferences.setMockInitialValues({'terakhir': '192.0.2.7'});
      WebViewPlatform.instance = web = WebTiruan();
      uji.platformDispatcher.localeTestValue = const Locale('en');
      addTearDown(uji.platformDispatcher.clearLocaleTestValue);
      uji.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('azzurapanel/jaringan'), (_) async => <String>[]);
      await uji.pumpWidget(const Aplikasi());
      await uji.pump();
      await uji.ensureVisible(find.text('Coba demo'));
      await uji.pump();
      await uji.tap(find.text('Coba demo'));
      await uji.pump();
      await uji.pump(const Duration(seconds: 1));
    }

    testWidgets('membuka demo tanpa mencatatnya sebagai panel terakhir', (uji) async {
      await buka(uji);
      expect(find.byType(LayarPanel), findsOneWidget);
      expect(web.dimuat, [Uri.parse('${situs}demo/?bahasa=en')]);
      expect((await SharedPreferences.getInstance()).getString('terakhir'), '192.0.2.7');
    });

    testWidgets('tautan kembali ke situs menutup demo', (uji) async {
      await buka(uji);
      expect(await web.minta('${situs}en/'), NavigationDecision.prevent);
      await uji.pump();
      await uji.pump(const Duration(seconds: 1));
      expect(find.byType(LayarPanel), findsNothing);
      expect(find.text('Coba demo'), findsOneWidget);
    });

    testWidgets('tanpa internet pesannya menyebut demo', (uji) async {
      await buka(uji);
      web.gagalkan();
      await uji.pump();
      expect(find.text('Demo tidak bisa dibuka'), findsOneWidget);
      expect(find.textContaining('STB'), findsNothing);
    });
  });
}
