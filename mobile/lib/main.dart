// The phone app: a full-screen web view that runs the same web client as the
// Windows program serves (host/web, copied into assets/web at build time).
//
// The pages are served by a tiny server inside the app at http://127.0.0.1,
// which web views treat as a secure origin, so encryption (WebCrypto) and
// WebRTC work, and saved computers persist in the web view's storage.
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:wakelock_plus/wakelock_plus.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:webview_flutter_android/webview_flutter_android.dart';
import 'package:webview_flutter_wkwebview/webview_flutter_wkwebview.dart';

// Keep the port fixed: saved computers are stored per origin (host + port).
const int localPort = 8765;

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await startAssetServer();
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
  await WakelockPlus.enable();
  runApp(const RemoteDesktopApp());
}

const _contentTypes = {
  'html': 'text/html; charset=utf-8',
  'js': 'text/javascript; charset=utf-8',
  'css': 'text/css; charset=utf-8',
  'svg': 'image/svg+xml',
  'png': 'image/png',
  'webmanifest': 'application/manifest+json',
  'json': 'application/json',
};

/// Serves assets/web on the loopback interface only (not reachable from the network).
Future<void> startAssetServer() async {
  final server = await HttpServer.bind(InternetAddress.loopbackIPv4, localPort, shared: true);
  server.listen((req) async {
    var path = req.uri.path;
    if (path == '/' || path.isEmpty) path = '/index.html';
    if (path.contains('..')) {
      req.response.statusCode = HttpStatus.forbidden;
      await req.response.close();
      return;
    }
    try {
      final data = await rootBundle.load('assets/web$path');
      final ext = path.split('.').last;
      req.response.headers.set(HttpHeaders.contentTypeHeader, _contentTypes[ext] ?? 'application/octet-stream');
      req.response.headers.set(HttpHeaders.cacheControlHeader, 'no-cache');
      req.response.add(data.buffer.asUint8List(data.offsetInBytes, data.lengthInBytes));
    } catch (_) {
      req.response.statusCode = HttpStatus.notFound;
    }
    await req.response.close();
  });
}

class RemoteDesktopApp extends StatelessWidget {
  const RemoteDesktopApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Remote Desktop',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(brightness: Brightness.dark, scaffoldBackgroundColor: const Color(0xFF14161A)),
      home: const ClientPage(),
    );
  }
}

class ClientPage extends StatefulWidget {
  const ClientPage({super.key});

  @override
  State<ClientPage> createState() => _ClientPageState();
}

class _ClientPageState extends State<ClientPage> {
  late final WebViewController _controller;

  @override
  void initState() {
    super.initState();
    PlatformWebViewControllerCreationParams params = const PlatformWebViewControllerCreationParams();
    if (WebViewPlatform.instance is WebKitWebViewPlatform) {
      // iPhone: play video inline and without a tap.
      params = WebKitWebViewControllerCreationParams(
        allowsInlineMediaPlayback: true,
        mediaTypesRequiringUserAction: const <PlaybackMediaTypes>{},
      );
    }
    _controller = WebViewController.fromPlatformCreationParams(params)
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setBackgroundColor(const Color(0xFF14161A))
      ..loadRequest(Uri.parse('http://127.0.0.1:$localPort/index.html'));

    final platform = _controller.platform;
    if (platform is AndroidWebViewController) {
      platform.setMediaPlaybackRequiresUserGesture(false);
      AndroidWebViewController.enableDebugging(kDebugMode);
    }
    if (platform is WebKitWebViewController) {
      platform.setInspectable(kDebugMode);
      platform.setAllowsBackForwardNavigationGestures(false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: false,
      // Android back button: disconnect if connected, otherwise leave the app.
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        final result = await _controller.runJavaScriptReturningResult(
            'window.rdapp && window.rdapp.session ? (window.rdapp.disconnect(), 1) : 0');
        if (result.toString() != '1') SystemNavigator.pop();
      },
      child: Scaffold(body: WebViewWidget(controller: _controller)),
    );
  }
}
