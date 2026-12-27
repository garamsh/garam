import 'dart:io';

import 'package:test/test.dart';

/// The folder of the app, which holds this package.
final _app = Directory.current.parent;

final _directive = RegExp(
  r'''^\s*(?:import|export)\s+['"]([^'"]+)['"]''',
  multiLine: true,
);

/// What each Dart file of the app and of this package names, by its path
/// in the app's folder. A build's output is left out.
Map<String, Set<String>> _named() => {
  for (final file in _app.listSync(recursive: true).whereType<File>())
    if (_path(file) case final path
        when path.endsWith('.dart') &&
            !path.startsWith('build/') &&
            !path.contains('.dart_tool/'))
      path: {
        for (final found in _directive.allMatches(file.readAsStringSync()))
          found[1]!,
      },
};

String _path(File file) => file.path.substring(_app.path.length + 1);

/// The files that name something that begins with [start].
Set<String> _naming(String start) => {
  for (final MapEntry(key: path, value: names) in _named().entries)
    if (names.any((name) => name.startsWith(start))) path,
};

void main() {
  test('one file calls BoringSSL, and the tests\' own key', () {
    expect(_named(), contains('lib/main.dart'), reason: 'the app is read');
    expect(_naming('package:boring/'), {
      'remote/lib/src/boringssl.dart',
      'remote/test/software_key.dart',
    });
    expect(
      File('${_app.path}/pubspec.yaml').readAsLinesSync(),
      isNot(contains(matches(r'^\s*boring:'))),
    );
  });

  test('the app sees only what this package exports', () {
    expect(
      _naming('package:garam_remote/src/')
          .where((path) => !path.startsWith('remote/')),
      isEmpty,
    );
  });

  test('this package draws nothing and opens no connection', () {
    final own = {
      for (final MapEntry(key: path, value: names) in _named().entries)
        if (path.startsWith('remote/lib/')) ...names,
    };
    expect(own, contains('dart:typed_data'), reason: 'control');
    expect(
      own.where(
        (name) =>
            name == 'dart:io' ||
            name == 'dart:ui' ||
            name.startsWith('package:flutter') ||
            name.startsWith('package:garam_mobile'),
      ),
      isEmpty,
    );
  });
}
