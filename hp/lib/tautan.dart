import 'package:flutter/services.dart';

const _kanal = MethodChannel('azzurapanel/tautan');

const alamatPrivasi = 'https://github.com/dypras666/azzurapanel/blob/main/hp/playstore/kebijakan-privasi.md';

/// Membuka alamat di peramban HP. Hasilnya false kalau tidak ada yang bisa membukanya.
Future<bool> bukaDiPeramban(String alamat) async {
  try {
    return await _kanal.invokeMethod<bool>('buka', alamat) ?? false;
  } on PlatformException {
    return false;
  } on MissingPluginException {
    return false; // iOS belum punya jalur ini
  }
}
