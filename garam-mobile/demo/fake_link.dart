import 'package:flutter/widgets.dart';
import 'package:garam_mobile/devices/link_port.dart';

import 'fake_host.dart';

/// Linking made up: the camera sees what the test hands it.
class FakeLink implements LinkPort {
  FakeLink({this.pcName = '샘의 PC', this.reads = true, this.allows = true});

  final String pcName;

  /// Whether the code is read, and whether the PC allows the phone.
  bool reads;
  bool allows;

  /// What was asked, so a test reads it; each says [demoMarker].
  final asked = <String>[];

  /// Hands the camera a code.
  ValueChanged<String>? see;

  @override
  Widget scanner(ValueChanged<String> onCode) {
    see = onCode;
    return const SizedBox.expand();
  }

  @override
  Future<LinkAsk> read(String code) async {
    asked.add('$demoMarker read $code');
    if (!reads) throw const FormatException('no code of garam');
    return _FakeAsk(this);
  }
}

class _FakeAsk implements LinkAsk {
  _FakeAsk(this.link);

  final FakeLink link;

  @override
  String get pcName => link.pcName;

  @override
  Future<void> connect() async {
    link.asked.add('$demoMarker connect');
    if (!link.allows) throw const FormatException('the PC did not allow it');
  }
}
