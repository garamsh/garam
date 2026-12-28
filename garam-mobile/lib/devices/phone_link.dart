/// Linking, the device list and the PCs by the phone's own camera, keys
/// and clock.
library;

import 'dart:ui';

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart';

import '../auth/account.dart';
import '../host/link/phone_host.dart';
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
  PhoneLink({
    required ApiCall call,
    required String name,
    required this.onLinked,
  }) : _joining = Joining(
         relay: Relay(call),
         store: SecureListStore(),
         keys: const PhoneJoiningKeys(),
         forgetPeers: forgetPeers,
         name: name,
         now: phoneMoment,
       );

  final Joining _joining;

  /// Told once this phone is in a PC's list.
  final VoidCallback onLinked;

  @override
  Widget scanner(ValueChanged<String> onCode) => PhoneScanner(
    accepts: (text) => isCode(text, byNew: false),
    onCode: onCode,
  );

  @override
  Future<LinkAsk> read(String code) async =>
      _Told(await _joining.read(code), onLinked);
}

class _Told implements LinkAsk {
  _Told(this._ask, this._linked);

  final LinkAsk _ask;
  final VoidCallback _linked;

  @override
  String get name => _ask.name;

  @override
  bool get onPhone => _ask.onPhone;

  @override
  bool get erasesOther => _ask.erasesOther;

  @override
  Future<void> connect() async {
    await _ask.connect();
    _linked();
  }

  @override
  Future<void> cancel() => _ask.cancel();
}

class _PhoneAllowingKeys implements AllowingKeys {
  const _PhoneAllowingKeys();

  @override
  Future<SigningKey> identity(String account) => PhoneKeys(account).identity();

  @override
  Future<SigningKey> approval(String account, String reason) =>
      PhoneKeys(account).approval(reason);
}

/// The words of the phone's language, for what the system itself shows.
Words _words() => lookupWords(
  basicLocaleListResolution(
    PlatformDispatcher.instance.locales,
    Words.supportedLocales,
  ),
);

ListFollower _follower(Relay relay, ListStore store) => ListFollower(
  relay: relay,
  store: store,
  identity: (account) => PhoneKeys(account).identity(),
  destroyKeys: (account) => PhoneKeys(account).destroy(),
  forgetPeers: forgetPeers,
);

/// The PCs of the person signed in to [account].
PhoneHost phoneHost(Account account) {
  final relay = Relay(account.callApi);
  return PhoneHost(
    changes: account,
    session: () => account.session,
    signedIn: () => account.signedIn,
    call: account.callApi,
    open: account.openStream,
    follow: _follower(relay, SecureListStore()).follow,
    connected: relay.connected,
    keys: (
      identity: (id) => PhoneKeys(id).identity(),
      receiving: (id, number) => PhoneKeys(id).receiving(number),
      approval: (id, recipient) =>
          PhoneKeys(id).approval(_words().sendReason(recipient)),
    ),
    store: phonePeers(),
  );
}

/// The device list of the person signed in, over [call].
DevicesPort phoneDevices(ApiCall call) {
  final relay = Relay(call);
  final store = SecureListStore();
  return PhoneDevices(
    relay: relay,
    store: store,
    follow: _follower(relay, store).follow,
    keys: const _PhoneAllowingKeys(),
    tries: SecureTriesStore(),
    now: phoneMoment,
    reason: () => _words().signReason,
    camera: (onCode) => PhoneScanner(
      accepts: (text) => isCode(text, byNew: true),
      onCode: onCode,
    ),
    confirms: (host) async =>
        (await phonePeers().read(host))?.confirmed ?? const [],
  );
}
