import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/cowork/page_edit.dart';
import 'package:garam_mobile/cowork/page_merge.dart';

import '../demo/fake_cowork.dart';

const _org = CoworkOrg(slug: 'shop', name: '가게');
const _start = '처음\n\n가운데\n\n끝';

/// One page as garam keeps it: a change over an older version is put
/// together with what was written since, and refused where both changed
/// one place, or where it has a title.
class _Garam extends FakeCowork {
  final versions = [(title: '제목', body: _start)];
  final sent = <({int version, String? title, String? body})>[];
  CoworkWhy? refusal;
  var canEdit = true;

  /// The next change is taken and its answer does not arrive.
  var lost = false;

  /// Runs while a change is on its way, once.
  void Function()? meanwhile;

  ({String title, String body}) get now => versions.last;

  void others({String? title, String? body}) =>
      versions.add((title: title ?? now.title, body: body ?? now.body));

  @override
  Future<CoworkPage> page(CoworkOrg org, String id) async => CoworkPage(
    entry: CoworkEntry(
      id: id,
      title: now.title,
      kind: CoworkKind.page,
      changedAt: DateTime(2027),
      editor: '박서연',
    ),
    body: now.body,
    version: versions.length,
    canEdit: canEdit,
  );

  @override
  Future<CoworkPage> change(
    CoworkOrg org,
    String id, {
    required int version,
    String? title,
    String? body,
  }) async {
    sent.add((version: version, title: title, body: body));
    await null;
    meanwhile?.call();
    meanwhile = null;
    if (refusal case final why?) throw CoworkRefused(why);
    var next = body;
    if (version != versions.length) {
      if (title != null) throw const CoworkRefused(CoworkWhy.changed);
      final merge = BodyMerge(versions[version - 1].body, body!, now.body);
      if (merge.clashes) throw const CoworkRefused(CoworkWhy.changed);
      next = merge.take(mine: true);
    }
    // As garam, which refuses a change of nothing.
    if ((title ?? now.title) == now.title && (next ?? now.body) == now.body) {
      throw const CoworkRefused(CoworkWhy.changed);
    }
    others(title: title, body: next);
    if (lost) {
      lost = false;
      throw const CoworkRefused(CoworkWhy.offline);
    }
    return page(org, id);
  }
}

Future<(_Garam, PageEdit)> _open() async {
  final garam = _Garam();
  return (garam, PageEdit(garam, _org, await garam.page(_org, 'p')));
}

void _type(PageEdit edit, int block, String words) =>
    edit.write(draft: edit.draft.change(block, text: words));

