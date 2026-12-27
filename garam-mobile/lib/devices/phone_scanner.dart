/// The phone's camera reading a QR code, over the system's own readers
/// (QrScanner.kt, QrScanner.swift). No frame and no text is kept or logged.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import 'scan_screen.dart';

const scannerView = 'sh.garam.mobile/qr';

class PhoneScanner extends StatefulWidget {
  const PhoneScanner({
    super.key,
    required this.accepts,
    required this.onCode,
    this.view = _systemView,
  });

  /// Whether a text is a code this screen takes. Another is said to be
  /// none of garam's and the camera reads on.
  final bool Function(String text) accepts;

  /// Given the first code it takes, after which the camera stops.
  final ValueChanged<String> onCode;

  /// The system's view, which says its number once it is made.
  final Widget Function(PlatformViewCreatedCallback made) view;

  static Widget _systemView(PlatformViewCreatedCallback made) =>
      defaultTargetPlatform == TargetPlatform.iOS
      ? UiKitView(viewType: scannerView, onPlatformViewCreated: made)
      : AndroidView(viewType: scannerView, onPlatformViewCreated: made);

  @override
  State<PhoneScanner> createState() => _PhoneScannerState();
}

class _PhoneScannerState extends State<PhoneScanner> {
  MethodChannel? _camera;
  ValueNotifier<ScanNotice?>? _notice;
  var _done = false;
  late final AppLifecycleListener _life;

  @override
  void initState() {
    super.initState();
    // Off while the app is behind, and on as it comes back, also from the
    // settings the camera was allowed in.
    _life = AppLifecycleListener(
      onHide: () => _ask('stop'),
      onResume: () {
        if (!_done) _ask('start');
      },
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _notice = ScanNotices.of(context);
  }

  @override
  void dispose() {
    _life.dispose();
    _ask('stop');
    _camera?.setMethodCallHandler(null);
    super.dispose();
  }

  void _ask(String method) {
    unawaited(_camera?.invokeMethod<void>(method));
  }

  void _made(int id) {
    if (!mounted) return;
    _camera = MethodChannel('$scannerView/$id')..setMethodCallHandler(_heard);
    _ask('start');
  }

  Future<void> _heard(MethodCall call) async {
    if (_done || !mounted) return;
    switch (call.method) {
      case 'read':
        final text = call.arguments as String;
        if (!widget.accepts(text)) {
          _notice?.value = const OtherCode();
          return;
        }
        _done = true;
        _ask('stop');
        widget.onCode(text);
      case 'denied':
        _notice?.value = CameraDenied(() => _ask('settings'));
      case 'failed':
        _notice?.value = const CameraFailed();
      case 'allowed':
        // What was said of another code stays.
        if (_notice?.value case CameraDenied() || CameraFailed()) {
          _notice?.value = null;
        }
    }
  }

  @override
  Widget build(BuildContext context) => widget.view(_made);
}
