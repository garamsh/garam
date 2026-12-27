import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/link/events.dart';

const _quiet = Duration(milliseconds: 100);

Stream<List<int>> _of(List<String> chunks) =>
    Stream.fromIterable(chunks.map(utf8.encode));

void main() {
  test('events come whole however the bytes are cut', () async {
    final events = await serverEvents(
      _of([
        ': hello\n\neve',
        'nt: list\r\ndata: {"a":\r\ndata: 1}\r',
        '\n\nevent: ready\ndata:{}\n\n',
      ]),
      quiet: _quiet,
    ).toList();

    expect(events, [
      (name: 'list', data: '{"a":\n1}'),
      (name: 'ready', data: '{}'),
    ]);
  });

  test('an event that did not end is not given', () async {
    expect(
      await serverEvents(
        _of(['event: list\ndata: 1\n']),
        quiet: _quiet,
      ).toList(),
      isEmpty,
    );
  });

  test('a stream that says nothing for too long fails', () async {
    final bytes = StreamController<List<int>>();
    addTearDown(bytes.close);

    await expectLater(
      serverEvents(bytes.stream, quiet: _quiet).toList(),
      throwsA(isA<TimeoutException>()),
    );
  });

  test('comment lines keep a stream from failing as quiet', () async {
    final bytes = Stream.periodic(
      _quiet ~/ 2,
      (_) => utf8.encode(': still here\n'),
    ).take(4);

    expect(await serverEvents(bytes, quiet: _quiet).toList(), isEmpty);
  });

  test('an event longer than any that is sent fails the stream', () async {
    final line = 'data: ${'a' * (200 * 1024)}\n';

    await expectLater(
      serverEvents(_of([line, line]), quiet: _quiet).toList(),
      throwsFormatException,
    );
  });

  test('bytes as a socket gives them are read', () async {
    final bytes = Stream<Uint8List>.value(utf8.encode('data: 1\n\n'));

    expect(await serverEvents(bytes, quiet: _quiet).toList(), [
      (name: '', data: '1'),
    ]);
  });

  test('cancelling lets go of a quiet stream at once', () async {
    var cancelled = false;
    final bytes = StreamController<List<int>>(onCancel: () => cancelled = true);

    final events = serverEvents(
      bytes.stream,
      quiet: const Duration(hours: 1),
    ).listen(null);
    await events.cancel();

    expect(cancelled, isTrue);
  });
}
