import 'package:flutter_test/flutter_test.dart';

import '../tool/oklch.dart';

void main() {
  test('oklch reads as sRGB, its alpha kept', () {
    expect(argb(1, 0, 0, 1), 0xffffffff);
    expect(argb(0, 0, 0, 1), 0xff000000);
    expect(argb(0.627955, 0.257683, 29.23388, 1), 0xffff0000);
    expect(argb(1, 0, 0, 0.12), 0x1fffffff);
  });

  test('a later stylesheet replaces an earlier colour', () {
    const first = ':root {\n  --primary: oklch(0 0 0);\n}\n';
    const second = ':root {\n  --primary: oklch(1 0 0);\n}\n';
    const dark = '.dark {\n  --primary: oklch(0 0 0);\n}\n';
    expect(themeColours([first, second + dark], ':root'), {
      'primary': 0xffffffff,
    });
  });
}
