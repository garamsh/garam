import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:garam_mobile/devices/link_port.dart';

import 'fake_host.dart';

/// Linking made up: the camera sees what the test hands it.
class FakeLink implements LinkPort {
  FakeLink({
    this.pcName = '샘의 PC',
    this.onPhone = false,
    this.reads = true,
    this.allows = true,
    this.erasesOther = false,
  });

  final String pcName;
  final bool onPhone;
  final bool erasesOther;

  /// Whether the code is read, and whether the PC allows the phone.
  bool reads;
  bool allows;

  /// What was asked, so a test reads it; each says [demoMarker].
  final asked = <String>[];

  /// Where set, the PC's answer waits for it.
  Completer<void>? waits;

  /// Hands the camera a code.
  ValueChanged<String>? see;

  @override
  Widget scanner(ValueChanged<String> onCode) {
    see = onCode;
    return const SizedBox.expand();
  }

  /// How old the sign-in is, so that one more is asked for.
  bool signInOld = false;

  /// What the question before a new list finds.
  bool hasList = true;
  bool listed = false;
  bool unknown = false;

  /// What the next new list fails with, once.
  Exception? startFails;

  @override
  Future<StartAsk> startAsk() async => (
    hasList: hasList,
    erasesOther: erasesOther,
    listed: listed,
    unknown: unknown,
  );

  @override
  Future<void> startAnew() async {
    asked.add('$demoMarker start over');
    await waits?.future;
    if (signInOld) {
      signInOld = false;
      throw SignInTooOld();
    }
    if (startFails case final error?) {
      startFails = null;
      throw error;
    }
    if (!allows) throw const FormatException('the list was not begun');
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
  String get name => link.pcName;

  @override
  bool get onPhone => link.onPhone;

  @override
  bool get erasesOther => link.erasesOther;

  @override
  Future<void> cancel() async => link.asked.add('$demoMarker cancel');

  @override
  Future<void> connect() async {
    link.asked.add('$demoMarker connect');
    await link.waits?.future;
    if (!link.allows) throw const FormatException('the PC did not allow it');
  }
}
