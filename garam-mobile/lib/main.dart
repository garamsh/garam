import 'dart:async';
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'app/garam_app.dart';
import 'auth/account.dart';
import 'cards/garam_cards.dart';
import 'chat/garam_org_chats.dart';
import 'comments/garam_comments.dart';
import 'cowork/garam_cowork.dart';
import 'inbox/garam_inbox.dart';
import 'messages/garam_messages.dart';
import 'seats/garam_seats.dart';
import 'tasks/garam_tasks.dart';
import 'auth/device_key.dart';
import 'auth/first_run.dart';
import 'auth/device_lock.dart';
import 'auth/platform_identity.dart';
import 'auth/token_vault.dart';
import 'devices/phone_link.dart';
import 'devices/remote_build.dart';
import 'host/unlinked_host.dart';
import 'settings/licences.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  final account = Account(
    endpoint: builtEndpoint,
    vault: SecureVault(),
    key: HardwareKey(),
    identity: PlatformIdentity(),
    deviceName: Platform.isIOS ? 'iPhone' : 'Android',
    forgetDevice: remoteBuilt ? forgetPhone : null,
    sessionChanged: remoteBuilt ? forgetConfirmed : null,
  );
  unawaited(_open(account));
  registerLicences();
  if (remoteBuilt) registerRemoteLicences();
  final push = remoteBuilt ? phonePush(account) : null;
  final pcs = remoteBuilt ? phoneHost(account, push: push) : null;
  unawaited(pcs?.run());
  final tasks = GaramTasks(account.callApi);
  runApp(
    GaramApp(
      host: pcs ?? const UnlinkedHost(),
      lock: DeviceLock(),
      session: account,
      link: remoteBuilt
          ? PhoneLink(
              call: account.callApi,
              name: account.deviceName,
              onLinked: () => pcs?.wake(),
              reason: startOverReason,
            )
          : null,
      devices: remoteBuilt ? phoneDevices(account.callApi) : null,
      cowork: GaramCowork((method, path) => account.callApi(method, path)),
      notices: push,
      tasks: tasks,
      inbox: GaramInbox(account.callApi),
      seats: GaramSeats(account.callApi),
      comments: GaramComments(account.callApi),
      cards: GaramCards(account.callApi),
      messages: GaramMessages(account.callApi),
      orgChats: GaramOrgChats(
        account.callApi,
        orgs: () async => {
          for (final org in await tasks.orgs()) org.slug: org.name,
        },
        session: () => account.session,
        front: () => switch (WidgetsBinding.instance.lifecycleState) {
          null || AppLifecycleState.resumed => true,
          _ => false,
        },
      ),
    ),
  );
}

Future<void> _open(Account account) {
  final preferences = SharedPreferencesAsync();
  return openAccount(
    account,
    ran: () => preferences.getBool('ran'),
    setRan: () => preferences.setBool('ran', true),
  );
}
