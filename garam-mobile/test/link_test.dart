import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/back_arrow.dart';
import 'package:garam_mobile/design/small_button.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/devices/link_port.dart';
import 'package:garam_mobile/devices/pc_words.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_devices.dart';
import '../demo/fake_link.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';

class _Says extends UnlinkedHost {
  const _Says(this.homes);

  final Stream<Home> homes;

  @override
  Stream<Home> watchHome() => homes;
}

Future<void> open(
  WidgetTester tester,
  FakeLink? link, {
  HostPort host = const UnlinkedHost(),
  FakeSession? session,
  FakeDevices? devices,
  FakeTasks? tasks,
  bool connect = true,
}) async {
  await tester.pumpWidget(
    GaramApp(
      cowork: FakeCowork(),
      host: host,
      lock: FakeLock(on: false),
      session: session ?? FakeSession(),
      link: link,
      devices: devices,
      tasks: tasks,
      locale: const Locale('ko'),
    ),
  );
  await tester.pumpAndSettle();
  // Linking opens only where the person asks for it.
  if (connect && link != null) await press(tester, _connect);
}

Future<void> press(WidgetTester tester, String words) async {
  await tester.ensureVisible(find.text(words).last);
  await tester.tap(find.text(words).last);
  await tester.pumpAndSettle();
}

Future<void> scan(WidgetTester tester, FakeLink link) async {
  await tester.tap(find.text('QR 찍기'));
  await tester.pumpAndSettle();
  link.see!('RD1.code');
  // The camera reads the same code again before the screen is gone.
  link.see!('RD1.code');
  await tester.pumpAndSettle();
}

const _title = '쓰던 PC나 휴대폰에서\nQR을 띄우고 찍어 주세요';
const _connect = 'PC 연결하기';

