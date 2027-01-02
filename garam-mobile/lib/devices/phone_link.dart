/// Linking, the device list and the PCs by the phone's own camera, keys
/// and clock.
library;

import 'dart:io';
import 'dart:ui';

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart' hide SendButton;
import 'package:shared_preferences/shared_preferences.dart';

import '../auth/account.dart';
import '../home/hidden_marks.dart';
import '../host/host_port.dart' show SendButton;
import '../host/link/phone_host.dart';
import '../l10n/app_localizations.dart';
import '../notices/phone_push.dart';
import 'adding.dart';
import 'devices_port.dart';
import 'joining.dart';
import 'kept_list.dart';
import 'link_port.dart';
import 'new_list.dart';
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
    required this.reason,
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

  /// Why the system asks for the person as a new list is signed.
  final String Function() reason;

  @override
  Future<StartAsk> startAsk() => _joining.startAsk();

  @override
  Future<void> startAnew(String? list) async {
    await _joining.startAnew(reason(), list);
    onLinked();
  }

  @override
  Future<void> checkAnew(String? list) async {
    await _joining.checkAnew(list);
    onLinked();
  }

  @override
  Future<void> giveUp() => _joining.giveUp();

  @override
  Widget scanner(ValueChanged<String> onCode) => PhoneScanner(
    accepts: (text) => isCode(text, byNew: false),
    onCode: onCode,
  );

  @override
  Future<LinkAsk> read(String code, {MyPc? chosen}) async =>
      _Told(await _joining.read(code, chosen: chosen), onLinked);

  @override
  Future<List<MyPc>?> pcs() => _joining.pcs();

  @override
  Future<AskAnswer> ask(MyPc pc) => _joining.ask(pc);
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
  bool get chosen => _ask.chosen;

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
  settle: NewList(
    relay: relay,
    store: store,
    holdsKeys: const PhoneJoiningKeys().holds,
    adoptKeys: const PhoneJoiningKeys().adoptNext,
    discardKeys: const PhoneJoiningKeys().discardNext,
    forgetPeers: forgetPeers,
  ).settle,
  store: store,
  identity: (account) => PhoneKeys(account).identity(),
  destroyKeys: (account) => PhoneKeys(account).destroy(),
  forgetPeers: forgetPeers,
);

/// The most characters of a name the system's prompt is given.
const _longestName = 60;

/// [name] as the system's prompt is given it: hidden characters marked,
/// cut where it is long, and set apart from the words beside it.
String _prompted(String name) {
  var shown = marked(
    name,
    lines: false,
  ).map((piece) => piece.text).join().characters;
  if (shown.length > _longestName) {
    // Both ends: an address is told apart by either.
    shown =
        '${shown.take(_longestName * 2 ~/ 3)}…'
                '${shown.takeLast(_longestName ~/ 3)}'
            .characters;
  }
  // Isolated: a mark in [shown] is all that is left of one that would
  // have ended it.
  return '\u2068$shown\u2069';
}

/// What the system's prompt says as [button] is signed. The name is a
/// word's, so it is shown as the screen of the approval shows it.
String sendReason(Words words, String recipient, SendButton button) {
  final name = seen(recipient).isEmpty
      ? words.recipientNotKnown
      : _prompted(recipient);
  return switch (button) {
    SendButton.allowOnce => words.sendReasonAllow(name),
    SendButton.rejectOnce => words.sendReasonReject(name),
  };
}

/// What the system's prompt says as the device [name] is added. The new
/// device chose its name.
String addReason(Words words, String name) =>
    words.signAddReason(_prompted(name));

/// What it says as the device [name] is removed.
String removeReason(Words words, String name) =>
    words.signRemoveReason(_prompted(name));

/// The PCs of the person signed in to [account].
PhoneHost phoneHost(Account account, {PhonePush? push}) {
  final relay = Relay(account.callApi);
  final follower = _follower(relay, SecureListStore());
  return PhoneHost(
    changes: account,
    session: () => account.session,
    // Nobody is, from the moment a sign-out is pressed.
    signedIn: () => account.leaving ? false : account.signedIn,
    call: account.callApi,
    open: account.openStream,
    follow: follower.follow,
    kept: follower.held,
    connected: relay.connected,
    keys: (
      identity: (id) => PhoneKeys(id).identity(),
      receiving: (id, number) => PhoneKeys(id).receiving(number),
      approval: (id, recipient, button) =>
          PhoneKeys(id).approval(sendReason(_words(), recipient, button)),
    ),
    store: phonePeers(),
    push: push,
  );
}

PhonePush phonePush(Account account) {
  final preferences = SharedPreferencesAsync();
  const key = 'push.choice';
  return PhonePush(
    relay: Relay(account.callApi),
    system: const NativePush(),
    platform: Platform.isIOS ? 'ios' : 'android',
    chosen: () async =>
        PushChoice.values.asNameMap()[await preferences.getString(key)],
    keep: (choice) => choice == null
        ? preferences.remove(key)
        : preferences.setString(key, choice.name),
    language: () => _words().localeName.startsWith('ko') ? 'ko' : 'en',
  );
}

/// What the system shows as it asks for the person before a new list
/// of devices is signed.
String startOverReason() => _words().signStartOverReason;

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
    addReason: (name) => addReason(_words(), name),
    removeReason: (name) => removeReason(_words(), name),
    camera: (onCode) => PhoneScanner(
      accepts: (text) => isCode(text, byNew: true),
      onCode: onCode,
    ),
    confirms: (host) async =>
        (await phonePeers().read(host))?.confirmed ?? const [],
  );
}
