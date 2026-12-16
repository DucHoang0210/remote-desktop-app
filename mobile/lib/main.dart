// The phone app: a full-screen web view that runs the same web client as the
// Windows program serves (host/web, copied into assets/web at build time).
//
// The pages are served from http://localhost inside the app, which browsers
// treat as a secure origin, so encryption (WebCrypto) and WebRTC work, and
// saved computers persist in the web view's storage.
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_inappwebview/flutter_inappwebview.dart';
import 'package:material_ui/material_ui.dart';
import 'package:wakelock_plus/wakelock_plus.dart';

// Keep the port fixed: saved computers are stored per origin (host + port).
const int localPort = 8765;
final localServer = InAppLocalhostServer(documentRoot: 'assets/web', port: localPort);

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await localServer.start();
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
  await WakelockPlus.enable();
  runApp(const RemoteDesktopApp());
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
  InAppWebViewController? _controller;

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: false,
      // Android back button: disconnect if connected, otherwise leave the app.
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        final connected = await _controller?.evaluateJavascript(
            source: 'window.rdapp && window.rdapp.session ? (window.rdapp.disconnect(), true) : false');
        if (connected != true) SystemNavigator.pop();
      },
      child: Scaffold(
        body: InAppWebView(
          initialUrlRequest: URLRequest(url: WebUri('http://localhost:$localPort/index.html')),
          initialSettings: InAppWebViewSettings(
            javaScriptEnabled: true,
            domStorageEnabled: true,
            mediaPlaybackRequiresUserGesture: false,
            allowsInlineMediaPlayback: true,
            supportZoom: false,
            disableContextMenu: true,
            disableLongPressContextMenuOnLinks: true,
            useHybridComposition: true,
            transparentBackground: false,
            isInspectable: kDebugMode,
          ),
          onWebViewCreated: (c) => _controller = c,
          onPermissionRequest: (controller, request) async =>
              PermissionResponse(resources: request.resources, action: PermissionResponseAction.GRANT),
        ),
      ),
    );
  }
}
