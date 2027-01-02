import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/page_merge.dart';

const _base = '# 포장\n\n- [ ] 단가표\n- [ ] 초안\n\n끝\n';

void main() {
  test('a place only one changed takes that change, without asking', () {
    final mine = _base.replaceFirst('단가표', '단가표 확인');
    final theirs = _base.replaceFirst('# 포장', '# 선물 포장');
    final merge = BodyMerge(_base, mine, theirs);

    expect(merge.clashes, isFalse);
    expect(merge.take(mine: true), mine.replaceFirst('# 포장', '# 선물 포장'));
    expect(merge.take(mine: false), merge.take(mine: true));
  });

  test('nothing changed on one side is the other side byte for byte', () {
    for (final other in [
      '',
      'x',
      'x\n',
      '# 포장\r\n둘',
      '$_base- [ ] 사진\n',
      '| a |\n|---|\n| 1 |\n```\n- x\n```\n',
    ]) {
      expect(BodyMerge(_base, _base, other).take(mine: true), other);
      expect(BodyMerge(_base, other, _base).take(mine: false), other);
    }
  });

  test('a place both changed is asked, and the choice is for it alone', () {
    final mine = _base
        .replaceFirst('단가표', '단가표, 이지민에게')
        .replaceFirst('끝', '내 끝');
    final theirs = _base
        .replaceFirst('단가표', '단가표, 6일까지')
        .replaceFirst('# 포장', '# 선물 포장');
    final merge = BodyMerge(_base, mine, theirs);

    expect(merge.places, [
      (theirs: '- [ ] 단가표, 6일까지', mine: '- [ ] 단가표, 이지민에게'),
    ]);
    const both = '# 선물 포장\n\n- [ ] 단가표, X\n- [ ] 초안\n\n내 끝\n';
    expect(merge.take(mine: true), both.replaceFirst('X', '이지민에게'));
    expect(merge.take(mine: false), both.replaceFirst('X', '6일까지'));
  });

  test('both wrote the same, or both added at the end', () {
    final same = _base.replaceFirst('초안', '보도 자료');
    expect(BodyMerge(_base, same, same).clashes, isFalse);
    expect(BodyMerge(_base, same, same).take(mine: true), same);

    final merge = BodyMerge('a\n', 'a\n나\n', 'a\n남\n');
    expect(merge.places, [(theirs: '남', mine: '나')]);
    expect(merge.take(mine: true), 'a\n나\n');
    expect(merge.take(mine: false), 'a\n남\n');
  });

  test('a line one removed and the other changed is asked', () {
    final merge = BodyMerge('a\nb\nc', 'a\nc', 'a\nB\nc');
    expect(merge.places, [(theirs: 'B', mine: '')]);
    expect(merge.take(mine: true), 'a\nc');
    expect(merge.take(mine: false), 'a\nB\nc');
  });

  test('a line added after a last line without a break keeps lines', () {
    expect(BodyMerge('a\nb', 'A\nb', 'a\nb\nc').take(mine: true), 'A\nb\nc');
    expect(BodyMerge('a', 'a\nb', 'a').take(mine: true), 'a\nb');
  });

  test('a table is one block, never put together from two', () {
    const table = '| a | b |\n|---|---|\n| 1 | 2 |\n';
    final merge = BodyMerge(
      table,
      table.replaceFirst('1', '9'),
      table.replaceFirst('2', '8'),
    );
    expect(merge.clashes, isTrue);
    expect(merge.take(mine: true), table.replaceFirst('1', '9'));
  });

  test('a change of another place is never lost, whichever is chosen', () {
    final random = Random(7);
    for (var run = 0; run < 2000; run++) {
      final lines = List.generate(3 + random.nextInt(12), (i) => '줄 $i');
      final mine = [...lines], theirs = [...lines];
      // Apart by one line at least, so that the two places do not touch.
      final a = random.nextInt(lines.length);
      var b = random.nextInt(lines.length);
      if ((a - b).abs() < 2) b = (a + 2) % lines.length;
      if ((a - b).abs() < 2) continue;
      mine[a] = '내 $a';
      theirs[b] = '남 $b';
      final both = [...lines]
        ..[a] = '내 $a'
        ..[b] = '남 $b';
      final merge = BodyMerge(
        lines.join('\n'),
        mine.join('\n'),
        theirs.join('\n'),
      );
      expect(merge.clashes, isFalse, reason: '$a $b $lines');
      expect(merge.take(mine: true), both.join('\n'));
    }
  });

  test('a body too long to compare is asked about, not guessed', () {
    final long = List.generate(2100, (i) => '$i').join('\n');
    final merge = BodyMerge(
      long,
      'x\n${long.substring(2)}\ny',
      'z\n${long.substring(2)}\nw',
    );
    expect(merge.clashes, isTrue);
  });
}