void main() {
  test('what was not changed is not sent', () async {
    final (garam, edit) = await _open();
    expect(await edit.save(), isTrue);
    expect(garam.sent, isEmpty);
  });

  test('only what changed is sent, over the version read', () async {
    final (garam, edit) = await _open();
    _type(edit, 0, '내 처음');
    expect(edit.state, EditState.unsaved);
    expect(await edit.save(), isTrue);

    expect(garam.sent.single, (version: 1, title: null, body: '내 $_start'));
    expect(edit.state, EditState.saved);
    expect(edit.dirty, isFalse);
    expect(edit.replaced, 0);
  });

  test('what others wrote elsewhere comes in', () async {
    final (garam, edit) = await _open();
    garam.others(body: _start.replaceFirst('끝', '남의 끝'));
    _type(edit, 0, '내 처음');
    expect(await edit.save(), isTrue);

    expect(garam.now.body, '내 처음\n\n가운데\n\n남의 끝');
    expect(edit.draft.write(), garam.now.body);
    expect(edit.replaced, 1);
  });

  test('a place both changed is not saved until it is chosen', () async {
    for (final mine in [true, false]) {
      final (garam, edit) = await _open();
      garam.others(
        body: _start.replaceFirst('처음', '남의 처음').replaceFirst('끝', '남의 끝'),
      );
      _type(edit, 0, '내 처음');
      _type(edit, 2, '내 가운데');
      expect(await edit.save(), isFalse);
      expect(edit.state, EditState.clash);
      expect(edit.clash!.places, [(theirs: '남의 처음', mine: '내 처음')]);
      expect(edit.clash!.editor, '박서연');
      expect(garam.now.body, contains('남의 처음'));

      // Nothing goes while the person has not chosen.
      final sent = garam.sent.length;
      expect(await edit.save(), isFalse);
      expect(garam.sent, hasLength(sent));

      expect(await edit.keep(mine: mine), isTrue);
      expect(garam.now.body, '${mine ? '내' : '남의'} 처음\n\n내 가운데\n\n남의 끝');
      expect(edit.clash, isNull);
    }
  });

  test('a title both changed is asked; the body still goes', () async {
    for (final mine in [true, false]) {
      final (garam, edit) = await _open();
      garam.others(title: '남의 제목');
      edit.write(title: '내 제목');
      _type(edit, 0, '내 처음');
      expect(await edit.save(), isFalse);
      expect(edit.clash!.title, (theirs: '남의 제목', mine: '내 제목'));

      expect(await edit.keep(mine: mine), isTrue);
      expect(garam.now.title, mine ? '내 제목' : '남의 제목');
      expect(garam.now.body, startsWith('내 처음'));
    }
  });

  test('a title only I changed goes over their body', () async {
    final (garam, edit) = await _open();
    garam.others(body: '$_start 남');
    edit.write(title: '내 제목');
    expect(await edit.save(), isTrue);
    expect(garam.now, (title: '내 제목', body: '$_start 남'));
  });

  test('what is typed while a save is on its way is saved too', () async {
    final (garam, edit) = await _open();
    _type(edit, 0, '하나');
    garam.meanwhile = () => _type(edit, 4, '둘');
    expect(await edit.save(), isTrue);

    expect(garam.sent.map((s) => s.version), [1, 2]);
    expect(garam.now.body, '하나\n\n가운데\n\n둘');
    expect(edit.replaced, 0);
  });

  test("others' words in an answer do not drop what was typed", () async {
    final (garam, edit) = await _open();
    garam.others(body: _start.replaceFirst('가운데', '남의 가운데'));
    _type(edit, 0, '하나');
    garam.meanwhile = () => _type(edit, 4, '둘');
    expect(await edit.save(), isTrue);
    expect(garam.now.body, '하나\n\n남의 가운데\n\n둘');
    expect(edit.draft.write(), garam.now.body);
  });

  test('a save whose answer was lost is found saved', () async {
    final (garam, edit) = await _open();
    garam.lost = true;
    _type(edit, 0, '내 처음');
    expect(await edit.save(), isFalse);
    expect(edit.state, EditState.offline);

    expect(await edit.save(), isTrue);
    expect(edit.state, EditState.saved);
    expect(edit.dirty, isFalse);
    expect(garam.versions, hasLength(2));
  });

  test(
    'what is typed after a lost answer is not asked against itself',
    () async {
      for (final elsewhere in [false, true]) {
        final (garam, edit) = await _open();
        if (elsewhere) {
          garam.others(body: _start.replaceFirst('끝', '남의 끝'));
        }
        garam.lost = true;
        _type(edit, 0, '내 처음');
        edit.write(title: '내 제목');
        expect(await edit.save(), isFalse);

        // One more try that does not arrive at all.
        _type(edit, 0, '내 처음 더');
        garam.refusal = CoworkWhy.offline;
        expect(await edit.save(), isFalse);
        garam.refusal = null;

        edit.write(title: '내 제목 더');
        expect(await edit.save(), isTrue, reason: '$elsewhere ${edit.state}');
        expect(garam.now.title, '내 제목 더');
        expect(garam.now.body, '내 처음 더\n\n가운데\n\n${elsewhere ? '남의 끝' : '끝'}');
      }
    },
  );

  test('another’s writing after a lost answer is still asked', () async {
    final (garam, edit) = await _open();
    garam.lost = true;
    _type(edit, 0, '내 처음');
    expect(await edit.save(), isFalse);
    garam.others(body: _start.replaceFirst('처음', '남의 처음'));
    _type(edit, 0, '내 처음 더');
    expect(await edit.save(), isFalse);
    expect(edit.clash!.places, [(theirs: '남의 처음', mine: '내 처음 더')]);
  });

  test('each refusal keeps the words and says where they stand', () async {
    for (final (why, state) in [
      (CoworkWhy.offline, EditState.offline),
      (CoworkWhy.failed, EditState.failed),
      (CoworkWhy.refused, EditState.refused),
      (CoworkWhy.denied, EditState.denied),
      (CoworkWhy.gone, EditState.gone),
    ]) {
      final (garam, edit) = await _open();
      garam.refusal = why;
      _type(edit, 0, '내 처음');
      expect(await edit.save(), isFalse, reason: why.name);
      expect(edit.state, state);
      expect(edit.dirty, isTrue);
      expect(edit.draft.write(), startsWith('내 처음'));

      garam.refusal = null;
      expect(await edit.save(), !edit.closed, reason: why.name);
      expect(garam.sent, hasLength(edit.closed ? 1 : 2));
    }
  });

  test('a person who may no longer write sends no more', () async {
    final (garam, edit) = await _open();
    garam
      ..others(body: '남')
      ..canEdit = false
      ..refusal = CoworkWhy.changed;
    _type(edit, 0, '내 처음');
    expect(await edit.save(), isFalse);
    expect(edit.state, EditState.denied);
    expect(garam.sent, hasLength(1));
  });

  test('a page that keeps changing is given up for now', () async {
    final (garam, edit) = await _open();
    garam.refusal = CoworkWhy.changed;
    _type(edit, 0, '내 처음');
    expect(await edit.save(), isFalse);
    expect(edit.state, EditState.failed);
    expect(garam.sent, hasLength(staleTries + 1));
  });

  test('two saves at once send once', () async {
    final (garam, edit) = await _open();
    _type(edit, 0, '하나');
    final both = await Future.wait([edit.save(), edit.save()]);
    expect(both, [true, true]);
    expect(garam.sent, hasLength(1));
  });

  test('a page let go of sends nothing more', () async {
    final (garam, edit) = await _open();
    _type(edit, 0, '하나');
    garam.meanwhile = () {
      _type(edit, 0, '둘');
      edit.dispose();
    };
    expect(await edit.save(), isFalse);
    expect(garam.sent, hasLength(1));
  });
}
