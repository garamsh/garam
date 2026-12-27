// What the approved drawing of the chat list (b-chats) measures when laid
// out 500x900, read from its HTML in a browser: rects as left, top,
// width and height, null where the drawing's box is as wide as the
// screen lets it be.
import '../tool/oklch.dart';

typedef Drawn = (String, double?, double?, double?, double?);

const ios = <Drawn>[
  ('title', 16, 63.5, null, 27),
  ('first row', 0, 107, 500, 70),
  ('face', 16, 118, 48, 48),
  ('state dot', 49, 151, 16, 16),
  ('name', 78, 118.1, null, 24.8),
  ('time', 448.8, 120.8, 35.2, 19.5),
  ('space mark', 78, 145, 18, 18),
  ('preview', 103, 143.1, null, 21.8),
  ('question icon', 103, 215.5, 17, 17),
  ('home tab', 6, 818, 162.7, 52),
  ('chat icon', 238, 823.6, 24, 24),
];

const android = <Drawn>[
  ('title', 16, 56.5, null, 27),
  ('first row', 0, 100, 500, 70),
  ('face', 16, 111, 48, 48),
  ('state dot', 49, 144, 16, 16),
  ('time', 448.8, 113.8, 35.2, 19.5),
  ('space mark', 78, 138, 18, 18),
  ('home tab', 6, 820, 162.7, 52),
];

final _foreground = argb(0.21, 0.006, 260, 1);
final _muted = argb(0.48, 0.012, 260, 1);

/// The text of the drawing: size, weight and colour in the light theme.
final texts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('name', 16.5, 600, _foreground),
  ('time', 13, 400, _muted),
  ('preview', 14.5, 400, _muted),
  ('chat label', 11.5, 650, _foreground),
  ('home label', 11.5, 500, _muted),
];

// The chat with a PC that is off (b-chat-off), from the earlier words
// down to the composer. The drawing's work line, panel, plus and model
// name are not built.
const chatIos = <Drawn>[
  ('header', 0, 47, 500, 64),
  ('back', 4, 56.5, 44, 44),
  ('face', 48, 56.5, 44, 44),
  ('name', 104, 57, null, 23),
  ('earlier bubble', 361.4, 539.7, 122.6, 46.8),
  ('time', 16, 638.8, null, 20.9),
  ('copy', 56.6, 627.3, 44, 44),
  ('last bubble', 252.1, 679.3, 231.9, 46.8),
  ('status', null, 733.1, null, 20.9),
  ('composer', 12, 770, 476, 92),
  ('send', 435, 809, 44, 44),
];

const chatAndroid = <Drawn>[
  ('header', 0, 40, 500, 64),
  ('back', 4, 49.5, 44, 44),
  ('face', 48, 49.5, 44, 44),
  ('earlier bubble', 361.4, 549.7, 122.6, 46.8),
  ('copy', 56.6, 637.3, 44, 44),
  ('last bubble', 252.1, 689.3, 231.9, 46.8),
  ('composer', 12, 780, 476, 92),
  ('send', 435, 819, 44, 44),
];

final chatTexts = <(String, double, int, int)>[
  ('name', 17, 650, _foreground),
  ('second line', 14, 400, _muted),
  ('time', 13.5, 400, _muted),
  ('status', 13.5, 400, _muted),
];
