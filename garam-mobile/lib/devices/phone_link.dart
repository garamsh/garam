/// Linking and the device list by the phone's own camera, keys and clock.
library;

import 'dart:ui';

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart';

import '../l10n/app_localizations.dart';
import 'adding.dart';
import 'devices_port.dart';
import 'joining.dart';
import 'kept_list.dart';
import 'link_port.dart';
import 'phone_devices.dart';
import 'phone_joining.dart';
import 'phone_keys.dart';
import 'phone_scanner.dart';
import 'relay.dart';
import 'remote_build.dart';

class PhoneLink implements LinkPort {
  PhoneLink({required ApiCall call, required String name})
    : _joining = Joining(
        relay: Relay(call),
        store: SecureListStore(),
        keys: const PhoneJoiningKeys(),
        forgetPeers: forgetPeers,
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

class _PhoneAllowingKeys implements AllowingKeys {
  const _PhoneAllowingKeys();

  @override
  Future<SigningKey> identity(String account) => PhoneKeys(account).identity();

  @override
  Future<SigningKey> approval(String account, String reason) =>
      PhoneKeys(account).approval(reason);
}

/// The device list of the person signed in, over [call].
DevicesPort phoneDevices(ApiCall call) {
  final relay = Relay(call);
  final store = SecureListStore();
  return PhoneDevices(
    relay: relay,
    store: store,
    follow: ListFollower(
      relay: relay,
      store: store,
      identity: (account) => PhoneKeys(account).identity(),
      destroyKeys: (account) => PhoneKeys(account).destroy(),
      forgetPeers: forgetPeers,
    ).follow,
    keys: const _PhoneAllowingKeys(),
    tries: SecureTriesStore(),
    now: phoneMoment,
    reason: () {
      final shown = basicLocaleListResolution(
        PlatformDispatcher.instance.locales,
        Words.supportedLocales,
      );
      return lookupWords(shown).signReason;
    },
    camera: (onCode) => PhoneScanner(
      accepts: (text) => isCode(text, byNew: true),
      onCode: onCode,
    ),
    confirms: (host) async =>
        (await phonePeers().read(host))?.confirmed ?? const [],
  );
}
