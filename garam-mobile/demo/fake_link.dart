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
  bool lostApproval = false;
  bool mayGiveUp = false;

  /// Set, nothing is answered of where the phone stands.
  bool deaf = false;

  /// Set, garam offers the account no use of a PC.
  bool off = false;

  /// Set, a new list not heard of was settled before the next look.
  bool settled = false;

  /// What the next new list fails with, once.
  Exception? startFails;

  @override
  Future<StartAsk> startAsk() async {
    if (off) throw RemoteOff();
    if (deaf) throw const FormatException('not answered');
    return (
      hasList: hasList,
      erasesOther: erasesOther,
      listed: listed,
      unknown: unknown,
      list: hasList ? '$demoMarker list' : null,
      lostApproval: lostApproval,
      mayGiveUp: mayGiveUp,
    );
  }

  @override
  Future<void> startAnew(String? list) => _new('start over');

  @override
  Future<void> checkAnew(String? list) => _new('check');

  @override
  Future<void> giveUp() async {
    asked.add('$demoMarker give up');
    unknown = mayGiveUp = false;
  }

  Future<void> _new(String what) async {
    asked.add('$demoMarker $what');
    await waits?.future;
    if (signInOld) {
      signInOld = false;
      throw SignInTooOld();
    }
    if (startFails case final error?) {
      startFails = null;
      if (error is ListUnknown) unknown = !settled;
      throw error;
    }
    if (!allows) throw const FormatException('the list was not begun');
  }

  /// The account's PCs, null where none is asked.
  List<MyPc>? myPcs;

  /// What the next ask of a PC comes to.
  AskAnswer answer = AskAnswer.opened;

  /// Set, the code read is another PC's than the chosen one.
  bool otherPc = false;

  @override
  Future<LinkAsk> read(String code, {MyPc? chosen}) async {
    asked.add('$demoMarker read $code');
    if (!reads) throw const FormatException('no code of garam');
    if (chosen != null && otherPc) throw NotTheChosenPc();
    return _FakeAsk(this, chosen: chosen != null);
  }

  @override
  Future<List<MyPc>?> pcs() async {
    if (off) throw RemoteOff();
    if (deaf) throw const FormatException('not answered');
    return myPcs;
  }

  @override
  Future<AskAnswer> ask(MyPc pc) async {
    asked.add('$demoMarker ask ${pc.name}');
    return answer;
  }
}

class _FakeAsk implements LinkAsk {
  _FakeAsk(this.link, {this.chosen = false});

  final FakeLink link;

  @override
  final bool chosen;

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
