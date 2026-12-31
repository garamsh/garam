import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// A build that keeps what another entry point's left holds a native
/// library without functions it calls, which no test on a computer sees.
void main() {
  test('every build of the Makefile starts without the one before', () {
    final builds = [
      for (final line in File('Makefile').readAsLinesSync())
        if (!line.startsWith('#') && line.contains('flutter build')) line,
    ];

    expect(builds, [
      r'FLUTTER_BUILD := rm -rf .dart_tool/flutter_build && $(RETRY) flutter build',
    ]);
  });
}
