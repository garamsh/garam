import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';

/// garam's API by the contract: what is not answered here is a route the
/// server does not have, which answers 404.
class FakeApi {
  final asked = <(String method, Uri path, Object? body)>[];
  final on = <String, (int, Map<String, Object?>) Function(Uri, Object?)>{};

  void answer(String route, Map<String, Object?> body, [int status = 200]) =>
      on[route] = (_, _) => (status, body);

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    final uri = Uri.parse(path);
    asked.add((method, uri, body));
    final route = on['$method ${uri.path}'];
    return route == null ? (404, const <String, Object?>{}) : route(uri, body);
  }

  Iterable<Uri> asksOf(String route) => [
    for (final (method, path, _) in asked)
      if ('$method ${path.path}' == route) path,
  ];
}

/// What is written to the log while the test runs.
List<String> keptLogs() {
  final lines = <String>[];
  final print = debugPrint;
  debugPrint = (message, {wrapWidth}) => lines.add(message ?? '');
  addTearDown(() => debugPrint = print);
  return lines;
}
