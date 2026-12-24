// Mencari alamat HP di jaringan lokal: Wi-Fi, kabel, dan hotspot yang dipancarkan HP sendiri.
import 'dart:io';

import 'package:flutter/services.dart';

import 'pindai.dart';

const _kanal = MethodChannel('azzurapanel/jaringan');

/// Awalan nama antarmuka yang bisa berisi STB. Antarmuka data seluler tidak ada di sini, supaya jaringan
/// operator tidak ikut dipindai.
const _antarmukaLokal = ['wlan', 'swlan', 'ap', 'softap', 'wifi', 'eth', 'usb', 'rndis', 'bt-pan', 'en', 'bridge'];

/// Alamat IPv4 HP di setiap jaringan lokal. Daftarnya kosong kalau HP tidak tersambung ke jaringan mana pun.
///
/// Di Android aplikasi sekaligus diikat ke Wi-Fi: Wi-Fi tanpa internet (misalnya hotspot STB) tidak dipakai
/// Android untuk sambungan biasa, jadi tanpa ikatan ini panel di sana tidak bisa dijangkau.
Future<List<String>> alamatSendiri() async {
  final out = <String>{};
  if (Platform.isAndroid) {
    try {
      out.addAll((await _kanal.invokeListMethod<String>('ikat')) ?? const []);
    } catch (_) {
      // Tanpa ikatan pun jaringan yang punya internet tetap bisa dipindai.
    }
  }
  try {
    for (final x in await NetworkInterface.list(type: InternetAddressType.IPv4)) {
      if (_antarmukaLokal.any(x.name.startsWith)) {
        out.addAll(x.addresses.map((a) => a.address));
      }
    }
  } catch (_) {
    // Daftar antarmuka tidak bisa dibaca: cukup dengan yang sudah ketemu.
  }
  return out.where(pribadi).toList();
}

/// Melepas ikatan ke Wi-Fi, supaya internet dipakai lewat sambungan mana pun yang punya.
Future<void> lepasJaringan() async {
  if (!Platform.isAndroid) return;
  try {
    await _kanal.invokeMethod<bool>('lepas');
  } catch (_) {
    // Tanpa dilepas pun Wi-Fi yang punya internet tetap jalan.
  }
}
