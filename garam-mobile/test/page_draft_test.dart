import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/page_draft.dart';

/// A line of every block the desktop's editor makes (`BlockType` in
/// `lib/design/src/cowork/port/model.ts`), and what the phone may change.
const _kinds = <String, (String, DraftKind)>{
  'p': ('words **bold** [a](node:p-1) tail', DraftKind.paragraph),
  'h1': ('# One', DraftKind.heading1),
  'h2': ('## Two', DraftKind.heading2),
  'h3': ('### Three', DraftKind.heading3),
  'bullet': ('- item', DraftKind.bullet),
  'number': ('7. seventh', DraftKind.number),
  'todo': ('- [ ] to do', DraftKind.todo),
  'quote': ('> said', DraftKind.kept),
  'divider': ('---', DraftKind.kept),
  'page': ('[Old title](node:p-1)', DraftKind.kept),
  'question': ('[](question:q-1)', DraftKind.kept),
  'task': ('[](task:t-1)', DraftKind.kept),
  'bot': ('<!-- bot loa: sum up -->', DraftKind.kept),
  'canvas': ('<!-- canvas 3 strokes -->', DraftKind.kept),
  'table': ('| a | b |\n|:--|--:|\n| 1 | 2 |', DraftKind.kept),
  'file': ('[r.pdf](file:pc:abc)', DraftKind.kept),
  'note': ('> [!note] keep in mind', DraftKind.kept),
  'columns': ('<!-- columns -->', DraftKind.kept),
  'column': ('<!-- column -->', DraftKind.kept),
  'columnsEnd': ('<!-- /columns -->', DraftKind.kept),
  'collection': ('<!-- collection -->', DraftKind.kept),
  'hidden': ('<!-- bot x -->', DraftKind.kept),
};

final _body = [
  for (final (line, _) in _kinds.values) line,
  '',
  'foo  ',
  'bar',
  '> quoted  ',
  'and on',
  '* star',
  '  - nested',
  '\t- [X] big X',
  '3) three',
  '```ts',
  '- not a list',
  '```',
  'see ![a cat](https://a.b/cat.png)',
  '<details><summary>x</summary></details>',
  '#### four',
  '****',
  ':::unknown',
  'tab\tand\u00a0nbsp   ',
  '한글 ᄒ\u1161ᆫ 😀',
].join('\n');

/// [draft] written is what was read around the block at [at], and
/// [changed] in its place.
void _onlyChanged(PageDraft was, PageDraft now, int at, String changed) {
  final before = [for (final b in was.blocks.take(at)) b.source].join();
  final after = [for (final b in was.blocks.skip(at + 1)) b.source].join();
  expect(now.write(), '$before$changed$after');
}

String _end(String source) => source.endsWith('\r\n')
    ? '\r\n'
    : source.endsWith('\n')
    ? '\n'
    : '';

