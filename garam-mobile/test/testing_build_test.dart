import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// The names of the Android build's secrets, which the test sets to
/// values no log may show.
const _android = [
  'GARAM_UPLOAD_KEYSTORE_BASE64',
  'GARAM_UPLOAD_KEYSTORE_PASSWORD',
  'GARAM_UPLOAD_KEY_ALIAS',
  'GARAM_UPLOAD_KEY_PASSWORD',
  'GARAM_FIREBASE_CONFIG_JSON',
];

void main() {
  final workflow = File('../.github/workflows/mobile-testing.yml')
      .readAsStringSync();

  test('it starts by hand, on dev alone, and keeps nothing', () {
    final triggers = workflow.substring(
      workflow.indexOf('\non:\n'),
      workflow.indexOf('\npermissions:'),
    );
    expect(triggers.trim(), 'on:\n  workflow_dispatch:');
    expect("if: github.ref == 'refs/heads/dev'".allMatches(workflow).length, 2);
    expect('environment: mobile-testing'.allMatches(workflow).length, 2);
    expect(workflow, isNot(contains('upload-artifact')));
    expect(workflow, isNot(contains('actions/cache')));
    expect(workflow, isNot(contains('cache: true')));
    for (final line in workflow.split('\n')) {
      if (line.contains('uses:')) {
        expect(line, matches(r'uses: [^@]+@[0-9a-f]{40} # v'));
      }
    }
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
  });
}
