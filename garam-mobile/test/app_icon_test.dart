import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _set = 'ios/Runner/Assets.xcassets/AppIcon.appiconset';
const _res = 'android/app/src/main/res';

void main() {
  // The dark slot stays filled: an iPhone darkens by itself an icon that
  // gives it none.
  test('the iPhone’s icon is the same in the dark', () {
    final images =
        (jsonDecode(File('$_set/Contents.json').readAsStringSync())
                as Map)['images']
            as List;
    String named(String? luminosity) =>
        images.cast<Map<String, dynamic>>().singleWhere(
              (image) =>
                  (image['appearances'] as List?)?.first['value'] == luminosity,
            )['filename']
            as String;

    expect(
      File('$_set/${named('dark')}').readAsBytesSync(),
      File('$_set/${named(null)}').readAsBytesSync(),
    );
  });

  test('Android holds nothing of the icon for the dark alone', () {
    final night = [
      for (final file in Directory(_res).listSync(recursive: true))
        if (file is File && file.path.contains('-night'))
          if (file.path.contains('ic_launcher') ||
              file.readAsStringSync().contains('name="ic_launcher'))
            file.path,
    ];

    expect(night, isEmpty);
  });
}