void main() {
  test('each kind of the desktop editor is read as what it is', () {
    for (final MapEntry(:key, value: (line, kind)) in _kinds.entries) {
      final draft = PageDraft.read('$line\n');
      expect(draft.blocks.single.kind, kind, reason: key);
      expect(draft.write(), '$line\n', reason: key);
    }
  });

  test('a body opened and saved is the same to the byte', () {
    for (final body in [
      '',
      '\n',
      '\n\n\n',
      'a',
      'a\n\n',
      'a\r\nb\r\n',
      'a\r\nb\nc\r',
      'a  \r\nb\r\n',
      '```\nnever closed\n',
      _body,
      '$_body\n',
      '$_body\n\n\n',
      _body.replaceAll('\n', '\r\n'),
    ]) {
      expect(PageDraft.read(body).write(), body);
    }
  });

  test('bodies nobody thought of are saved as they were read', () {
    const pieces = [
      'a', '한', 'ᄒ', ' ', '  ', '\n', '\r\n', '\r', '\t', '- ', '1. ',
      '> ', '# ', '- [ ] ', '---', '```', '|', '<!--', '![', '](node:p)',
      '[x](https://a.b)', '**', '\u2028', //
    ];
    final random = Random(1);
    for (var seed = 0; seed < 3000; seed++) {
      final body = [
        for (var i = 1 + random.nextInt(40); i > 0; i--)
          pieces[random.nextInt(pieces.length)],
      ].join();
      final draft = PageDraft.read(body);
      expect(draft.write(), body);
      for (var at = 0; at < draft.blocks.length; at++) {
        final block = draft.blocks[at];
        if (!block.editable) continue;
        final now = draft.change(at, text: 'z');
        final changed = now.blocks[at].source;
        expect(_end(changed), _end(block.source));
        _onlyChanged(draft, now, at, changed);
      }
    }
  });

  test('a change to one block leaves every other byte', () {
    for (final body in [_body, '$_body\n', _body.replaceAll('\n', '\r\n')]) {
      final draft = PageDraft.read(body);
      var changed = 0;
      for (var at = 0; at < draft.blocks.length; at++) {
        final block = draft.blocks[at];
        if (!block.editable) continue;
        changed++;
        final now = draft.change(at, text: '새 글');
        final source = now.blocks[at].source;
        expect(source, endsWith('새 글${_end(block.source)}'));
        _onlyChanged(draft, now, at, source);
        // The words put back, the block is as it was read.
        expect(now.change(at, text: block.text).write(), body);
      }
      expect(changed, greaterThan(10));
    }
  });

  test('a kept block is neither changed nor removed', () {
    final draft = PageDraft.read('| a |\n|---|\n');
    expect(() => draft.change(0, text: 'x'), throwsStateError);
    expect(() => draft.remove(0), throwsStateError);
    expect(
      () => PageDraft.read('a').change(0, kind: DraftKind.kept),
      throwsArgumentError,
    );
  });

  test('a check is one character, and a list keeps its mark and depth', () {
    String check(String body, bool done) =>
        PageDraft.read(body).change(0, checked: done).write();
    expect(check('  * [ ] a  \r\n', true), '  * [x] a  \r\n');
    expect(check('- [x] a', false), '- [ ] a');
    expect(check('- [X] a', true), '- [X] a');
    expect(PageDraft.read('  * a\n').change(0, text: 'b').write(), '  * b\n');
    expect(
      PageDraft.read('  * a\n').change(0, kind: DraftKind.todo).write(),
      '  - [ ] a\n',
    );
    expect(
      PageDraft.read('  * a\n').change(0, kind: DraftKind.heading2).write(),
      '## a\n',
    );
    expect(
      PageDraft.read('4. a\nb').change(1, kind: DraftKind.number).write(),
      '4. a\n5. b',
    );
  });

  test('a new line takes the depth and the line break around it', () {
    final draft = PageDraft.read('  - [x] a\r\n  b');
    expect(
      draft.insert(1, DraftKind.todo, text: 'c').write(),
      '  - [x] a\r\n  - [ ] c\r\n  b',
    );
    expect(
      draft.insert(2, DraftKind.paragraph, text: 'c').write(),
      '  - [x] a\r\n  b\r\nc',
    );
    expect(draft.insert(0, DraftKind.bullet).write(), '- \r\n${draft.write()}');
    expect(PageDraft.read('').insert(0, DraftKind.paragraph).write(), '\n');
    expect(
      PageDraft.read('a\n').insert(1, DraftKind.bullet, text: 'b').write(),
      'a\n- b\n',
    );
    expect(PageDraft.read('a\nb\nc').remove(1).write(), 'a\nc');
  });

  test('a break typed in a block stays in it, and no other is taken', () {
    PageDraft typed(String words) =>
        PageDraft.read('- a\r\nnext\r\n').change(0, text: words);
    final two = typed('one\ntwo').write();
    expect(two, '- one  \r\ntwo\r\nnext\r\n');
    expect(PageDraft.read(two).blocks.first.text, 'one\ntwo');
    // Spaces left at the end would join the line after.
    expect(typed('one   ').write(), '- one \r\nnext\r\n');
    expect(PageDraft.read('# a\n').change(0, text: 'b\nc').write(), '# b c\n');
  });

  test('Korean being composed is written as it stands each time', () {
    var draft = PageDraft.read('- \n뒤\n');
    for (final words in ['ㅎ', '하', '한', '한 ', '한 ㄱ', '한 글']) {
      draft = draft.change(0, text: words);
      expect(draft.blocks[0].text, words);
      expect(draft.write(), '- $words\n뒤\n');
    }
  });
}
