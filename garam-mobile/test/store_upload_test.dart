import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// The text of each job of the workflow, by its name.
Map<String, String> _jobs(String workflow) {
  final body = workflow.substring(workflow.indexOf('\njobs:\n') + 7);
  final starts = RegExp(
    r'^  ([a-z-]+):$',
    multiLine: true,
  ).allMatches(body).toList();
  return {
    for (var i = 0; i < starts.length; i++)
      starts[i][1]!: body.substring(
        starts[i].start,
        i + 1 < starts.length ? starts[i + 1].start : body.length,
      ),
  };
}

const _signing = ['android-sign', 'ios-sign'];
const _uploading = ['android-upload', 'ios-upload'];

void main() {
  final workflow = File('../.github/workflows/mobile-store.yml')
      .readAsStringSync();
  // What runs, without what the comments say about it.
  final code = workflow
      .split('\n')
      .where((line) => !line.trimLeft().startsWith('#'))
      .join('\n');
  final jobs = _jobs(code);

  test('it starts on a release tag alone', () {
    final triggers = code.substring(
      code.indexOf('\non:\n'),
      code.indexOf('\npermissions:'),
    );
    expect(
      triggers.trim(),
      'on:\n'
      '  push:\n'
      '    tags:\n'
      "      - 'v[0-9]+.[0-9]+.[0-9]+'\n"
      "      - 'v[0-9]+.[0-9]+.[0-9]+-dev.[0-9]+'\n"
      "      - 'v[0-9]+.[0-9]+.[0-9]+-rc.[0-9]+'",
    );
    for (final trigger in [
      'pull_request',
      'workflow_run',
      'workflow_dispatch',
      'inputs.',
    ]) {
      expect(code, isNot(contains(trigger)), reason: trigger);
    }
  });

  test('a commit is released only where the whole set passed on it', () {
    expect(
      jobs['gate'],
      contains('passed.mjs whole "\$GITHUB_SHA" ci.yml bot-ci.yml'),
    );
    expect(jobs['gate'], contains('tooling/release-version.sh "\$REF_NAME"'));
    for (final name in _signing) {
      expect(jobs[name], contains('needs: gate\n'), reason: name);
    }
  });

  test('the build number is the one mobile-testing counts', () {
    const count =
        r'$(( ($(date -u +%s) - $(date -u -d 2026-01-01 +%s)) / 60 ))';
    expect(jobs['gate'], contains(count));
    expect(
      File('../.github/workflows/mobile-testing.yml').readAsStringSync(),
      contains(count),
    );
    expect(code, isNot(contains('run_number')));
  });

  test('each store is off until its switch is on, and waits for no other', () {
    expect(jobs.keys, [
      'gate',
      'android-sign',
      'android-upload',
      'ios-sign',
      'ios-upload',
    ]);
    expect(
      jobs['android-sign'],
      contains("if: vars.GARAM_STORE_ANDROID == 'on'\n"),
    );
    expect(jobs['ios-sign'], contains("if: vars.GARAM_STORE_IOS == 'on'\n"));
    // An upload is skipped with the job it needs, and has no `if` of
    // its own that could run it past that.
    expect(jobs['android-upload'], contains('needs: [gate, android-sign]\n'));
    expect(jobs['ios-upload'], contains('needs: [gate, ios-sign]\n'));
    for (final name in _uploading) {
      expect(jobs[name], isNot(contains(RegExp(r'^    if:', multiLine: true))));
    }
  });

  test('a store takes the app in its internal testing and nowhere else', () {
    expect('tracks:'.allMatches(code).length, 1);
    expect(jobs['android-upload'], contains('tracks: internal\n'));
    expect(jobs['android-upload'], contains('packageName: sh.garam.mobile\n'));
    expect(
      jobs['android-upload'],
      contains(
        'status: \${{ vars.GARAM_PLAY_APP_IS_DRAFT == \'true\' '
        "&& 'draft' || 'completed' }}\n",
      ),
    );
    final script = File('tool/store-upload-ios.sh')
        .readAsLinesSync()
        .where((line) => !line.startsWith('#'))
        .join('\n');
    for (final word in [
      'production',
      'beta',
      'alpha',
      'external',
      'submi',
      'userFraction',
      'betaGroups',
      'fastlane',
    ]) {
      expect(code, isNot(contains(word)), reason: word);
      expect(script, isNot(contains(word)), reason: word);
    }
  });

  test('signing and uploading hold different secrets', () {
    for (final name in _signing) {
      expect(jobs[name], contains('environment: mobile-testing\n'));
      expect(jobs[name], isNot(contains('APPSTORE_UPLOAD')), reason: name);
      expect(jobs[name], isNot(contains('GARAM_STORE_LOCK_KEY')), reason: name);
      expect(jobs[name], isNot(contains('id-token')), reason: name);
    }
    for (final name in _uploading) {
      expect(jobs[name], contains('environment: mobile-store\n'));
      for (final secret in [
        'APPLE_',
        'secrets.GARAM_UPLOAD',
        'GARAM_FIREBASE',
        'flutter',
        'make ',
        'gradle',
      ]) {
        expect(jobs[name], isNot(contains(secret)), reason: '$name $secret');
      }
    }
    expect('id-token: write'.allMatches(code).length, 1);
    expect(jobs['android-upload'], contains('id-token: write'));
    expect(code, isNot(contains('NOTARY')));
    expect(code, isNot(contains('secrets: inherit')));
    // No Google key: the account is reached by the job's own token.
    expect(code, isNot(contains('credentials_json')));
    expect(code, isNot(contains('serviceAccountJsonPlainText')));
  });

  test('what passes between jobs is locked, for a day, and checked', () {
    expect('actions/upload-artifact@'.allMatches(code).length, 2);
    for (final name in _signing) {
      expect(jobs[name], contains('path: \${{ runner.temp }}/locked/*.cms\n'));
      expect(jobs[name], contains('retention-days: 1\n'));
      expect(
        jobs[name],
        contains('GARAM_LOCK_DIR: \${{ runner.temp }}/locked'),
      );
      expect(
        jobs[name],
        contains('GARAM_LOCK_CERTS: \${{ vars.GARAM_STORE_LOCK_CERT }}'),
      );
    }
    expect(
      jobs['android-upload'],
      contains('SUM: \${{ needs.android-sign.outputs.sum }}'),
    );
    expect(
      jobs['ios-upload'],
      contains('SUM: \${{ needs.ios-sign.outputs.sum }}'),
    );
    expect(code, isNot(contains('actions/cache')));
    expect(code, isNot(contains('cache: true')));
    expect(
      jobs['android-sign'],
      contains('GRADLE_OPTS: -Dorg.gradle.daemon=false'),
    );
  });

  test('every action is pinned by its commit', () {
    for (final line in code.split('\n')) {
      if (line.contains('uses:')) {
        expect(line, matches(r'uses: [^@]+@[0-9a-f]{40} # v'));
      }
    }
  });

  group('the scripts', () {
    late Directory root;

    setUp(() async {
      root = await Directory.systemTemp.createTemp('store');
      await Directory('${root.path}/tool').create();
      await Directory('${root.path}/bin').create();
      await Directory('${root.path}/temp').create();
      for (final name in [
        'lock.sh',
        'unlock.sh',
        'require-env.sh',
        'store-upload-ios.sh',
      ]) {
        await File('tool/$name').copy('${root.path}/tool/$name');
      }
    });
    tearDown(() => root.delete(recursive: true));

    Future<ProcessResult> run(
      String script,
      List<String> arguments,
      Map<String, String> set,
    ) => Process.run(
      '${root.path}/tool/$script',
      arguments,
      environment: {
        'PATH': '${root.path}/bin:${Platform.environment['PATH']}',
        'RUNNER_TEMP': '${root.path}/temp',
        ...set,
      },
      includeParentEnvironment: false,
    );

    /// An xcrun that writes down what it was given and does [then].
    Future<void> xcrun(String then) async {
      await File('${root.path}/bin/xcrun').writeAsString(
        '#!/bin/sh\n'
        'echo "\$@" >"${root.path}/arguments"\n'
        'cat "\$API_PRIVATE_KEYS_DIR"/*.p8 >"${root.path}/given"\n'
        'env >"${root.path}/environment"\n'
        '$then\n',
      );
      await Process.run('chmod', ['+x', '${root.path}/bin/xcrun']);
    }

    const keys = {
      'APPSTORE_UPLOAD_KEY_P8': 'the-private-key',
      'APPSTORE_UPLOAD_KEY_ID': 'KEYID',
      'APPSTORE_UPLOAD_ISSUER_ID': 'issuer',
    };

    test('with no key nothing is uploaded, and no value is said', () async {
      await xcrun('exit 0');
      await File('${root.path}/app.ipa').writeAsString('app');

      final ran = await run(
        'store-upload-ios.sh',
        ['${root.path}/app.ipa'],
        {'APPSTORE_UPLOAD_KEY_ID': 'a value'},
      );

      expect(ran.exitCode, isNot(0));
      expect(
        ran.stderr,
        'missing: APPSTORE_UPLOAD_KEY_P8 APPSTORE_UPLOAD_ISSUER_ID\n',
      );
      expect(File('${root.path}/arguments').existsSync(), isFalse);

      final opened = await run('unlock.sh', ['a', 'b', 'c'], const {});
      expect(opened.exitCode, isNot(0));
      expect(opened.stderr, 'missing: GARAM_STORE_LOCK_KEY\n');
    });

    test('the upload gives altool the key as a file and removes it', () async {
      await xcrun('echo "account of A Holder"');
      await File('${root.path}/app.ipa').writeAsString('app');

      final ran = await run('store-upload-ios.sh', [
        '${root.path}/app.ipa',
      ], keys);

      expect(ran.exitCode, 0, reason: '${ran.stderr}');
      expect(
        File('${root.path}/arguments').readAsStringSync(),
        'altool --upload-app -f ${root.path}/app.ipa -t ios '
        '--apiKey KEYID --apiIssuer issuer\n',
      );
      expect(
        File('${root.path}/given').readAsStringSync(),
        'the-private-key\n',
      );
      expect(
        File('${root.path}/environment').readAsStringSync(),
        isNot(contains('the-private-key')),
      );
      expect(Directory('${root.path}/temp').listSync(), isEmpty);
      expect(ran.stdout, 'store-upload-ios: uploaded to App Store Connect\n');
    });

    test('a failed upload fails, says its errors and keeps no key', () async {
      await xcrun('echo "account of A Holder"; echo "ERROR: refused"; exit 1');
      await File('${root.path}/app.ipa').writeAsString('app');

      final ran = await run('store-upload-ios.sh', [
        '${root.path}/app.ipa',
      ], keys);

      expect(ran.exitCode, isNot(0));
      expect(
        ran.stderr,
        'ERROR: refused\nstore-upload-ios: the upload failed\n',
      );
      expect(ran.stdout, isEmpty);
      expect(Directory('${root.path}/temp').listSync(), isEmpty);
    });

    test('only the file that was signed is opened, by its key', () async {
      Future<(String, String)> pair(String name) async {
        final made = await Process.run('openssl', [
          'req',
          '-x509',
          '-newkey',
          'rsa:2048',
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
        return (
          File('${root.path}/$name.crt').readAsStringSync(),
          File('${root.path}/$name.key').readAsStringSync(),
        );
      }

      final (certificate, key) = await pair('store');
      final (_, other) = await pair('other');
      await File('${root.path}/app').writeAsString('the signed app');
      final locked = await run(
        'lock.sh',
        ['${root.path}/app', '${root.path}/app.cms'],
        {'GARAM_LOCK_CERTS': certificate},
      );
      expect(locked.exitCode, 0, reason: '${locked.stderr}');
      // The line the workflow reads the sum from.
      final sum = RegExp(
        r'^lock: .* holds a file of SHA-256 (.*)$',
        multiLine: true,
      ).firstMatch('${locked.stdout}')![1]!;

      Future<ProcessResult> open(String key, String sum) => run(
        'unlock.sh',
        ['${root.path}/app.cms', '${root.path}/opened', sum],
        {'GARAM_STORE_LOCK_KEY': key},
      );

      for (final (ran, says) in [
        (await open(other, sum), 'was not opened'),
        (await open(key, '0' * 64), 'not the one that was signed'),
        (await open(key, ''), 'no SHA-256'),
      ]) {
        expect(ran.exitCode, isNot(0), reason: says);
        expect(ran.stderr, contains(says));
        expect(File('${root.path}/opened').existsSync(), isFalse);
        expect(Directory('${root.path}/temp').listSync(), isEmpty);
      }

      final ran = await open(key, sum);
      expect(ran.exitCode, 0, reason: '${ran.stderr}');
      expect(File('${root.path}/opened').readAsStringSync(), 'the signed app');
      expect(Directory('${root.path}/temp').listSync(), isEmpty);
    });
  });
}
