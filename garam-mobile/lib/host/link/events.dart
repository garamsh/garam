/// The events of a `text/event-stream`.
library;

import 'dart:async';
import 'dart:convert';

typedef ServerEvent = ({String name, String data});

/// Longer than the longest envelope garam takes, written as one event.
const _longest = 256 * 1024;

/// The events of [bytes] in their order. It fails where nothing comes for
/// [quiet], comment lines included, and where an event is longer than any
/// that is sent. Cancelling it cancels [bytes] at once.
Stream<ServerEvent> serverEvents(
  Stream<List<int>> bytes, {
  required Duration quiet,
}) {
  var name = '';
  final data = StringBuffer();
  var held = 0;
  final line = <int>[];

  void take(EventSink<ServerEvent> events) {
    if (line.isNotEmpty && line.last == 0x0d) line.removeLast();
    final text = utf8.decode(line);
    line.clear();
    if (text.isEmpty) {
      if (data.isNotEmpty) events.add((name: name, data: data.toString()));
      name = '';
      data.clear();
      held = 0;
      return;
    }
    final colon = text.indexOf(':');
    final field = colon < 0 ? text : text.substring(0, colon);
    var value = colon < 0 ? '' : text.substring(colon + 1);
    if (value.startsWith(' ')) value = value.substring(1);
    switch (field) {
      case 'event':
        name = value;
      case 'data':
        if (data.isNotEmpty) data.write('\n');
        data.write(value);
      case '':
        // A comment line, which is no part of an event.
        held -= text.length;
    }
  }

  // Bound rather than transformed with, since what comes from a socket is
  // a stream of a narrower type.
  return StreamTransformer<List<int>, ServerEvent>.fromHandlers(
    handleData: (chunk, events) {
      for (final byte in chunk) {
        if (byte == 0x0a) {
          take(events);
        } else if (++held > _longest) {
          events.addError(const FormatException('event too long'));
          events.close();
          return;
        } else {
          line.add(byte);
        }
      }
    },
  ).bind(bytes.timeout(quiet));
}
