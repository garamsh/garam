/// Linking by the phone's own camera, keys and clock.
library;

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart';

import 'joining.dart';
import 'kept_list.dart';
import 'link_port.dart';
import 'phone_joining.dart';
import 'phone_scanner.dart';
import 'relay.dart';

class PhoneLink implements LinkPort {
  PhoneLink({required ApiCall call, required String name})
    : _joining = Joining(
        relay: Relay(call),
        store: SecureListStore(),
        keys: const PhoneJoiningKeys(),
        name: name,
        now: phoneMoment,
      );

  final Joining _joining;

  @override
  Widget scanner(ValueChanged<String> onCode) => PhoneScanner(
    accepts: (text) => isCode(text, byNew: false),
    onCode: onCode,
  );

  @override
  Future<LinkAsk> read(String code) => _joining.read(code);
}
