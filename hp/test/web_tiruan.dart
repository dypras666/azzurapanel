import 'package:flutter/widgets.dart';
import 'package:webview_flutter_platform_interface/webview_flutter_platform_interface.dart';

/// WebView tiruan: mencatat alamat yang dimuat dan meneruskan kejadian ke aplikasi.
class WebTiruan extends WebViewPlatform {
  final dimuat = <Uri>[];
  late NavigationRequestCallback _arahkan;
  late WebResourceErrorCallback _galat;

  Future<NavigationDecision> minta(String url) async => _arahkan(NavigationRequest(url: url, isMainFrame: true));

  void gagalkan() => _galat(const WebResourceError(errorCode: -2, description: '', isForMainFrame: true));

  @override
  PlatformWebViewController createPlatformWebViewController(PlatformWebViewControllerCreationParams params) => _Pengendali(params, this);

  @override
  PlatformNavigationDelegate createPlatformNavigationDelegate(PlatformNavigationDelegateCreationParams params) => _Arah(params, this);

  @override
  PlatformWebViewWidget createPlatformWebViewWidget(PlatformWebViewWidgetCreationParams params) => _Tampilan(params);
}

class _Pengendali extends PlatformWebViewController {
  _Pengendali(super.params, this.web) : super.implementation();

  final WebTiruan web;

  @override
  Future<void> setJavaScriptMode(JavaScriptMode javaScriptMode) async {}

  @override
  Future<void> setPlatformNavigationDelegate(PlatformNavigationDelegate handler) async {}

  @override
  Future<void> loadRequest(LoadRequestParams params) async => web.dimuat.add(params.uri);
}

class _Arah extends PlatformNavigationDelegate {
  _Arah(super.params, this.web) : super.implementation();

  final WebTiruan web;

  @override
  Future<void> setOnNavigationRequest(NavigationRequestCallback onNavigationRequest) async => web._arahkan = onNavigationRequest;

  @override
  Future<void> setOnPageFinished(PageEventCallback onPageFinished) async {}

  @override
  Future<void> setOnWebResourceError(WebResourceErrorCallback onWebResourceError) async => web._galat = onWebResourceError;
}

class _Tampilan extends PlatformWebViewWidget {
  _Tampilan(super.params) : super.implementation();

  @override
  Widget build(BuildContext context) => const SizedBox.expand();
}
