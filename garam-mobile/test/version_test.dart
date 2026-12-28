import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  final script = File('tool/version.sh').absolute.path;
  late Directory repository;

  Future<void> git(List<String> arguments) async {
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
    ], workingDirectory: repository.path);
    expect(ran.exitCode, 0, reason: '${ran.stderr}');
  }

  Future<ProcessResult> version() =>
      Process.run(script, const [], workingDirectory: repository.path);

  setUp(() async {
    repository = await Directory.systemTemp.createTemp('version');
    await git(['init', '-q']);
    await git(['commit', '-q', '--allow-empty', '-m', 'one']);
  });
  tearDown(() => repository.delete(recursive: true));

  test('the nearest release tag behind HEAD, without its tail', () async {
    await git(['tag', 'v1.0.0-rc.1']);
    await git(['commit', '-q', '--allow-empty', '-m', 'two']);
    await git(['tag', 'v0.1.10-dev.2']);
    await git(['tag', 'other/v9.0.0']);

    expect((await version()).stdout, '0.1.10\n');
  });

  test('a tag that is not behind HEAD is not the app’s', () async {
    await git(['tag', 'v0.1.0']);
    await git(['checkout', '-q', '-b', 'aside']);
    await git(['commit', '-q', '--allow-empty', '-m', 'two']);
    await git(['tag', 'v0.2.0']);
    await git(['checkout', '-q', '-']);

    expect((await version()).stdout, '0.1.0\n');
  });

  test('with no release tag there is no version', () async {
    final ran = await version();

    expect(ran.exitCode, isNot(0));
    expect(ran.stdout, isEmpty);
  });
}