void main() {
  testWidgets('the status bar shows again after the camera', (tester) async {
    final link = FakeLink();
    await open(tester, link);
    await tester.tap(find.text('QR 찍기'));
    await tester.pumpAndSettle();
    expect(SystemChrome.latestStyle?.statusBarBrightness, Brightness.dark);

    link.see!('RD1.code');
    await tester.pumpAndSettle();

    expect(SystemChrome.latestStyle?.statusBarBrightness, Brightness.light);
    expect(SystemChrome.latestStyle?.statusBarIconBrightness, Brightness.dark);
  });

  testWidgets('a build that cannot link shows none of it', (tester) async {
    await open(tester, null);
    expect(find.text('QR 찍기'), findsNothing);
    expect(find.text(_connect), findsNothing);
    expect(find.text('연결한 PC가 없습니다.'), findsOneWidget);
  });

  for (final (name, link) in [
    ('unlisted', () => FakeLink()),
    ('listed', () => FakeLink()..listed = true),
    (
      'without its approval key',
      () => FakeLink()
        ..listed = true
        ..lostApproval = true,
    ),
  ]) {
    testWidgets('nothing opens by itself for a phone $name', (tester) async {
      final devices = FakeDevices();
      await open(tester, link(), devices: devices, connect: false);

      expect(find.text(_title), findsNothing);
      expect(devices.asked, isEmpty);
      expect(find.text(_connect), findsOneWidget);
    });
  }

  testWidgets('what garam holds is shown with no PC', (tester) async {
    final mine = TaskSummary(
      org: 'o',
      id: 't',
      title: '계약서 보기',
      who: const TaskPerson('샘'),
      requester: const TaskPerson('이지민'),
      orgName: '세움',
      at: DateTime(2027),
      stage: TaskStage.yours,
      inTurn: true,
    );
    final tasks = FakeTasks(
      TaskList(open: [mine], done: const [], openCount: 1, doneCount: 0),
    );
    await open(tester, FakeLink(), tasks: tasks, connect: false);

    expect(find.text('계약서 보기'), findsOneWidget);
    expect(find.text(_connect), findsOneWidget);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('the button says why a PC is connected', (tester) async {
    await open(tester, FakeLink(), connect: false);
    expect(find.text('내 PC의 봇과 이야기하려면 한 번 연결합니다.'), findsOneWidget);
  });

  testWidgets('a phone that is in no list is led to linking', (tester) async {
    await open(tester, FakeLink());
    expect(find.text(_title), findsOneWidget);
  });

  testWidgets('a phone that is in the list is led to adding a PC', (
    tester,
  ) async {
    final devices = FakeDevices();
    await open(tester, FakeLink()..listed = true, devices: devices);

    expect(find.text(_title), findsNothing);
    expect(devices.asked, isNotEmpty);
  });

  testWidgets('a lost approval key is said at home and leads to linking', (
    tester,
  ) async {
    final link = FakeLink()
      ..listed = true
      ..lostApproval = true;
    await open(tester, link, devices: FakeDevices(), connect: false);
    expect(find.textContaining('승인 키가 없어졌습니다'), findsOneWidget);

    await press(tester, _connect);

    expect(find.text(_title), findsOneWidget);
  });

  testWidgets('a new list not heard of is said at home', (tester) async {
    await open(tester, FakeLink()..unknown = true, connect: false);

    expect(find.text('확인하지 못한 새 목록이 있습니다'), findsOneWidget);
    expect(find.text(_title), findsNothing);
  });

  for (final (name, link, says) in [
    (
      'where garam offers no PC',
      () => FakeLink()..off = true,
      '이 계정에서는 아직 PC를 연결할 수 없습니다.',
    ),
    (
      'where nothing was answered',
      () => FakeLink()..deaf = true,
      'garam에 연결하지 못했습니다. 잠시 뒤 다시 눌러 주세요.',
    ),
  ]) {
    testWidgets('the button says why it opens nothing $name', (tester) async {
      await open(tester, link(), devices: FakeDevices(), connect: false);
      expect(find.text(says), findsNothing);
      final before = tester.getRect(find.text(_connect));

      await press(tester, _connect);

      expect(find.text(says), findsOneWidget);
      expect(find.text(_title), findsNothing);
      expect(tester.getRect(find.text(_connect)), before);
    });
  }

  testWidgets('the chat tab leads there too', (tester) async {
    await open(tester, FakeLink(), connect: false);
    await press(tester, '채팅');

    await tester.tap(find.text(_connect).hitTestable());
    await tester.pumpAndSettle();

    expect(find.text(_title), findsOneWidget);
  });

  testWidgets('another list on garam opens no screen by itself', (
    tester,
  ) async {
    final link = FakeLink();
    await open(
      tester,
      link,
      host: _Says(Stream.value(const OtherListHome())),
      connect: false,
    );

    expect(find.textContaining('이 휴대폰의 것과 다릅니다'), findsOneWidget);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('erasing another connection is said before linking', (
    tester,
  ) async {
    const said = '이 휴대폰에 남아 있는 다른 계정의 연결은 지워집니다.';
    for (final erases in [false, true]) {
      final link = FakeLink(erasesOther: erases);
      await tester.pumpWidget(const SizedBox());
      await open(tester, link);
      await scan(tester, link);
      expect(find.text(said), erases ? findsOneWidget : findsNothing);
      expect(link.asked, hasLength(1));
    }
  });

  List<MyPc> twoPcs() => const [
    MyPc(name: '작업실', on: true, device: 'one'),
    MyPc(name: '거실', on: false, device: 'two'),
  ];

  testWidgets('the PCs of the account are named with whether they are on', (
    tester,
  ) async {
    await open(tester, FakeLink()..myPcs = twoPcs(), connect: false);

    expect(find.text('내 PC'), findsOneWidget);
    expect(find.text('작업실'), findsOneWidget);
    expect(find.text('켜져 있음'), findsOneWidget);
    expect(find.text('꺼져 있음'), findsOneWidget);
    // The way without choosing one stays.
    expect(find.text(_connect), findsOneWidget);
    expect(find.bySemanticsLabel('거실 연결'), findsOneWidget);
  });

  testWidgets('many PCs with long names are drawn and pressed', (tester) async {
    final link = FakeLink()
      ..myPcs = [
        for (var i = 0; i < 20; i++)
          MyPc(name: '이름이 아주 긴 작업실 컴퓨터 ' * 5, on: true, device: '$i'),
      ];
    await open(tester, link, connect: false);

    expect(tester.takeException(), isNull);
    final last = find.widgetWithText(SmallButton, '연결').last;
    await tester.ensureVisible(last);
    await tester.pumpAndSettle();
    expect(tester.getSize(last).height, greaterThanOrEqualTo(48));
    await tester.tap(last);
    await tester.pumpAndSettle();
    expect(link.asked, hasLength(1));
  });

  testWidgets('a chosen PC is asked and its code scanned, with no second '
      'question', (tester) async {
    final link = FakeLink()
      ..myPcs = twoPcs()
      ..waits = Completer<void>();
    await open(tester, link, connect: false);

    await tester.tap(find.bySemanticsLabel('작업실 연결'));
    await tester.pumpAndSettle();
    expect(find.text('작업실에 뜬 QR을 찍어 주세요'), findsOneWidget);
    link.see!('RD1.code');
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(find.text('PC에서 허용을 눌러 주세요'), findsOneWidget);
    expect(find.text('샘의 PC에 창이 떠 있습니다.'), findsOneWidget);
    expect(find.text('연결'), findsNothing);
    expect(link.asked.where((one) => one.endsWith(' connect')), hasLength(1));
    link.waits!.complete();
    await tester.pumpAndSettle();
  });

  testWidgets('a chosen PC still asks before another connection is erased', (
    tester,
  ) async {
    final link = FakeLink(erasesOther: true)..myPcs = twoPcs();
    await open(tester, link, connect: false);

    await tester.tap(find.bySemanticsLabel('작업실 연결'));
    await tester.pumpAndSettle();
    link.see!('RD1.code');
    await tester.pumpAndSettle();

    expect(find.text('연결'), findsOneWidget);
    expect(link.asked.where((one) => one.endsWith(' connect')), isEmpty);
  });

  testWidgets('a code of another PC than the chosen one is said', (
    tester,
  ) async {
    final link = FakeLink()
      ..myPcs = twoPcs()
      ..otherPc = true;
    await open(tester, link, connect: false);

    await tester.tap(find.bySemanticsLabel('작업실 연결'));
    await tester.pumpAndSettle();
    link.see!('RD1.code');
    await tester.pumpAndSettle();

    expect(find.text('고른 PC가 아닙니다.'), findsOneWidget);
    expect(link.asked.where((one) => one.endsWith(' connect')), isEmpty);
  });

  for (final (answer, says) in [
    (AskAnswer.locked, 'PC 화면이 잠겨 있습니다. 잠금을 풀고 다시 눌러 주세요.'),
    (AskAnswer.refused, 'PC가 지금은 받지 않습니다. PC 설정의 기기에서 QR을 띄워 주세요.'),
    (AskAnswer.off, 'PC가 꺼져 있거나 garam 앱이 안 켜져 있습니다. 켠 뒤 다시 눌러 주세요.'),
    (AskAnswer.limit, '한 시간에 다섯 번까지 부를 수 있습니다. PC 설정에서 QR을 띄워 주세요.'),
  ]) {
    testWidgets('a PC that answers ${answer.name} is said, with no camera', (
      tester,
    ) async {
      final link = FakeLink()
        ..myPcs = twoPcs()
        ..answer = answer;
      await open(tester, link, connect: false);

      await tester.tap(find.bySemanticsLabel('작업실 연결'));
      await tester.pumpAndSettle();

      expect(find.text(says), findsOneWidget);
      expect(link.see, isNull);
    });
  }

  testWidgets('a PC outside the list is to be added from a device in it', (
    tester,
  ) async {
    final link = FakeLink()
      ..myPcs = const [
        MyPc(name: '작업실', on: true, device: 'one'),
        MyPc(name: '새 PC', on: true, session: 's', outside: true),
      ]
      ..answer = AskAnswer.refused;
    await open(tester, link, connect: false);

    await tester.tap(find.bySemanticsLabel('새 PC 연결'));
    await tester.pumpAndSettle();

    expect(find.textContaining('목록에 있는 기기에서 추가해'), findsOneWidget);
  });

  testWidgets('a code is read once and the PC named before linking', (
    tester,
  ) async {
    final link = FakeLink();
    await open(tester, link);
    await scan(tester, link);
    expect(find.text('샘의 PC와 연결할까요?'), findsOneWidget);
    expect(link.asked, hasLength(1));

    await tester.tap(find.text('연결'));
    await tester.pumpAndSettle();
    expect(find.text('샘의 PC와 연결했습니다'), findsOneWidget);
    await tester.tap(find.text('시작하기'));
    await tester.pumpAndSettle();
    // Led there once: the app is not sent back to it.
    expect(find.text(_title), findsNothing);
    expect(find.text('시작하기'), findsNothing);
  });

  testWidgets('a phone that shows the code is told what to press there', (
    tester,
  ) async {
    final link = FakeLink(pcName: '샘의 Galaxy', onPhone: true);
    await open(tester, link);
    await scan(tester, link);

    expect(find.text('샘의 Galaxy와\n연결할까요?'), findsOneWidget);
    expect(find.text('쓰던 휴대폰에서도 허용을 눌러 주세요.'), findsOneWidget);
    expect(find.text('PC에서도 허용을 눌러 주세요.'), findsNothing);
  });

  testWidgets('cancel links nothing', (tester) async {
    final link = FakeLink();
    await open(tester, link);
    await scan(tester, link);
    await tester.tap(find.text('취소'));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsOneWidget);
    expect(link.asked, [contains(' read '), endsWith(' cancel')]);
    expect(find.textContaining('연결하지 못했습니다'), findsNothing);
  });

  for (final (name, link) in [
    ('a code that is none of garam\'s', FakeLink(reads: false)),
    ('a PC that does not allow it', FakeLink(allows: false)),
  ]) {
    testWidgets('$name is said to have failed', (tester) async {
      await open(tester, link);
      await scan(tester, link);
      if (link.reads) {
        await tester.tap(find.text('연결'));
        await tester.pumpAndSettle();
      }
      expect(tester.takeException(), isA<FormatException>());
      expect(find.text(_title), findsOneWidget);
      expect(find.textContaining('연결하지 못했습니다'), findsOneWidget);
    });
  }

  testWidgets('a PC that answers after the person turned back moves nothing', (
    tester,
  ) async {
    final link = FakeLink()..waits = Completer<void>();
    await open(tester, link);
    await scan(tester, link);
    await tester.tap(find.text('연결'));
    await tester.pump();
    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();
    link.waits!.complete();
    await tester.pumpAndSettle();
    expect(find.text(_title), findsOneWidget);
    expect(find.text('샘의 PC와 연결했습니다'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a connection that turning back ended is not reported', (
    tester,
  ) async {
    final link = FakeLink(allows: false)..waits = Completer<void>();
    await open(tester, link);
    await scan(tester, link);
    await tester.tap(find.text('연결'));
    await tester.pump();
    await tester.tap(find.byType(BackArrow));
    await tester.pumpAndSettle();
    expect(link.asked.last, endsWith(' cancel'));

    link.waits!.complete();
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.textContaining('연결하지 못했습니다'), findsNothing);
  });

  testWidgets('turning back from the camera reads nothing', (tester) async {
    final link = FakeLink();
    await open(tester, link);
    await tester.tap(find.text('QR 찍기'));
    await tester.pumpAndSettle();
    await tester.tap(find.bySemanticsLabel('닫기'));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsOneWidget);
    expect(link.asked, isEmpty);
  });

  test('the particle follows the last sound of a name', () {
    expect(withParticle('샘의 PC'), '와');
    expect(withParticle('사무실 컴퓨터'), '와');
    expect(withParticle('거실'), '과');
  });

  const none = '쓰던 기기가 하나도 없어요';

  testWidgets('a new list is asked about before it is begun', (tester) async {
    final link = FakeLink();
    await open(tester, link);

    await press(tester, none);
    await press(tester, '취소');

    expect(find.text(_title), findsOneWidget);
    expect(link.asked, isEmpty);
  });

  /// A link to an account with no list yet, so nothing is signed in for.
  FakeLink unlisted({bool allows = true}) =>
      FakeLink(allows: allows)..hasList = false;

  testWidgets('a new list leads to adding a PC', (tester) async {
    final link = unlisted();
    final devices = FakeDevices();
    await open(tester, link, devices: devices);

    await press(tester, none);
    await press(tester, '새로 시작');
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
    await press(tester, 'QR 찍기');

    expect(devices.asked, isNotEmpty);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('a lost device is signed out from there', (tester) async {
    await open(tester, unlisted(), devices: FakeDevices());

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, '잃어버린 기기에서 로그아웃');
    expect(find.text('로그인한 기기'), findsOneWidget);
    await tester.tap(find.byType(BackArrow).last);
    await tester.pumpAndSettle();

    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a PC may be added later', (tester) async {
    await open(tester, unlisted(), devices: FakeDevices());

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, '나중에');

    expect(find.text('새 목록을 만들었습니다'), findsNothing);
    expect(find.text(_title), findsNothing);
  });

  testWidgets('a list is replaced only after signing in once more', (
    tester,
  ) async {
    final link = FakeLink();
    await open(tester, link);

    await press(tester, none);
    await press(tester, '새로 시작');
    expect(link.asked, isEmpty);
    await press(tester, 'Google 계정으로 로그인');

    expect(link.asked, hasLength(1));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('an old sign-in signs in again before the list is begun', (
    tester,
  ) async {
    final link = unlisted()..signInOld = true;
    await open(tester, link);

    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    expect(link.asked, hasLength(2));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a list that was not begun is said to have failed', (
    tester,
  ) async {
    await open(tester, unlisted(allows: false));

    await press(tester, none);
    await press(tester, '새로 시작');

    expect(tester.takeException(), isFormatException);
    expect(find.textContaining('새 목록을 만들지 못했습니다'), findsOneWidget);
    expect(find.text('새 목록을 만들었습니다'), findsNothing);
  });

  for (final (name, error, says) in <(String, Exception, String)>[
    ('not heard of', ListUnknown(), '아직 모릅니다'),
    ('begun elsewhere first', ListMoved(), '다른 기기에서'),
    ('without a screen lock', const KeyRefused(KeyRefusal.noLock), '화면 잠금'),
  ]) {
    testWidgets('a list $name is said so', (tester) async {
      final link = unlisted()..startFails = error;
      await open(tester, link);

      await press(tester, none);
      await press(tester, '새로 시작');

      expect(find.textContaining(says), findsOneWidget);
      expect(find.textContaining('만들지 못했습니다'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('a list not heard of is checked again', (tester) async {
    final link = FakeLink()..unknown = true;
    await open(tester, link);

    await press(tester, '다시 확인');
    await press(tester, '다시 확인');

    // Without another sign-in.
    expect(link.asked, hasLength(1));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('after another device came first its way is shown', (
    tester,
  ) async {
    final link = unlisted()..startFails = ListMoved();
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');

    expect(find.text('새로 시작'), findsNothing);
    await press(tester, '그 기기에서 허용받기');

    expect(find.text(_title), findsOneWidget);
    expect(link.asked, hasLength(1));
  });

  testWidgets('a closed prompt is back at the question, saying nothing', (
    tester,
  ) async {
    final link = unlisted()
      ..startFails = const KeyRefused(KeyRefusal.cancelled);
    await open(tester, link);

    await press(tester, none);
    await press(tester, '새로 시작');

    expect(find.text('새로 시작'), findsOneWidget);
    expect(find.textContaining('만들지 못했습니다'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a connection of another account is said to go', (tester) async {
    await open(tester, FakeLink(erasesOther: true));

    await press(tester, none);

    expect(find.textContaining('다른 계정'), findsOneWidget);
  });

  testWidgets('after no answer the same list is checked', (tester) async {
    final link = FakeLink()..startFails = ListUnknown();
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    await press(tester, '다시 확인');

    // Checked, and not begun again nor signed in for again.
    expect(link.asked.map((one) => one.split(' ').skip(1).join(' ')), [
      'start over',
      'check',
    ]);
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a check stays a check once nothing waits', (tester) async {
    // Taken up, or dropped, behind the screen.
    final link = FakeLink()
      ..startFails = ListUnknown()
      ..settled = true;
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    await press(tester, '다시 확인');

    expect(link.asked.last, endsWith('check'));
  });

  testWidgets('one sign-in serves the presses after it', (tester) async {
    final link = FakeLink()
      ..startFails = const KeyRefused(KeyRefusal.cancelled);
    await open(tester, link);
    await press(tester, none);
    await press(tester, '새로 시작');
    await press(tester, 'Google 계정으로 로그인');

    await press(tester, '새로 시작');

    expect(link.asked, hasLength(2));
    expect(find.text('새 목록을 만들었습니다'), findsOneWidget);
  });

  testWidgets('a list not heard of is said, and may be given up', (
    tester,
  ) async {
    final link = FakeLink()
      ..unknown = true
      ..mayGiveUp = true;
    await open(tester, link);
    expect(find.text('확인하지 못한 새 목록이 있습니다'), findsOneWidget);
    expect(find.text(none), findsNothing);

    await press(tester, '그만두기');

    expect(link.asked.single, endsWith('give up'));
    expect(find.text('확인하지 못한 새 목록이 있습니다'), findsNothing);
    expect(find.text(none), findsOneWidget);
  });

  testWidgets('it is not given up where the old list may be gone', (
    tester,
  ) async {
    await open(tester, FakeLink()..unknown = true);

    expect(find.text('다시 확인'), findsOneWidget);
    expect(find.text('그만두기'), findsNothing);
  });
}
