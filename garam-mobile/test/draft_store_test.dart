import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/draft_store.dart';

import '../demo/fake_shelf.dart';

const _draft = (
  baseTitle: '회의',
  baseBody: '처음',
  version: 3,
  title: '회의',
  body: '처음 더',
);

void main() {
  test('a draft is kept by organization and page, and dropped', () async {
    final store = DraftStore(MemoryShelf());
    await store.slot('a', '1').write(_draft);

    expect(await store.slot('a', '1').read(), _draft);
    expect(await store.slot('b', '1').read(), isNull);
    expect(await store.slot('a', '2').read(), isNull);
    expect(await store.all(), [_draft]);

    await store.slot('a', '1').drop();
    expect(await store.all(), isEmpty);
  });

  test('clearing drops every draft and nothing else', () async {
    final shelf = MemoryShelf()..values['session'] = 'kept';
    final store = DraftStore(shelf);
    await store.slot('a', '1').write(_draft);
    await store.slot('b', '2').write(_draft);

    await store.clear();
    expect(shelf.values, {'session': 'kept'});
  });

  test('a slot taken before a clear writes and reads nothing', () async {
    final shelf = MemoryShelf();
    final store = DraftStore(shelf);
    final before = store.slot('a', '1');
    final writing = before.write(_draft);

    final cleared = store.clear();
    await before.write(_draft);
    await writing;
    await cleared;
    expect(shelf.values, isEmpty);

    await store.slot('a', '1').write(_draft);
    expect(await before.read(), isNull);
    await before.drop();
    expect(await store.all(), [_draft]);
  });

  test('changes that come faster than the store end at the latest', () async {
    final shelf = MemoryShelf();
    final store = DraftStore(shelf);
    final slot = store.slot('a', '1');
    for (var i = 0; i < 50; i++) {
      slot.write((
        baseTitle: '회의',
        baseBody: '처음',
        version: 3,
        title: '회의',
        body: '$i',
      )).ignore();
    }
    expect((await slot.read())!.body, '49');
    expect(shelf.writes, lessThan(3));
  });

  test('a write that fails does not stop the next', () async {
    final shelf = MemoryShelf()..failing = true;
    final slot = DraftStore(shelf).slot('a', '1');
    await slot.write(_draft);
    shelf.failing = false;
    await slot.write(_draft);
    expect(await slot.read(), _draft);
  });
}
