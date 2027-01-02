import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/password_screen.dart';
import 'package:garam_mobile/auth/start_screen.dart';
import 'package:garam_mobile/chat/chat_list_screen.dart';
import 'package:garam_mobile/chat/chat_screen.dart';
import 'package:garam_mobile/cowork/cowork_screen.dart';
import 'package:garam_mobile/devices/link_confirm_screen.dart';
import 'package:garam_mobile/devices/link_done_screen.dart';
import 'package:garam_mobile/devices/scan_screen.dart';
import 'package:garam_mobile/home/home_screen.dart';
import 'package:garam_mobile/notices/notify_ask_screen.dart';
import 'package:garam_mobile/settings/settings_screen.dart';

import '../demo/scenes.dart';

const _shown = <String, Type>{
  'signin': StartScreen,
  'password': PasswordScreen,
  'signed-in': NotifyAskScreen,
  'home-empty': HomeScreen,
  'chat-empty': ChatListScreen,
  'cowork-empty': CoworkScreen,
  'home': HomeScreen,
  'chats': ChatListScreen,
  'chat': ChatScreen,
  'devices': SettingsScreen,
  'scan': ScanScreen,
  'confirm': LinkConfirmScreen,
  'linked': LinkDoneScreen,
};

void main() {
  test('the simulator takes every scene, in order', () {
    final script = File('tool/simulator-shots.sh').readAsStringSync();
    final listed = RegExp(
      r'for scene in (.*?); do',
      dotAll: true,
    ).firstMatch(script)![1]!;
    expect(
      listed.replaceAll('\\', ' ').trim().split(RegExp(r'\s+')),
      scenes().keys.toList(),
    );
    expect(_shown.keys.toList(), scenes().keys.toList());
  });

  for (final MapEntry(key: name, value: screen) in _shown.entries) {
    testWidgets('the $name scene reaches its screen', (tester) async {
      tester.view.physicalSize = const Size(390, 844);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      tester.platformDispatcher.localesTestValue = const [Locale('ko')];
      addTearDown(tester.platformDispatcher.clearLocalesTestValue);
      final (:app, :steps) = scenes()[name]!();

      await tester.pumpWidget(app);
      // The chats' working bot never settles.
      Future<void> settle() async {
        for (var frame = 0; frame < 10; frame++) {
          await tester.pump(const Duration(milliseconds: 100));
        }
      }

      await settle();
      for (final step in steps) {
        expect(step(), isTrue);
        await settle();
      }

      expect(find.byType(screen), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}
