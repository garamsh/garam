import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// The names of the Android build's secrets, which the test sets to
/// values no log may show.
const _android = [
  'GARAM_UPLOAD_KEYSTORE_BASE64',
  'GARAM_UPLOAD_KEYSTORE_PASSWORD',
  'GARAM_UPLOAD_KEY_ALIAS',
  'GARAM_UPLOAD_KEY_PASSWORD',
  'GARAM_UPLOAD_CERT_SHA256',
  'GARAM_FIREBASE_CONFIG_JSON',
];

void main() {
  final workflow = File('../.github/workflows/mobile-testing.yml')
      .readAsStringSync();

  test('it starts by hand, on dev alone, and keeps nothing unasked', () {
    final triggers = workflow.substring(
      workflow.indexOf('\non:\n'),
      workflow.indexOf('\npermissions:'),
    );
    expect(triggers, startsWith('\non:\n  workflow_dispatch:\n    inputs:\n'));
    expect(RegExp(r'^  \S', multiLine: true).allMatches(triggers).length, 1);
    expect(triggers, contains('type: boolean\n        default: false'));
    expect("if: github.ref == 'refs/heads/dev'".allMatches(workflow).length, 2);
    expect('environment: mobile-testing'.allMatches(workflow).length, 2);
    expect(workflow, isNot(contains('actions/cache')));
    expect(workflow, isNot(contains('cache: true')));
    for (final line in workflow.split('\n')) {
      if (line.contains('uses:')) {
        expect(line, matches(r'uses: [^@]+@[0-9a-f]{40} # v'));
      }
    }
  });

  test('only a locked file is uploaded, for a day, and only if asked', () {
    final uploads = workflow.split('uses: actions/upload-artifact@');
    expect(uploads.length, 3);
    for (var i = 1; i < uploads.length; i++) {
      expect(
        uploads[i - 1],
        endsWith('      - if: inputs.keep_locked\n        '),
      );
      final step = uploads[i].split('\n').take(6).join('\n');
      expect(step, contains('path: \${{ runner.temp }}/locked/*.cms\n'));
      expect(step, contains('retention-days: 1\n'));
    }
    expect(
      'GARAM_LOCK_DIR: \${{ inputs.keep_locked &&'.allMatches(workflow).length,
      2,
    );
    expect(workflow, isNot(contains('secrets.GARAM_LOCK')));
  });

  test('both phones take one number that no workflow counts', () {
    expect(workflow, isNot(contains('run_number')));
    expect(workflow, contains('date -u -d 2026-01-01 +%s'));
    expect(
      'NUMBER: \${{ needs.number.outputs.value }}'.allMatches(workflow).length,
      2,
    );
  });

  test('the signed release is started, and its APK is kept nowhere', () {
    expect(workflow, contains('device/launch.sh "\$RUNNER_TEMP/launch.apk"'));
    expect(workflow, contains('run: rm -f "\$RUNNER_TEMP/launch.apk"'));
    expect(
      File('device/launch.sh').readAsStringSync(),
      contains('trap \'rm -f "\$apk"'),
    );
  });

  group('the script', () {
    late Directory root;

    setUp(() async {
      root = await Directory.systemTemp.createTemp('testing');
      await Directory('${root.path}/tool').create();
      await Directory('${root.path}/bin').create();
      await Directory('${root.path}/temp').create();
      for (final name in [
        'require-env.sh',
        'version.sh',
        'testing-android.sh',
        'testing-ios.sh',
      ]) {
        await File('tool/$name').copy('${root.path}/tool/$name');
      }
      // A flutter that says which secret files it was given, and fails.
      await File('${root.path}/bin/flutter').writeAsString(
        '#!/bin/sh\n'
        'cat "\$GARAM_UPLOAD_KEYSTORE" "\$GARAM_FIREBASE_CONFIG" >given\n'
        'exit 1\n',
      );
      await Process.run('chmod', ['+x', '${root.path}/bin/flutter']);
      for (final arguments in [
        ['init', '-q'],
        ['commit', '-q', '--allow-empty', '-m', 'one'],
        ['tag', 'v0.1.0'],
      ]) {
        final ran = await Process.run('git', [
          '-c',
          'user.name=test',
          '-c',
          'user.email=test@example.com',
          '-c',
          'commit.gpgsign=false',
          '-c',
          'tag.gpgsign=false',
          ...arguments,
        ], workingDirectory: root.path);
        expect(ran.exitCode, 0, reason: '${ran.stderr}');
      }
    });
    tearDown(() => root.delete(recursive: true));

    Future<ProcessResult> run(String script, Map<String, String> set) =>
        Process.run(
          '${root.path}/tool/$script',
          const [],
          environment: {
            'PATH': '${root.path}/bin:${Platform.environment['PATH']}',
            'HOME': root.path,
            'RUNNER_TEMP': '${root.path}/temp',
            ...set,
          },
          includeParentEnvironment: false,
        );

    test('names what is missing, and nothing else', () async {
      final ran = await run('testing-android.sh', {
        'NUMBER': '7',
        'GARAM_UPLOAD_KEY_ALIAS': 'a value',
      });

      expect(ran.exitCode, isNot(0));
      expect(
        ran.stderr,
        'missing: ${_android.where((n) => n != 'GARAM_UPLOAD_KEY_ALIAS').join(' ')}\n',
      );
      expect(File('${root.path}/given').existsSync(), isFalse);

      final ios = await run('testing-ios.sh', {'NUMBER': '7'});
      expect(ios.exitCode, isNot(0));
      expect(ios.stderr, startsWith('missing: APPLE_TEAM_ID '));
    });

    test(
      'removes the files it made from secrets when the build fails',
      () async {
        final ran = await run('testing-android.sh', {
          'NUMBER': '7',
          for (final name in _android) name: 'c2VjcmV0',
        });

        expect(ran.exitCode, isNot(0));
        expect(File('${root.path}/given').readAsStringSync(), 'secretc2VjcmV0');
        expect(Directory('${root.path}/temp').listSync(), isEmpty);
        expect('${ran.stdout}${ran.stderr}', isNot(contains('c2VjcmV0')));
      },
    );

    /// Programs standing for the ones of the two builds, each doing only
    /// what the scripts read back.
    Future<void> fake(String name, String body) async {
      await File('${root.path}/bin/$name').writeAsString('#!/bin/sh\n$body\n');
      await Process.run('chmod', ['+x', '${root.path}/bin/$name']);
    }

    Future<ProcessResult> android(String expected) async {
      await fake('flutter', 'exit 0');
      await fake('unzip', 'echo sh.garam.mobile/device-keys');
      await fake('jarsigner', 'echo jar verified.');
      await fake(
        'keytool',
        "echo 'Owner: CN=A Holder'; echo '\t SHA256: AB:CD:0E'",
      );
      return run('testing-android.sh', {
        'NUMBER': '7',
        for (final name in _android) name: 'c2VjcmV0',
        'GARAM_UPLOAD_CERT_SHA256': expected,
      });
    }

    /// A certificate and its key, in [name].crt and [name].key.
    Future<String> certificate(String name, List<String> key) async {
      final made = await Process.run('openssl', [
        'req',
        '-x509',
        ...key,
        '-nodes',
        '-days',
        '2',
        '-subj',
        '/CN=$name',
        '-keyout',
        '${root.path}/$name.key',
        '-out',
        '${root.path}/$name.crt',
      ]);
      expect(made.exitCode, 0, reason: '${made.stderr}');
      return File('${root.path}/$name.crt').readAsStringSync();
    }

    test('a locked file opens with each key and with no other', () async {
      await File('tool/lock.sh').copy('${root.path}/tool/lock.sh');
      final certs = [
        await certificate('pc', ['-newkey', 'rsa:2048']),
        await certificate('mac', [
          '-newkey',
          'ec',
          '-pkeyopt',
          'ec_paramgen_curve:prime256v1',
        ]),
      ];
      await certificate('other', ['-newkey', 'rsa:2048']);
      await File('${root.path}/app').writeAsString('the signed app');

      final ran = await Process.run(
        '${root.path}/tool/lock.sh',
        ['${root.path}/app', '${root.path}/app.cms'],
        environment: {
          'GARAM_LOCK_CERTS': certs.join(),
          'RUNNER_TEMP': '${root.path}/temp',
        },
      );

      expect(ran.exitCode, 0, reason: '${ran.stderr}');
      final sum = await Process.run('sha256sum', ['${root.path}/app']);
      expect(
        ran.stdout,
        'lock: app.cms holds a file of SHA-256 '
        '${(sum.stdout as String).split(' ').first}\n',
      );
      final locked = File('${root.path}/app.cms').readAsBytesSync();
      expect(latin1.decode(locked), isNot(contains('the signed app')));
      for (final (name, opens) in [
        ('pc', true),
        ('mac', true),
        ('other', false),
      ]) {
        final opened = await Process.run('openssl', [
          'cms',
          '-decrypt',
          '-binary',
          '-inform',
          'DER',
          '-in',
          '${root.path}/app.cms',
          '-recip',
          '${root.path}/$name.crt',
          '-inkey',
          '${root.path}/$name.key',
        ]);
        expect(opened.exitCode == 0, opens, reason: name);
        if (opens) expect(opened.stdout, 'the signed app');
      }
      expect(Directory('${root.path}/temp').listSync(), isEmpty);
    });

    test('a build asked to lock with no certificate does not start', () async {
      for (final (script, set) in [
        ('testing-android.sh', {for (final name in _android) name: 'c2VjcmV0'}),
        (
          'testing-ios.sh',
          {
            for (final name in [
              'APPLE_TEAM_ID',
              'APPLE_DIST_CERT_P12_BASE64',
              'APPLE_DIST_CERT_PASSWORD',
              'APPLE_PROFILE_BASE64',
            ])
              name: 'c2VjcmV0',
          },
        ),
      ]) {
        final ran = await run(script, {
          'NUMBER': '7',
          'GARAM_LOCK_DIR': '${root.path}/locked',
          ...set,
        });

        expect(ran.exitCode, isNot(0));
        expect(ran.stderr, 'missing: GARAM_LOCK_CERTS\n');
        expect(File('${root.path}/given').existsSync(), isFalse);
      }
    });

    test('signed is said only of the expected certificate', () async {
      for (final expected in ['AB:CD:0E', 'abcd0e']) {
        final ran = await android(expected);
        expect(ran.exitCode, 0, reason: '${ran.stderr}');
        expect(ran.stdout, 'testing-android: signed 0.1.0 (7)\n');
      }

      final ran = await android('AB:CD:0F');
      expect(ran.exitCode, isNot(0));
      expect(ran.stdout, isEmpty);
      expect('${ran.stderr}', isNot(contains('A Holder')));
    });

    Future<ProcessResult> ios({
      String identities = '1) 0A "Apple Distribution: A Holder (TEAM)"',
      String team = 'TEAM',
      String xcode = 'exit 0',
    }) async {
      await Directory('${root.path}/ios/Flutter').create(recursive: true);
      await fake('uuidgen', 'echo u');
      await fake(
        'security',
        'case \$1 in find-identity) echo \'$identities\' ;; esac',
      );
      await fake('plist', 'echo held');
      await fake('flutter', 'env >"${root.path}/given"');
      await fake(
        'xcodebuild',
        'case "\$*" in *-exportArchive*) eval out=\\\${\$#}; '
            'mkdir -p "\$out"; : >"\$out/a.ipa" ;; *) $xcode ;; esac',
      );
      await fake(
        'unzip',
        'app="\$4/Payload/Runner.app/Frameworks/App.framework"; '
            'mkdir -p "\$app"; echo sh.garam.mobile/device-keys >"\$app/App"',
      );
      await fake(
        'codesign',
        'case \$1 in --display) echo TeamIdentifier=$team >&2 ;; esac',
      );
      return run('testing-ios.sh', {
        'NUMBER': '7',
        'APPLE_TEAM_ID': 'TEAM',
        'APPLE_DIST_CERT_P12_BASE64': 'c2VjcmV0',
        'APPLE_DIST_CERT_PASSWORD': 'c2VjcmV0',
        'APPLE_PROFILE_BASE64': 'c2VjcmV0',
        'PLISTBUDDY': '${root.path}/bin/plist',
      });
    }

    test('the iPhone build is given the team and none of the files', () async {
      final ran = await ios();

      expect(ran.exitCode, 0, reason: '${ran.stderr}');
      expect(ran.stdout, endsWith('testing-ios: signed 0.1.0 (7)\n'));
      final given = File('${root.path}/given').readAsStringSync();
      expect(given, contains('APPLE_TEAM_ID=TEAM'));
      expect(given, isNot(contains('APPLE_DIST_CERT')));
      expect(given, isNot(contains('APPLE_PROFILE_BASE64')));
      expect(Directory('${root.path}/temp').listSync(), isEmpty);
    });

    test('the iPhone build stops at what it cannot vouch for', () async {
      for (final (ran, says) in [
        (await ios(identities: ''), 'no signing identity'),
        (await ios(team: 'OTHER'), 'not signed by the team'),
        (await ios(xcode: 'exit 1'), 'archive failed'),
      ]) {
        expect(ran.exitCode, isNot(0));
        expect(ran.stderr, contains(says));
        expect(ran.stdout, isNot(contains('signed 0.1.0')));
      }
    });
  });
}
