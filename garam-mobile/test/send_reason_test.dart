import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_link.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';

void main() {
  final words = lookupWords(const Locale('en'));
  String allow(String name) => sendReason(words, name, SendButton.allowOnce);

  test('a name is set apart from the words beside it', () {
    expect(
      allow('sam@example.com'),
      'Confirm it is you to allow the send to \u2068sam@example.com\u2069',
    );
  });

  test('each button is asked for in its own words', () {
    expect(
      sendReason(words, 'Sam', SendButton.rejectOnce),
      'Confirm it is you to refuse the send to \u2068Sam\u2069',
    );
  });

  test('what turns or ends a text is shown, not obeyed', () {
    final said = allow('a\u202Eb\u2069c\nd');

    expect(said, contains('a[U+202E]b[U+2069]c[U+000A]d'));
    expect(said, isNot(contains('\u202E')));
    expect('\u2069'.allMatches(said), hasLength(1));
  });

  for (final name in ['', '  ', '\u200B\u202E']) {
    test('a name of ${name.length} characters that shows nothing', () {
      expect(
        allow(name),
        'Confirm it is you to allow the send to Recipient not known',
      );
    });
  }

  test('a long name keeps both its ends', () {
    final said = allow('${'a' * 200}@example.com');

    expect(said.length, lessThan(120));
    expect(said, contains('\u2068${'a' * 40}…'));
    expect(said, endsWith('@example.com\u2069'));
  });

  test("a device's prompt says what is done before its name", () {
    expect(
      addReason(words, 'Sam\u202E'),
      'Add a device: \u2068Sam[U+202E]\u2069',
    );
    expect(removeReason(words, 'Sam'), 'Remove a device: \u2068Sam\u2069');
    final korean = lookupWords(const Locale('ko'));
    expect(addReason(korean, 'a' * 64), startsWith('기기 더하기: '));
    expect(removeReason(korean, 'a' * 64), startsWith('기기 빼기: '));
    expect(addReason(words, 'b' * 200).length, lessThan(90));
  });
}
