import 'package:garam_mobile/cowork/draft_store.dart';

/// A store of named values that lasts as long as the app.
class MemoryShelf implements Shelf {
  final values = <String, String>{};
  var writes = 0;
  var failing = false;

  @override
  Future<Map<String, String>> readAll() async => {...values};

  @override
  Future<void> write(String key, String value) async {
    if (failing) throw Exception('key store');
    writes++;
    values[key] = value;
  }

  @override
  Future<void> delete(String key) async => values.remove(key);
}
