import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

final _directive = RegExp(
  r'''^\s*(?:import|export|part)\s+['"]([^'"]+)['"]''',
  multiLine: true,
);

/// The files of this package that [entry] reaches by its directives.
Set<String> reached(String entry) {
  final root = Directory.current.uri;
  final seen = <String>{};
  final open = [root.resolve(entry)];
  while (open.isNotEmpty) {
    final file = open.removeLast();
    final path = file.path.substring(root.path.length);
    if (!seen.add(path)) continue;
    final source = File.fromUri(file).readAsStringSync();
    for (final found in _directive.allMatches(source)) {
      final target = found[1]!;
      const own = 'package:garam_mobile/';
      if (target.startsWith(own)) {
        open.add(root.resolve('lib/${target.substring(own.length)}'));
      } else if (!target.contains(':')) {
        open.add(file.resolve(target));
      }
    }
  }
  return seen;
}

void main() {
  test('the release entry reaches only files of lib/', () {
    final files = reached('lib/main.dart');
    expect(files, contains('lib/chat/chat_list_screen.dart'));
    expect(files.where((path) => !path.startsWith('lib/')), isEmpty);
  });

  test('the walk sees the demo data where an entry uses it', () {
    expect(reached('demo/main.dart'), contains('demo/fake_host.dart'));
  });
}
