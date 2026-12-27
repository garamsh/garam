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

// Home (b-home). The drawing's talk bar and the header's two buttons are
// not built.
const homeIos = <Drawn>[
  ('title', 16, 63.5, null, 27),
  ('card', 16, 111, 468, 232.1),
  ('card face', 33, 124, 52, 52),
  ('card name', 97, 126.5, null, 24),
  ('card time', 431.8, 128.8, 35.2, 19.5),
  ('card title', 33, 188, null, 25.6),
  ('why', 33, 219.6, null, 46.5),
  ('first choice', 33, 280.1, 212, 48),
  ('second choice', 255, 280.1, 212, 48),
  ('row', 0, 349.1, 500, 62),
  ('row face', 16, 356.1, 48, 48),
  ('row title', 78, 356.3, null, 24.8),
  ('section', 16, 485.6, null, 27),
  ('work', 0, 521.2, 500, 55),
  ('work face', 20, 528.7, 40, 40),
  ('work bar', 100.5, 558.7, 120, 4),
  ('parts', 227.5, 549.8, null, 21.8),
];

const homeAndroid = <Drawn>[
  ('title', 16, 56.5, null, 27),
  ('card', 16, 104, 468, 238.1),
  ('card face', 33, 119, 52, 52),
  ('first choice', 33, 277.1, 212, 48),
  ('row', 0, 348.1, 500, 66),
  ('row face', 16, 357.1, 48, 48),
  ('section', 16, 500.6, null, 27),
  ('work', 0, 536.2, 500, 66),
  ('work face', 20, 549.2, 40, 40),
  ('work bar', 100.5, 579.2, 120, 4),
];

// The message a bot asks leave to send (b-send).
const sendIos = <Drawn>[
  ('face', 20, 115, 52, 52),
  ('title', 20, 185, null, 37.5),
  ('to face', 76.7, 243.5, 30, 30),
  ('to name', 114.7, 246.5, 41.5, 24),
  ('body', 20, 284.5, 460, 160.4),
  ('refuse', 20, 804, 224, 54),
  ('send', 256, 804, 224, 54),
];

const sendAndroid = <Drawn>[
  ('face', 20, 108, 52, 52),
  ('title', 20, 178, null, 37.5),
  ('body', 20, 277.5, 460, 160.4),
  ('refuse', 20, 814, 224, 54),
  ('send', 256, 814, 224, 54),
];

final homeTexts = <(String, double, int, int)>[
  ('card name', 16, 600, _foreground),
  ('card title', 19, 650, _foreground),
  ('why', 15, 400, _muted),
  ('row title', 16.5, 600, _foreground),
  ('section', 18, 650, _foreground),
  ('parts', 14.5, 400, _muted),
];

final sendTexts = <(String, double, int, int)>[
  ('title', 25, 700, _foreground),
  ('to name', 16, 600, _foreground),
];

// Settings (b-settings), without its device rows, which come with a
// linked PC: the security section sits where the first section does.
const settingsIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 48, 64.8, null, 28.5),
  ('section', 0, 111, null, 41),
  ('row', 0, 152, 500, 68),
  ('switch', 434, 171, 50, 30),
  ('name', 16, 162.8, null, 24.8),
];

const settingsAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('row', 0, 145, 500, 68),
  ('switch', 434, 164, 50, 30),
];

final settingsTexts = <(String, double, int, int)>[
  ('title', 19, 650, _foreground),
  ('name', 16.5, 600, _foreground),
  ('note', 14.5, 400, _muted),
];

// Signing in with a password, a wrong one said (b-login-password-wrong).
const passwordIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('name label', 24, 178.1, null, 22.5),
  ('name field', 24, 208.6, 452, 54),
  ('password label', 24, 286.6, null, 22.5),
  ('password field', 24, 317.1, 452, 54),
  ('reveal', 426, 322.1, 44, 44),
  ('refusal', 24, 389.1, null, 22.5),
  ('button', 24, 427.6, 452, 54),
];

const passwordAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('name label', 24, 171.1, null, 22.5),
  ('name field', 24, 201.6, 452, 54),
  ('password label', 24, 279.6, null, 22.5),
  ('password field', 24, 310.1, 452, 54),
  ('reveal', 426, 315.1, 44, 44),
  ('refusal', 24, 382.1, null, 22.5),
  ('button', 24, 420.6, 452, 54),
];

final passwordTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('name label', 15, 600, _foreground),
  ('refusal', 15, 400, argb(0.5, 0.19, 27, 1)),
];

// The first screen with Apple and Google (b-login-apple) and, on
// Android, with a sign-in that did not finish (b-login-expired). The
// drawings' "계정 만들기" is the next screen's and is left out of both, so
// what stands above it is that much lower.
const startIos = <Drawn>[
  ('face', 108, 275.3, 92, 92),
  ('large face', 188, 243.3, 124, 124),
  ('wordmark', null, 397.3, null, 37.5),
  ('apple', 24, 631, 452, 48),
  ('google', 24, 690, 452, 48),
  ('google mark', 133.7, 703, 22, 22),
  ('password', 24, 749, 452, 48),
  ('privacy', 180, 808, 64, 44),
  ('terms', 256, 808, 64, 44),
];

const startAndroid = <Drawn>[
  ('face', 108, 272, 92, 92),
  ('large face', 188, 240, 124, 124),
  ('wordmark', null, 394, null, 37.5),
  ('refusal', null, 631.5, null, 42.5),
  ('google', 24, 686, 452, 54),
  ('password', 24, 752, 452, 54),
  ('privacy', 180, 818, 64, 44),
  ('terms', 256, 818, 64, 44),
];

final startTexts = <(String, double, int, int)>[
  ('google', 16, 600, 0xff1f1f1f),
  ('password', 16, 600, _foreground),
];

// garam not reached (b-login-offline).
const offlineIos = <Drawn>[
  ('wordmark', null, 314.5, null, 37.5),
  ('title', null, 386, null, 62.1),
  ('body', null, 454, null, 46.5),
  ('retry', 24, 798, 452, 54),
];

// The confirmation of age, not yet given (b-age-first-refused).
const ageIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('name', 24, 160.1, null, 24),
  ('row', 24, 202.1, 452, 48),
  ('box', 24, 214.1, 24, 24),
  ('error', 24, 250.1, null, 21),
  ('button', 24, 287.1, 452, 54),
  ('consent', null, 357.1, null, 20.9),
  ('again', null, 390, null, 44),
];

const ageAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('name', 24, 153.1, null, 24),
  ('row', 24, 195.1, 452, 48),
  ('box', 24, 207.1, 24, 24),
  ('error', 24, 243.1, null, 21),
  ('button', 24, 280.1, 452, 54),
  ('consent', null, 350.1, null, 20.9),
  ('again', null, 383, null, 44),
];

final ageTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('error', 14, 400, argb(0.5, 0.19, 27, 1)),
];
