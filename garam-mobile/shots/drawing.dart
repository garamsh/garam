// What the approved drawing of the chat list (b-chats) measures when laid
// out 500x900, read from its HTML in a browser: rects as left, top,
// width and height, null where the drawing's box is as wide as the
// screen lets it be. The screens' titles and the menu's labels are as the
// drawings of 2027-01-02 set them.
import '../tool/oklch.dart';

typedef Drawn = (String, double?, double?, double?, double?);

const ios = <Drawn>[
  ('title', 20, 63.5, null, 26),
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
  ('title', 20, 56.5, null, 26),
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
  ('title', 26, 700, _foreground),
  ('name', 16.5, 600, _foreground),
  ('time', 13, 400, _muted),
  ('preview', 14.5, 400, _muted),
  ('chat label', 12, 650, _foreground),
  ('home label', 12, 500, _muted),
];

// The chat with a PC that is off (b-chat-off), from the earlier words
// down to the composer. The drawing's work line, panel, plus and model
// name are not built.
const chatIos = <Drawn>[
  ('work', 16, 412.1, null, 26),
  ('work time', 94.6, null, null, null),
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
  ('work', 16, 422.1, null, 26),
  ('work time', 94.6, null, null, null),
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
// not built, and its working part is gone (ADR-0496).
const homeIos = <Drawn>[
  ('title', 20, 63.5, null, 26),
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
];

const homeAndroid = <Drawn>[
  ('title', 20, 56.5, null, 26),
  ('card', 16, 104, 468, 238.1),
  ('card face', 33, 119, 52, 52),
  ('first choice', 33, 277.1, 212, 48),
  ('row', 0, 348.1, 500, 66),
  ('row face', 16, 357.1, 48, 48),
];

// The home with what garam holds (center-window/phone-home), heights
// from the first row. The drawing's section has an arrow to a screen
// the phone does not have, so its count is read for its height alone.
const homeNewsIos = <Drawn>[
  ('row', 0, 325.9, 500, 62),
  ('row face', 16, 332.9, 48, 48),
  ('row title', 78, 333, null, 24.8),
  ('row time', 448.8, 335.6, 35.2, 19.5),
  ('row kind', 459.8, 358.4, 24.2, 21),
  ('second row', 0, 387.9, 500, 62),
  ('second kind', 432.1, 420.4, 51.9, 21),
  ('second mark', 110.1, 421.9, 18, 18),
  ('task row', 0, 449.9, 500, 62),
  ('task kind', 432.1, 482.4, 51.9, 21),
  ('section title', 16, 524.4, null, 27),
  ('section count', null, 526.7, 9.4, 22.5),
  ('news row', 0, 559.9, 500, 62),
  ('news title', 78, 567, null, 24.8),
  ('news mark', 122.6, 593.9, 18, 18),
  ('news kind', 459.8, 592.4, 24.2, 21),
  ('second news', 0, 621.9, 500, 62),
];

const homeNewsTexts = <(String, double, int, int)>[
  ('row title', 16.5, 600, 0xff17181b),
  ('row time', 13, 400, 0xff5a5e65),
  ('row kind', 14, 400, 0xff5a5e65),
  ('section title', 18, 650, 0xff17181b),
  ('section count', 15, 400, 0xff5a5e65),
  ('news title', 16.5, 600, 0xff17181b),
  ('news kind', 14, 400, 0xff5a5e65),
];

// The message a bot asks leave to send (b-send).
const sendIos = <Drawn>[
  ('face', 20, 115, 52, 52),
  ('title', 20, 185, null, 37.5),
  ('to face', 76.7, 243.5, 30, 30),
  ('to name', 114.7, 246.5, 41.5, 24),
  ('space mark', 168.2, 249.5, 18, 18),
  ('space', 194.2, 247.6, 25.1, 21.75),
  ('body', 20, 284.5, 460, 160.4),
  ('refuse', 20, 804, 224, 54),
  ('send', 256, 804, 224, 54),
];

const sendAndroid = <Drawn>[
  ('face', 20, 108, 52, 52),
  ('title', 20, 178, null, 37.5),
  ('space mark', 168.2, 242.5, 18, 18),
  ('space', 194.2, 240.6, 25.1, 21.75),
  ('body', 20, 277.5, 460, 160.4),
  ('refuse', 20, 814, 224, 54),
  ('send', 256, 814, 224, 54),
];

final homeTexts = <(String, double, int, int)>[
  ('card name', 16, 600, _foreground),
  ('card title', 19, 650, _foreground),
  ('why', 15, 400, _muted),
  ('row title', 16.5, 600, _foreground),
];

final sendTexts = <(String, double, int, int)>[
  ('title', 25, 700, _foreground),
  ('to name', 16, 600, _foreground),
  ('space', 14.5, 400, _muted),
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

// Resetting a password: asking for the code (b-forgot), the code and
// the new password (b-forgot-code), an account made with a provider
// (b-reset-elsewhere) and the way here (b-login-password).
const forgotIos = <Drawn>[
  ('title', 24, 119, null, 35.1),
  ('email label', 24, 178.1, null, 22.5),
  ('email field', 24, 208.6, 452, 54),
  ('button', 24, 290.6, 452, 54),
  ('back link', 187.8, 352.6, 124.4, 44),
];

const forgotAndroid = <Drawn>[
  ('title', 24, 112, null, 35.1),
  ('email label', 24, 171.1, null, 22.5),
  ('email field', 24, 201.6, 452, 54),
  ('button', 24, 283.6, 452, 54),
  ('back link', 187.8, 345.6, 124.4, 44),
];

/// The line above the button saying other devices are signed out, which
/// the drawing does not have: what is under it sits this much lower.
const _signsOut = 30.2;

const resetIos = <Drawn>[
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, null, 24.8),
  ('sent', 24, 192.9, null, 24),
  ('hint', 24, 220.9, null, 21),
  ('code label', 24, 265.9, null, 22.5),
  ('code field', 24, 296.4, 452, 54),
  ('password label', 24, 374.4, null, 22.5),
  ('password field', 24, 404.9, 452, 54),
  ('button', 24, 515.8 + _signsOut, 452, 54),
  ('again', 24, 577.8 + _signsOut, 70.8, 44),
  ('other', 374.6, 577.8 + _signsOut, 101.4, 44),
];

const resetAndroid = <Drawn>[
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, null, 24.8),
  ('sent', 24, 185.9, null, 24),
  ('hint', 24, 213.9, null, 21),
  ('code label', 24, 258.9, null, 22.5),
  ('code field', 24, 289.4, 452, 54),
  ('password label', 24, 367.4, null, 22.5),
  ('password field', 24, 397.9, 452, 54),
  ('button', 24, 508.8 + _signsOut, 452, 54),
  ('again', 24, 570.8 + _signsOut, 70.8, 44),
  ('other', 374.6, 570.8 + _signsOut, 101.4, 44),
];

const resetElsewhereIos = <Drawn>[
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, null, 24.8),
  ('say', 24, 214.9, null, 24),
  ('provider', 24, 262.9, 452, 48),
];

const resetElsewhereAndroid = <Drawn>[
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, null, 24.8),
  ('say', 24, 207.9, null, 48),
  ('back link', 24, 263.9, 124.4, 44),
];

const forgotLinkIos = <Drawn>[
  ('button', 24, 399.1, 452, 54),
  ('link', 24, 461.1, 132.1, 44),
];

const forgotLinkAndroid = <Drawn>[
  ('button', 24, 392.1, 452, 54),
  ('link', 24, 454.1, 132.1, 44),
];

final forgotTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('email label', 15, 600, _foreground),
];

final resetTexts = <(String, double, int, int)>[
  ('email', 16.5, 600, _foreground),
  ('sent', 16, 400, _foreground),
  ('hint', 14, 400, _muted),
];

// The end of the settings (b-settings-end), scrolled as far as it goes,
// the licences (b-licenses) and one licence (b-license).
const aboutIos = <Drawn>[
  ('section', 0, 605, 500, 41),
  ('terms row', 0, 646, 500, 52),
  ('name', 16, 659.6, null, 24.8),
  ('chevron', 464, 662, 20, 20),
  ('licences row', 0, 750, 500, 52),
  ('version name', 16, 815.6, null, 24.8),
  ('version', 452.6, 816, 31.4, 24),
];

const aboutAndroid = <Drawn>[
  ('section', 0, 615, 500, 41),
  ('terms row', 0, 656, 500, 52),
  ('name', 16, 669.6, null, 24.8),
  ('chevron', 464, 672, 20, 20),
  ('licences row', 0, 760, 500, 52),
  ('version name', 16, 825.6, null, 24.8),
  ('version', 452.6, 826, 31.4, 24),
];

const licencesIos = <Drawn>[
  ('title', 48, 64.8, null, 28.5),
  ('first row', 0, 115, 500, 52),
  ('name', 16, 128.6, null, 24.8),
  ('chevron', 464, 131, 20, 20),
];

const licencesAndroid = <Drawn>[
  ('title', 48, 57.8, null, 28.5),
  ('first row', 0, 108, 500, 52),
  ('name', 16, 121.6, null, 24.8),
  ('chevron', 464, 124, 20, 20),
];

const licenceIos = <Drawn>[
  ('title', 48, 64.8, null, 28.5),
  ('first paragraph', 16, 119, 468, 23),
];

const licenceAndroid = <Drawn>[
  ('title', 48, 57.8, null, 28.5),
  ('first paragraph', 16, 112, 468, 23),
];

final aboutTexts = <(String, double, int, int)>[
  ('name', 16.5, 500, _foreground),
  ('version name', 16.5, 500, _foreground),
  ('version', 16, 400, _muted),
];

final licencesTexts = <(String, double, int, int)>[
  ('title', 19, 650, _foreground),
  ('name', 16.5, 500, _foreground),
];

final licenceTexts = <(String, double, int, int)>[
  ('title', 19, 650, _foreground),
  ('first paragraph', 15, 400, _foreground),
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
// three faces drawn over the wordmark are left off, which puts the
// wordmark in the middle of the room over the buttons. Android's three
// presses of words are 48 high where the drawing has 44.
const startIos = <Drawn>[
  ('wordmark', null, 292.5, null, 37.5),
  ('apple', 24, 576, 452, 48),
  ('google', 24, 635, 452, 48),
  ('google mark', 133.7, 648, 22, 22),
  ('password', 24, 694, 452, 48),
  ('create', 24, 753, 452, 44),
  ('privacy', 180, 808, 64, 44),
  ('terms', 256, 808, 64, 44),
];

const startAndroid = <Drawn>[
  ('wordmark', null, 284.5, null, 37.5),
  ('refusal', null, 567, null, 42.5),
  ('google', 24, 622, 452, 54),
  ('password', 24, 688, 452, 54),
  ('create', 24, 754, 452, 48),
  ('privacy', 180, 814, 64, 48),
  ('terms', 256, 814, 64, 48),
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

// Making an account: under an address with the providers
// (b-register), under a username (b-register-username) and with what was
// refused (b-register-refused).
const registerIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('apple', 24, 166.1, 452, 48),
  ('google', 24, 225.1, 452, 48),
  ('or', 24, 285.1, 452, 21),
  ('name label', 24, 310.1, null, 22.5),
  ('name field', 24, 338.6, 452, 48),
  ('password label', 24, 398.6, null, 22.5),
  ('password field', 24, 427.1, 452, 48),
  ('reveal', 426, 429.1, 44, 44),
  ('nickname label', 24, 487.1, null, 22.5),
  ('nickname field', 24, 515.6, 452, 48),
  ('age row', 24, 569.6, 452, 44),
  ('age box', 24, 579.6, 24, 24),
  ('terms row', 24, 613.6, 452, 44),
  ('terms box', 24, 623.6, 24, 24),
  ('button', 24, 665.6, 452, 50),
  ('again', 24, 717.6, 452, 44),
  ('privacy', null, 761.6, null, null),
];

const registerAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('google', 24, 163.1, 452, 54),
  ('or', 24, 229.1, 452, 21),
  ('name label', 24, 254.1, null, 22.5),
  ('name field', 24, 282.6, 452, 48),
  ('password label', 24, 342.6, null, 22.5),
  ('password field', 24, 371.1, 452, 48),
  ('reveal', 426, 373.1, 44, 44),
  ('nickname label', 24, 431.1, null, 22.5),
  ('nickname field', 24, 459.6, 452, 48),
  ('age row', 24, 513.6, 452, 44),
  ('age box', 24, 523.6, 24, 24),
  ('terms row', 24, 557.6, 452, 44),
  ('terms box', 24, 567.6, 24, 24),
  ('button', 24, 609.6, 452, 50),
  ('again', 24, 661.6, 452, 44),
  ('privacy', null, 705.6, null, null),
];

const registerUsernameIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('apple', 24, 166.1, 452, 48),
  ('google', 24, 225.1, 452, 48),
  ('or', 24, 285.1, 452, 21),
  ('name label', 24, 310.1, null, 22.5),
  ('name field', 24, 338.6, 452, 48),
  ('password label', 24, 398.6, null, 22.5),
  ('password field', 24, 427.1, 452, 48),
  ('reveal', 426, 429.1, 44, 44),
  ('age row', 24, 481.1, 452, 44),
  ('age box', 24, 491.1, 24, 24),
  ('terms row', 24, 525.1, 452, 44),
  ('terms box', 24, 535.1, 24, 24),
  ('button', 24, 577.1, 452, 50),
  ('again', 24, 629.1, 452, 44),
  ('privacy', null, 673.1, null, null),
];

const registerUsernameAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('google', 24, 163.1, 452, 54),
  ('or', 24, 229.1, 452, 21),
  ('name label', 24, 254.1, null, 22.5),
  ('name field', 24, 282.6, 452, 48),
  ('password label', 24, 342.6, null, 22.5),
  ('password field', 24, 371.1, 452, 48),
  ('reveal', 426, 373.1, 44, 44),
  ('age row', 24, 425.1, 452, 44),
  ('age box', 24, 435.1, 24, 24),
  ('terms row', 24, 469.1, 452, 44),
  ('terms box', 24, 479.1, 24, 24),
  ('button', 24, 521.1, 452, 50),
  ('again', 24, 573.1, 452, 44),
  ('privacy', null, 617.1, null, null),
];

const refusedIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('apple', 24, 166.1, 452, 48),
  ('google', 24, 225.1, 452, 48),
  ('or', 24, 285.1, 452, 21),
  ('name label', 24, 310.1, null, 22.5),
  ('name field', 24, 338.6, 452, 48),
  ('name error', 24, 391.6, 452, 21),
  ('password label', 24, 424.6, null, 22.5),
  ('password field', 24, 453.1, 452, 48),
  ('reveal', 426, 455.1, 44, 44),
  ('nickname label', 24, 513.1, null, 22.5),
  ('nickname field', 24, 541.6, 452, 48),
  ('age row', 24, 595.6, 452, 44),
  ('age box', 24, 605.6, 24, 24),
  ('terms row', 24, 639.6, 452, 44),
  ('terms box', 24, 649.6, 24, 24),
  ('terms error', 24, 679.6, 452, 21),
  ('button', 24, 708.6, 452, 50),
  ('again', 24, 760.6, 452, 44),
  ('privacy', null, 804.6, null, null),
];

const refusedAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('google', 24, 163.1, 452, 54),
  ('or', 24, 229.1, 452, 21),
  ('name label', 24, 254.1, null, 22.5),
  ('name field', 24, 282.6, 452, 48),
  ('name error', 24, 335.6, 452, 21),
  ('password label', 24, 368.6, null, 22.5),
  ('password field', 24, 397.1, 452, 48),
  ('reveal', 426, 399.1, 44, 44),
  ('nickname label', 24, 457.1, null, 22.5),
  ('nickname field', 24, 485.6, 452, 48),
  ('age row', 24, 539.6, 452, 44),
  ('age box', 24, 549.6, 24, 24),
  ('terms row', 24, 583.6, 452, 44),
  ('terms box', 24, 593.6, 24, 24),
  ('terms error', 24, 623.6, 452, 21),
  ('button', 24, 652.6, 452, 50),
  ('again', 24, 704.6, 452, 44),
  ('privacy', null, 748.6, null, null),
];

// The code mailed to an address (b-register-code), refused
// (b-register-code-wrong), and the address that has an account
// (b-register-exists).
const codeIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, null, 24.8),
  ('sent', 24, 192.9, null, 24),
  ('code label', 24, 240.9, null, 22.5),
  ('code field', 24, 271.4, 452, 54),
  ('button', 24, 353.4, 452, 54),
  ('resend', 24, 415.4, 70.8, 44),
  ('other email', 374.6, 415.4, 101.4, 44),
];

const codeWrongIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, null, 24.8),
  ('sent', 24, 192.9, null, 24),
  ('code label', 24, 240.9, null, 22.5),
  ('code field', 24, 271.4, 452, 54),
  ('error', 24, 333.4, 452, 21),
  ('button', 24, 382.4, 452, 54),
  ('resend', 24, 444.4, 70.8, 44),
  ('other email', 374.6, 444.4, 101.4, 44),
];

const existsIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, 452, 24.8),
  ('question', 24, 214.9, 452, 48),
  ('button', 24, 290.9, 452, 54),
  ('cancel', 24, 354.9, 452, 54),
];

const codeAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, null, 24.8),
  ('sent', 24, 185.9, null, 24),
  ('code label', 24, 233.9, null, 22.5),
  ('code field', 24, 264.4, 452, 54),
  ('button', 24, 346.4, 452, 54),
  ('resend', 24, 408.4, 70.8, 44),
  ('other email', 374.6, 408.4, 101.4, 44),
];

const codeWrongAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, null, 24.8),
  ('sent', 24, 185.9, null, 24),
  ('code label', 24, 233.9, null, 22.5),
  ('code field', 24, 264.4, 452, 54),
  ('error', 24, 326.4, 452, 21),
  ('button', 24, 375.4, 452, 54),
  ('resend', 24, 437.4, 70.8, 44),
  ('other email', 374.6, 437.4, 101.4, 44),
];

const existsAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, 452, 24.8),
  ('question', 24, 207.9, 452, 48),
  ('button', 24, 283.9, 452, 54),
  ('cancel', 24, 347.9, 452, 54),
];

final registerTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('google', 16, 600, 0xff1f1f1f),
  ('or', 14, 400, _muted),
  ('name label', 15, 600, _foreground),
  ('age words', 16.5, 400, _foreground),
  ('privacy', 14, 400, _muted),
];

final refusedTexts = <(String, double, int, int)>[
  ('name error', 14, 400, argb(0.5, 0.19, 27, 1)),
  ('terms error', 14, 400, argb(0.5, 0.19, 27, 1)),
];

final codeTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('email', 16.5, 600, _foreground),
  ('sent', 16, 400, _foreground),
  ('code label', 15, 600, _foreground),
  ('resend', 15.5, 500, _foreground),
];

final existsTexts = <(String, double, int, int)>[
  ('question', 16, 400, _foreground),
  ('cancel', 16, 600, _foreground),
];

// An address whose accounts were made with a provider
// (b-mailed-elsewhere, b-mailed-elsewhere-apple).
const elsewhereIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, 452, 24.8),
  ('made with', 24, 214.9, 452, 24),
  ('google', 24, 262.9, 452, 48),
  ('separate', 24, 320.9, 452, 54),
];

const elsewhereAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, 452, 24.8),
  ('made with', 24, 207.9, 452, 24),
  ('google', 24, 255.9, 452, 54),
  ('separate', 24, 319.9, 452, 54),
];

const elsewhereAppleIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('email', 24, 168.1, 452, 24.8),
  ('made with', 24, 214.9, 452, 24),
  ('separate', 24, 320.9, 452, 54),
];

const elsewhereAppleAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('email', 24, 161.1, 452, 24.8),
  ('made with', 24, 207.9, 452, 48),
  ('separate', 24, 279.9, 452, 54),
];

final elsewhereTexts = <(String, double, int, int)>[
  ('made with', 16, 400, _foreground),
  ('separate', 16, 600, _foreground),
];

// Linking a phone to a PC (b-qr-*). The first screen is drawn with a way
// to start over under its button, which is not built: the button stands
// its 56px lower, and what is in the middle 28px.
const linkStartIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('screen', 132, 250.2, 236, 154),
  ('says', null, 271.8, null, 15.8),
  ('code', 207, 296.6, 86, 86),
  ('title', null, 458.2, null, 62.1),
  ('line', null, 526.3, null, 46.5),
  ('scan', 24, 742, 452, 54),
  ('none', 24, 808, 452, 44),
];

const linkStartAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('screen', 132, 251.7, 236, 154),
  ('says', null, 273.3, null, 15.8),
  ('code', 207, 298.1, 86, 86),
  ('title', null, 459.7, null, 62.1),
  ('line', null, 527.8, null, 46.5),
  ('scan', 24, 752, 452, 54),
  ('none', 24, 818, 452, 44),
];

const linkConfirmIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('tile', 206, 352.4, 88, 88),
  ('icon', 230, 376.4, 40, 40),
  ('title', null, 466.4, null, 31),
  ('line', null, 503.4, null, 23.3),
  ('cancel', 24, 798, 220, 54),
  ('connect', 256, 798, 220, 54),
];

const linkConfirmAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('tile', 206, 353.9, 88, 88),
  ('icon', 230, 377.9, 40, 40),
  ('title', null, 467.9, null, 31),
  ('line', null, 504.9, null, 23.3),
  ('cancel', 24, 808, 220, 54),
  ('connect', 256, 808, 220, 54),
];

const linkDoneIos = <Drawn>[
  ('side face', 108, 347, 92, 92),
  ('large face', 188, 315, 124, 124),
  ('title', null, 469, null, 31.1),
  ('begin', 24, 798, 452, 54),
];

const linkDoneAndroid = <Drawn>[
  ('side face', 108, 348.5, 92, 92),
  ('large face', 188, 316.5, 124, 124),
  ('title', null, 470.5, null, 31.1),
  ('begin', 24, 808, 452, 54),
];

const linkScanIos = <Drawn>[
  ('close', 4, 57, 44, 44),
  ('frame', 140, 292.3, 220, 220),
  ('aim', null, 783, null, 27),
];

const linkScanAndroid = <Drawn>[
  ('close', 4, 50, 44, 44),
  ('frame', 140, 292.3, 220, 220),
  ('aim', null, 793, null, 27),
];

const _white = 0xffffffff;
final _primaryInk = argb(0.99, 0.003, 264, 1);

final linkStartTexts = <(String, double, int, int)>[
  ('says', 10.5, 650, 0xff17181c),
  ('title', 23, 650, _foreground),
  ('line', 15.5, 400, _muted),
];

final linkConfirmTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('line', 15.5, 400, _muted),
  ('cancel', 16, 600, _foreground),
  ('connect', 16, 600, _primaryInk),
];

final linkDoneTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('begin', 16, 600, _primaryInk),
];

const linkScanTexts = <(String, double, int, int)>[('aim', 18, 600, _white)];

// The devices in the settings (b-settings).
const devicesIos = <Drawn>[
  ('section', 0, 111, 500, 41),
  ('this phone', 0, 152, 500, 68),
  ('pc row', 0, 220, 500, 68),
  ('icon', 16, 242, 24, 24),
  ('name', 54, 230.8, null, 24.8),
  ('says', 54, 255.5, null, 21.8),
  ('remove', 426.1, 232, 57.9, 44),
  ('add row', 0, 356, 500, 56),
  ('plus', 16, 372, 24, 24),
  ('chevron', 464, 374, 20, 20),
  ('security', 0, 412, 500, 41),
];

const devicesAndroid = <Drawn>[
  ('section', 0, 104, 500, 41),
  ('this phone', 0, 145, 500, 68),
  ('pc row', 0, 213, 500, 68),
  ('icon', 16, 235, 24, 24),
  ('name', 54, 223.8, null, 24.8),
  ('says', 54, 248.5, null, 21.8),
  ('remove', 426.1, 225, 57.9, 44),
  ('add row', 0, 349, 500, 56),
  ('plus', 16, 365, 24, 24),
  ('chevron', 464, 367, 20, 20),
  ('security', 0, 405, 500, 41),
];

final devicesTexts = <(String, double, int, int)>[
  ('name', 16.5, 600, _foreground),
  ('says', 14.5, 400, _muted),
];

// A device taken away that the PC has not confirmed (b-settings-removed).
const removedIos = <Drawn>[
  ('warning', 54, 356, 430, 71.3),
  ('warning title', 69, 368, null, 22.5),
  ('warning text', 69, 393.5, null, 21.8),
  ('add row', 0, 435.3, 500, 56),
];

const removedAndroid = <Drawn>[
  ('warning', 54, 349, 430, 71.3),
  ('warning title', 69, 361, null, 22.5),
  ('warning text', 69, 386.5, null, 21.8),
  ('add row', 0, 428.3, 500, 56),
];

final removedTexts = <(String, double, int, int)>[
  ('warning title', 15, 600, _foreground),
  ('warning text', 14.5, 400, _foreground),
];

// Asking before a device is taken away (b-settings-remove).
const sheetIos = <Drawn>[
  ('grab', 231, 593.5, 38, 5),
  ('tile', 220, 620.5, 60, 60),
  ('title', null, 696.5, null, 31.1),
  ('line', null, 733.5, null, 46.5),
  ('cancel', 20, 804, 225, 54),
  ('remove', 255, 804, 225, 54),
];

const sheetAndroid = <Drawn>[
  ('grab', 231, 603.5, 38, 5),
  ('tile', 220, 630.5, 60, 60),
  ('title', null, 706.5, null, 31.1),
  ('line', null, 743.5, null, 46.5),
  ('cancel', 20, 814, 225, 54),
  ('remove', 255, 814, 225, 54),
];

final sheetTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('line', 15.5, 400, _muted),
  ('cancel', 16, 600, _foreground),
];

// Allowing a new PC (b-add-confirm, b-add-done).
const addConfirmIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('tile', 206, 296, 88, 88),
  ('icon', 230, 320, 40, 40),
  ('title', null, 410, null, 62.1),
  ('role', null, 478, null, 23.3),
  ('gives', null, 507.3, null, 46.5),
  ('unasked', null, 559.8, null, 23.3),
  ('cancel', 24, 798, 220, 54),
  ('allow', 256, 798, 220, 54),
];

const addConfirmAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('tile', 206, 297.5, 88, 88),
  ('icon', 230, 321.5, 40, 40),
  ('title', null, 411.5, null, 62.1),
  ('role', null, 479.5, null, 23.3),
  ('gives', null, 508.8, null, 46.5),
  ('unasked', null, 561.3, null, 23.3),
  ('cancel', 24, 808, 220, 54),
  ('allow', 256, 808, 220, 54),
];

const addDoneIos = <Drawn>[
  ('tile', 206, 304.8, 88, 88),
  ('icon', 228, 326.8, 44, 44),
  ('title', null, 418.8, null, 62.1),
  ('then', null, 486.9, null, 23.3),
  ('ok', 24, 798, 452, 54),
];

const addDoneAndroid = <Drawn>[
  ('tile', 206, 306.3, 88, 88),
  ('icon', 228, 328.3, 44, 44),
  ('title', null, 420.3, null, 62.1),
  ('then', null, 488.4, null, 23.3),
  ('ok', 24, 808, 452, 54),
];

final addConfirmTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('role', 15.5, 400, _muted),
  ('gives', 15.5, 400, _muted),
  ('cancel', 16, 600, _foreground),
  ('allow', 16, 600, _primaryInk),
];

final addDoneTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('ok', 16, 600, _primaryInk),
];

// Deleting the account (b-delete-login, b-delete-confirm, b-delete-org,
// b-closing and b-closing-held). The sign-in's Apple button is the
// system's own view and is not measured.

const deleteLoginIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('subtitle', 24, 160.1, null, 24),
  ('google', 20, 751, 460, 48),
  ('password', 20, 810, 460, 48),
];

const deleteConfirmIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('account', 24, 168.1, null, 24.8),
  ('line', 24, 206.9, null, 24.8),
  ('keep', 24, 245.6, null, 24.8),
  ('services', 24, 284.5, null, 24.8),
  ('stays', 24, 323.3, null, 49.6),
  ('pages', 24, 386.9, null, 24.8),
  ('pc', 24, 425.6, null, 24.8),
  ('cancel', 20, 804, 224, 54),
  ('delete', 256, 804, 224, 54),
];

const deleteOrgIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, null, 35.1),
  ('account', 24, 168.1, null, 24.8),
  ('line', 24, 206.9, null, 24.8),
  ('mark', 24, 258.6, 18, 18),
  ('org', 52, 255.3, null, 24.8),
  ('hand over', 24, 297.6, 220, 54),
  ('delete', 256, 297.6, 220, 54),
  ('cancel', 20, 804, 460, 54),
];

const closingIos = <Drawn>[
  ('title', 24, 111, null, 35.1),
  ('account', 24, 152.1, null, 24),
  ('keep', 20, 738, 460, 54),
  ('sign out', 20, 804, 460, 54),
];

const heldIos = <Drawn>[
  ('title', 24, 111, null, 35.1),
  ('account', 24, 152.1, null, 24),
  ('mark', 24, 211.1, 18, 18),
  ('org', 52, 207.7, null, 24.8),
  ('ask', 24, 260.1, null, 24),
  ('keep', 20, 738, 460, 54),
  ('sign out', 20, 804, 460, 54),
];

const deleteLoginAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('subtitle', 24, 153.1, null, 24),
  ('google', 20, 748, 460, 54),
  ('password', 20, 814, 460, 54),
];

const deleteConfirmAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('account', 24, 161.1, null, 24.8),
  ('line', 24, 199.9, null, 24.8),
  ('keep', 24, 238.6, null, 24.8),
  ('services', 24, 277.5, null, 24.8),
  ('stays', 24, 316.3, null, 49.6),
  ('pages', 24, 379.9, null, 24.8),
  ('pc', 24, 418.6, null, 24.8),
  ('cancel', 20, 814, 224, 54),
  ('delete', 256, 814, 224, 54),
];

const deleteOrgAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, null, 35.1),
  ('account', 24, 161.1, null, 24.8),
  ('line', 24, 199.9, null, 24.8),
  ('mark', 24, 251.6, 18, 18),
  ('org', 52, 248.3, null, 24.8),
  ('hand over', 24, 290.6, 220, 54),
  ('delete', 256, 290.6, 220, 54),
  ('cancel', 20, 814, 460, 54),
];

const closingAndroid = <Drawn>[
  ('title', 24, 104, null, 35.1),
  ('account', 24, 145.1, null, 24),
  ('keep', 20, 748, 460, 54),
  ('sign out', 20, 814, 460, 54),
];

const heldAndroid = <Drawn>[
  ('title', 24, 104, null, 35.1),
  ('account', 24, 145.1, null, 24),
  ('mark', 24, 204.1, 18, 18),
  ('org', 52, 200.7, null, 24.8),
  ('ask', 24, 253.1, null, 24),
  ('keep', 20, 748, 460, 54),
  ('sign out', 20, 814, 460, 54),
];

final deleteTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('account', 16.5, 600, _foreground),
  ('line', 16, 400, _foreground),
];

final closingTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('account', 16, 400, _muted),
];

// A chat that holds something read on the PC alone (b-chat-kept).
const keptIos = <Drawn>[
  ('earlier bubble', 293.5, 438.8, 190.5, 46.8),
  ('earlier time', 16, 537.9, null, 20.9),
  ('line', 16, 578.4, 468, 36),
  ('later bubble', 220.4, 630.4, 263.6, 46.8),
  ('later time', 16, 729.5, null, 20.9),
];

const keptAndroid = <Drawn>[
  ('earlier bubble', 293.5, 448.8, 190.5, 46.8),
  ('earlier time', 16, 547.9, null, 20.9),
  ('line', 16, 588.4, 468, 36),
  ('later bubble', 220.4, 640.4, 263.6, 46.8),
  ('later time', 16, 739.5, null, 20.9),
];

final keptTexts = <(String, double, int, int)>[('line', 13.5, 400, _muted)];

// What is added (b-add-kind).
const addKindIos = <Drawn>[
  ('grab', 231, 652, 38, 5),
  ('title', null, 679, null, 31.1),
  ('phone row', 0, 724, 500, 68),
  ('pc row', 0, 792, 500, 68),
  ('pc icon', 16, 814, 24, 24),
  ('pc name', 54, 802.8, null, 24.8),
  ('pc when', 54, 827.5, null, 21.8),
];

const addKindAndroid = <Drawn>[
  ('grab', 231, 662, 38, 5),
  ('title', null, 689, null, 31.1),
  ('phone row', 0, 734, 500, 68),
  ('pc row', 0, 802, 500, 68),
  ('pc icon', 16, 824, 24, 24),
  ('pc name', 54, 812.8, null, 24.8),
];

final addKindTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('pc name', 16.5, 600, _foreground),
  ('pc when', 14.5, 400, _muted),
];

// Allowing a new phone by the code this one shows (b-add-phone-qr,
// b-add-phone-late). The question and the word after it are drawn as for
// a PC.
const addPhoneCodeIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', null, 240.1, null, 31),
  ('how', null, 277.1, null, 46.5),
  ('card', 126, 349.6, 248, 248),
  ('left', null, 615.7, null, 23.3),
  ('cancel', 24, 798, 452, 54),
];

const addPhoneCodeAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', null, 241.6, null, 31),
  ('how', null, 278.6, null, 46.5),
  ('card', 126, 351.1, 248, 248),
  ('left', null, 617.2, null, 23.3),
  ('cancel', 24, 808, 452, 54),
];

final addPhoneCodeTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('how', 15.5, 400, _muted),
  ('left', 15.5, 400, _muted),
  ('cancel', 16, 600, _foreground),
];

const addPhoneLateIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', null, 393.8, null, 62.1),
  ('then', null, 461.9, null, 23.3),
  ('close', 24, 798, 220, 54),
  ('again', 256, 798, 220, 54),
];

const addPhoneLateAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', null, 395.3, null, 62.1),
  ('then', null, 463.4, null, 23.3),
  ('close', 24, 808, 220, 54),
  ('again', 256, 808, 220, 54),
];

final addPhoneLateTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('then', 15.5, 400, _muted),
  ('close', 16, 600, _foreground),
  ('again', 16, 600, _primaryInk),
];

// Linking to a phone that shows the code (b-qr-confirm-phone).
const linkPhoneIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('tile', 206, 336.8, 88, 88),
  ('icon', 230, 360.8, 40, 40),
  ('title', null, 450.8, null, 62.1),
  ('line', null, 518.9, null, 23.3),
  ('cancel', 24, 798, 220, 54),
  ('connect', 256, 798, 220, 54),
];

const linkPhoneAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('tile', 206, 338.3, 88, 88),
  ('icon', 230, 362.3, 40, 40),
  ('title', null, 452.3, null, 62.1),
  ('line', null, 520.4, null, 23.3),
  ('cancel', 24, 808, 220, 54),
  ('connect', 256, 808, 220, 54),
];

// Allowing by numbers, with a PC's words (b-add-web-scan, -num, -num-ok, -wrong,
// -late and -blocked).

const addNumLinkIos = <Drawn>[('link', 199.5, 798, 101, 44)];

const addNumIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, 452, 70.2),
  ('line', 24, 195.2, null, 24),
  ('first cell', 76, 253.2, 50, 60),
  ('third cell', 192, 253.2, 50, 60),
  ('fourth cell', 258, 253.2, 50, 60),
  ('last cell', 374, 253.2, 50, 60),
];

const addNumShowIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('title', 24, 119, 452, 70.2),
  ('line', 24, 195.2, null, 48),
  ('first', 131.2, 307.2, 109.8, 54),
  ('second', 259, 307.2, 109.8, 54),
  ('left', 24, 383.2, 452, 24),
  ('cancel', 20, 804, 224, 54),
  ('next', 256, 804, 224, 54),
];

const addNumWrongIos = <Drawn>[
  ('title', null, 382.2, null, 62.1),
  ('then', null, 450.3, null, 46.5),
  ('close', 24, 798, 220, 54),
  ('again', 256, 798, 220, 54),
];

const addNumBlockedIos = <Drawn>[
  ('title', null, 409.4, null, 31),
  ('then', null, 446.4, null, 23.3),
  ('close', 24, 798, 452, 54),
];

const addNumLinkAndroid = <Drawn>[('link', 199.5, 798, 101, 44)];

const addNumAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, 452, 70.2),
  ('line', 24, 188.2, null, 24),
  ('first cell', 76, 246.2, 50, 60),
  ('third cell', 192, 246.2, 50, 60),
  ('fourth cell', 258, 246.2, 50, 60),
  ('last cell', 374, 246.2, 50, 60),
];

const addNumShowAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('title', 24, 112, 452, 70.2),
  ('line', 24, 188.2, null, 48),
  ('first', 131.2, 300.2, 109.8, 54),
  ('second', 259, 300.2, 109.8, 54),
  ('left', 24, 376.2, 452, 24),
  ('cancel', 20, 814, 224, 54),
  ('next', 256, 814, 224, 54),
];

const addNumWrongAndroid = <Drawn>[
  ('title', null, 383.7, null, 62.1),
  ('then', null, 451.8, null, 46.5),
  ('close', 24, 808, 220, 54),
  ('again', 256, 808, 220, 54),
];

const addNumBlockedAndroid = <Drawn>[
  ('title', null, 410.9, null, 31),
  ('then', null, 447.9, null, 23.3),
  ('close', 24, 808, 452, 54),
];

final addNumLinkTexts = <(String, double, int, int)>[];

final addNumTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('line', 16, 400, _muted),
];

final addNumShowTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('line', 16, 400, _muted),
  ('first', 54, 650, _foreground),
  ('left', 16, 400, _muted),
  ('next', 16, 600, _primaryInk),
];

final addNumStopTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('then', 15.5, 400, _muted),
  ('close', 16, 600, _foreground),
];

// Asking about notifications (b-notify-ask-android) and their row in the
// settings (b-settings-android, b-settings-notify-blocked-android).
const notifyAskAndroid = <Drawn>[
  ('tile', 206, 310.2, 88, 88),
  ('icon', 229, 333.2, 42, 42),
  ('title', null, 424.2, null, 31.1),
  ('line', null, 461.3, null, 46.5),
  ('decline', 24, 808, 220, 54),
  ('accept', 256, 808, 220, 54),
];

final notifyAskTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('line', 15.5, 400, _muted),
  ('decline', 16, 600, _foreground),
  ('accept', 16, 600, _primaryInk),
];

const noticeRowAndroid = <Drawn>[
  ('section', 0, 405, 500, 41),
  ('row', 0, 446, 500, 68),
  ('name', 16, 456.8, null, 24.8),
  ('note', 16, 481.5, null, 21.8),
  ('switch', 434, 465, 50, 30),
  ('lock row', 0, 514, 500, 68),
];

const noticeBlockedAndroid = <Drawn>[
  ('row', 0, 446, 500, 68),
  ('name', 16, 456.8, null, 24.8),
  ('note', 16, 481.5, null, 21.8),
  ('open', 396.6, 458, 87.4, 44),
];

final noticeRowTexts = <(String, double, int, int)>[
  ('name', 16.5, 600, _foreground),
  ('note', 14.5, 400, _muted),
];

// The same rows on an iPhone (b-settings-ios, b-settings-notify-blocked-ios).
const noticeRowIos = <Drawn>[
  ('section', 0, 412, 500, 41),
  ('row', 0, 453, 500, 68),
  ('name', 16, 463.8, null, 24.8),
  ('note', 16, 488.5, null, 21.8),
  ('switch', 434, 472, 50, 30),
  ('lock row', 0, 521, 500, 68),
];

const noticeBlockedIos = <Drawn>[
  ('row', 0, 453, 500, 68),
  ('name', 16, 463.8, null, 24.8),
  ('note', 16, 488.5, null, 21.8),
  ('open', 396.6, 465, 87.4, 44),
];

// The account's ways to sign in (b-ways), the sheet that asks before
// one goes (b-ways-remove) and the one way left (b-ways-one). The
// button's words are longer than the drawing's, so its width is free.
const waysIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('account', 0, 111, 500, 41),
  ('name', 54, 173.6, null, 24.8),
  ('button', null, 164, null, 44),
  ('second name', 54, 241.6, null, 24.8),
];

const waysAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('account', 0, 104, 500, 41),
  ('name', 54, 166.6, null, 24.8),
  ('button', null, 157, null, 44),
  ('second name', 54, 234.6, null, 24.8),
];

final waysTexts = <(String, double, int, int)>[
  ('name', 16.5, 600, _foreground),
];

const waysRemoveIos = <Drawn>[
  ('title', 20, 719.7, 460, 31.1),
  ('line', 20, 756.8, 460, 23.3),
  ('cancel', 20, 804, 225, 54),
  ('remove', 255, 804, 225, 54),
];

const waysRemoveAndroid = <Drawn>[
  ('title', 20, 729.7, 460, 31.1),
  ('line', 20, 766.8, 460, 23.3),
  ('cancel', 20, 814, 225, 54),
  ('remove', 255, 814, 225, 54),
];

final waysRemoveTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('line', 15.5, 400, _muted),
];

// The task list (phone-tasks of the inbox drawings), drawn for the
// iPhone alone.
const tasksIos = <Drawn>[
  ('header', 0, 47, 500, 64),
  ('back', 4, 57, 44, 44),
  ('title', 48, 64.8, null, 28.5),
  ('segments', 16, 115, 468, 44),
  ('chosen', 19, 115, 231, 44),
  ('first row', 0, 167, 500, 68),
  ('second row', 0, 235, 500, 68),
  ('face', 16, 177, 48, 48),
  ('name', 78, 177.1, null, 24.8),
  ('time', 448.8, 179.8, 35.2, 19.5),
  ('who', 78, 202.1, null, 21.8),
  ('stage', 444.4, 202.5, 39.6, 21),
];

final taskTexts = <(String, double, int, int)>[
  ('title', 19, 650, _foreground),
  ('chosen', 15, 600, _foreground),
  ('name', 16.5, 600, _foreground),
  ('time', 13, 400, _muted),
  ('who', 14.5, 400, _muted),
  ('stage', 14, 600, _foreground),
];

// A task's question opened (phone-open-ask and phone-open-answered of the
// inbox drawings), iPhone alone. The "open the task" button is not built,
// there being no screen it could open. Neither is the question's second
// line, which a TaskQuestion does not have, so what is under it stands
// 30.8 higher than drawn.
const questionIos = <Drawn>[
  ('header', 0, 47, 500, 64),
  ('back', 4, 56.5, 44, 44),
  ('face', 48, 56.5, 44, 44),
  ('name', 104, 57, null, 23),
  ('org', 129, 79.5, null, 21),
  ('question', 16, 133, null, 29.7),
  ('first', 16, 180.7, 229, 48),
  ('second', 255, 180.7, 229, 48),
  ('box', 16, 238.7, 468, 50),
  ('first document', 16, 312.7, 468, 52),
  ('second document', 16, 364.7, 468, 52),
  ('document icon', 16, 329.7, 19, 19),
];

const answeredIos = <Drawn>[
  ('check', 16, 184, 19, 19),
  ('said', 44, 180.7, null, 25.5),
  ('by', 107.4, 182.2, null, 22.5),
  ('first document', 16, 230.2, 468, 52),
];

final questionTexts = <(String, double, int, int)>[
  ('name', 17, 650, _foreground),
  ('org', 14, 400, _muted),
  ('question', 22, 680, _foreground),
];

final answeredTexts = <(String, double, int, int)>[
  ('said', 17, 600, _foreground),
  ('by', 15, 400, _muted),
];

// A new list of devices (b-start-over and b-start-over-done).
const startOverIos = <Drawn>[
  ('title', 24, 119, 452, 70.2),
  ('easier', 24, 195.2, 452, 48),
  ('pcs', 60, 285.6, null, 23.1),
  ('chats', 60, 337.6, null, 23.1),
  ('waiting', 60, 389.6, null, 23.1),
  ('cancel', 20, 804, 224, 54),
  ('start', 256, 804, 224, 54),
];

const startOverAndroid = <Drawn>[
  ('title', 24, 112, 452, 70.2),
  ('easier', 24, 188.2, 452, 48),
  ('pcs', 60, 278.6, null, 23.1),
  ('chats', 60, 330.6, null, 23.1),
  ('waiting', 60, 382.6, null, 23.1),
  ('cancel', 20, 814, 224, 54),
  ('start', 256, 814, 224, 54),
];

// What is centred stands 36 higher than drawn: the drawing has neither
// the line for a first PC nor the words for a lost device under it.
const startDoneIos = <Drawn>[
  ('screen', 132, 197.5, 236, 154),
  ('code', 207, 244, 86, 86),
  ('title', null, 405.5, null, 31.1),
  ('line', null, 442.5, null, 46.5),
  ('scan', 24, 742, 452, 54),
  ('later', 24, 808, 452, 44),
];

const startDoneAndroid = <Drawn>[
  ('screen', 132, 199, 236, 154),
  ('code', 207, 245.5, 86, 86),
  ('title', null, 407, null, 31.1),
  ('line', null, 444, null, 46.5),
  ('scan', 24, 752, 452, 54),
  ('later', 24, 818, 452, 44),
];

final startOverTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('easier', 16, 400, _muted),
  ('pcs', 16.5, 400, _foreground),
];

final startDoneTexts = <(String, double, int, int)>[
  ('title', 23, 650, _foreground),
  ('line', 15.5, 400, _muted),
];

// Connecting a way (b-ways-ask, -email, -email-code, -elsewhere,
// -added). Its words say connect where the drawings say add.

const connectAskIos = <Drawn>[
  ('title', 24, 119, 452, 35.1),
  ('line', 24, 160.1, 452, 24),
  ('connect', 24, 212.1, 452, 54),
  ('decline', 24, 276.1, 452, 54),
];

const connectAskAndroid = <Drawn>[
  ('title', 24, 112, 452, 35.1),
  ('line', 24, 153.1, 452, 24),
  ('connect', 24, 205.1, 452, 54),
  ('decline', 24, 269.1, 452, 54),
];

const connectEmailIos = <Drawn>[
  ('title', 24, 119, 452, 35.1),
  ('label', 24, 178.1, null, 22.5),
  ('send', 24, 290.6, 452, 54),
];

const connectEmailAndroid = <Drawn>[
  ('title', 24, 112, 452, 35.1),
  ('label', 24, 171.1, null, 22.5),
  ('send', 24, 283.6, 452, 54),
];

const connectCodeIos = <Drawn>[
  ('title', 24, 119, 452, 35.1),
  ('address', 24, 168.1, null, 24.8),
  ('sent', 24, 192.9, null, 24),
  ('code label', 24, 240.9, null, 22.5),
  ('password label', 24, 349.4, null, 22.5),
  ('connect', 24, 490.9, 452, 54),
];

const connectCodeAndroid = <Drawn>[
  ('title', 24, 112, 452, 35.1),
  ('address', 24, 161.1, null, 24.8),
  ('sent', 24, 185.9, null, 24),
  ('code label', 24, 233.9, null, 22.5),
  ('password label', 24, 342.4, null, 22.5),
  ('connect', 24, 483.9, 452, 54),
];

const connectElsewhereIos = <Drawn>[
  ('title', 20, 719.7, 460, 31.1),
  ('line', 20, 756.8, 460, 23.3),
  ('ok', 20, 804, 460, 54),
];

const connectElsewhereAndroid = <Drawn>[
  ('title', 20, 729.7, 460, 31.1),
  ('line', 20, 766.8, 460, 23.3),
  ('ok', 20, 814, 460, 54),
];

const connectAddedIos = <Drawn>[
  ('name', 54, 173.6, null, 24.8),
  ('second name', 54, 241.6, null, 24.8),
  ('note', 0, 356, 500, 41.8),
];

const connectAddedAndroid = <Drawn>[
  ('name', 54, 166.6, null, 24.8),
  ('second name', 54, 234.6, null, 24.8),
  ('note', 0, 281, 500, 41.8),
];

final connectAskTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('line', 16, 400, _muted),
];

final connectEmailTexts = <(String, double, int, int)>[
  ('title', 27, 700, _foreground),
  ('label', 15, 600, _foreground),
];

final connectCodeTexts = <(String, double, int, int)>[
  ('address', 16.5, 600, _foreground),
  ('sent', 16, 400, _foreground),
];

// The signed-in devices (b-sessions), the sheet that asks before one is
// signed out (-ask), the list after (-done) and the list not read
// (-failed). The button's words set its width, and a title its own.

const sessionsIos = <Drawn>[
  ('back', 4, 57, 44, 44),
  ('this row', 0, 111, 500, 68),
  ('icon', 16, 133, 24, 24),
  ('name', 54, 121.8, null, 24.8),
  ('note', 54, 146.5, null, 21.8),
  ('section', 0, 179, 500, 41),
  ('row', 0, 220, 500, 68),
  ('button', null, 232, null, 44),
  ('all', 0, 492, 500, 52),
];

const sessionsAndroid = <Drawn>[
  ('back', 4, 50, 44, 44),
  ('this row', 0, 104, 500, 68),
  ('icon', 16, 126, 24, 24),
  ('name', 54, 114.8, null, 24.8),
  ('note', 54, 139.5, null, 21.8),
  ('section', 0, 172, 500, 41),
  ('row', 0, 213, 500, 68),
  ('button', null, 225, null, 44),
  ('all', 0, 485, 500, 52),
];

const sessionsAskIos = <Drawn>[
  ('title', 20, 688.7, 460, 62.1),
  ('line', 20, 756.8, 460, 23.3),
  ('cancel', 20, 804, 225, 54),
  ('sign out', 255, 804, 225, 54),
];

const sessionsAskAndroid = <Drawn>[
  ('title', 20, 698.7, 460, 62.1),
  ('line', 20, 766.8, 460, 23.3),
  ('cancel', 20, 814, 225, 54),
  ('sign out', 255, 814, 225, 54),
];

const sessionsDoneIos = <Drawn>[
  ('said', 0, 220, 500, 41.8),
  ('third row', 0, 329.8, 500, 68),
];

const sessionsDoneAndroid = <Drawn>[
  ('said', 0, 213, 500, 41.8),
  ('third row', 0, 322.8, 500, 68),
];

const sessionsFailedIos = <Drawn>[
  ('title', null, 392.8, null, 62.1),
  ('line', null, 460.9, null, 23.3),
  ('retry', null, 506.2, null, 48),
];

const sessionsFailedAndroid = <Drawn>[
  ('title', null, 394.3, null, 62.1),
  ('line', null, 462.4, null, 23.3),
  ('retry', null, 507.7, null, 48),
];

final sessionsTexts = <(String, double, int, int)>[
  ('name', 16.5, 600, _foreground),
  ('note', 14.5, 400, _muted),
];

// The account's list is another (b-differ): on the chat list, where a
// chat's words are written and in the settings.

const differChatsIos = <Drawn>[
  ('box', 16, 111, 468, 69),
  ('words', 32, 123, null, 45),
  ('button', 384.6, 123.5, 87.4, 44),
];

const differChatsAndroid = <Drawn>[
  ('box', 16, 104, 468, 69),
  ('words', 32, 116, null, 45),
  ('button', 384.6, 116.5, 87.4, 44),
];

const differChatIos = <Drawn>[
  ('box', 12, 787, 476, 69),
  ('words', 28, 799, null, 45),
  ('button', 388.6, 799.5, 87.4, 44),
];

const differChatAndroid = <Drawn>[
  ('box', 12, 797, 476, 69),
  ('words', 28, 809, null, 45),
  ('button', 388.6, 809.5, 87.4, 44),
];

const differSettingsIos = <Drawn>[
  ('section', 0, 111, 500, 41),
  ('box', 16, 156, 468, 69),
  ('button', 384.6, 168.5, 87.4, 44),
  ('this row', 0, 235, 500, 68),
];

const differSettingsAndroid = <Drawn>[
  ('section', 0, 104, 500, 41),
  ('box', 16, 149, 468, 69),
  ('button', 384.6, 161.5, 87.4, 44),
  ('this row', 0, 228, 500, 68),
];

final differTexts = <(String, double, int, int)>[
  ('words', 15.5, 600, _foreground),
];

// b-cowork, b-cowork-pages, b-cowork-files and b-page.
const coworkRecentIos = <Drawn>[
  ('title', 20, 63.5, null, 26),
  ('segments', 16, 109, 468, 44),
  ('day head', 0, 153, 500, 43),
  ('row', 0, 196, 500, 64),
  ('row icon', 17, 212, 22, 22),
  ('row title', 54, 204.1, null, 24.8),
  ('row time', 450.3, 206.8, 33.7, 19.5),
  ('row under', 54, 229.1, null, 21.8),
  ('second head', 0, 388, 500, 43),
];
const coworkRecentAndroid = <Drawn>[
  ('title', 20, 56.5, null, 26),
  ('segments', 16, 102, 468, 44),
  ('day head', 0, 146, 500, 43),
  ('row', 0, 189, 500, 64),
  ('row icon', 17, 205, 22, 22),
  ('row title', 54, 197.1, null, 24.8),
  ('row time', 450.3, 199.8, 33.7, 19.5),
  ('row under', 54, 222.1, null, 21.8),
  ('second head', 0, 381, 500, 43),
];
const coworkPagesIos = <Drawn>[
  ('pinned head', 0, 153, 500, 43),
  ('pinned row', 0, 196, 500, 48),
  ('page icon', 16, 209.5, 21, 21),
  ('page title', 50, 207.6, null, 24.8),
  ('pages head', 0, 292, 500, 43),
  ('inner icon', 50, 492.5, 21, 21),
  ('chevron', 466, 259, 18, 18),
];
const coworkPagesAndroid = <Drawn>[
  ('pinned head', 0, 146, 500, 43),
  ('pinned row', 0, 189, 500, 48),
  ('page icon', 16, 202.5, 21, 21),
  ('page title', 50, 200.6, null, 24.8),
  ('pages head', 0, 285, 500, 43),
  ('inner icon', 50, 485.5, 21, 21),
  ('chevron', 466, 252, 18, 18),
];
const coworkFilesIos = <Drawn>[
  ('row', 0, 196, 500, 64),
  ('row title', 54, 204.1, null, 24.8),
  ('row size', 445.5, 230.3, 38.5, 19.5),
];
const coworkFilesAndroid = <Drawn>[
  ('row', 0, 189, 500, 64),
  ('row title', 54, 197.1, null, 24.8),
  ('row size', 445.5, 223.3, 38.5, 19.5),
];
const coworkPageIos = <Drawn>[
  ('back', 14, 67, 24, 24),
  ('title', 20, 115, null, 37.5),
  ('byline', 20, 162.5, null, 24),
  ('face', 20, 162.5, 24, 24),
  ('note', 20, 204.5, 460, 75.6),
  ('heading', 20, 304.1, null, 31.5),
  ('todo', 20, 341.6, 460, 40),
  ('check', 20, 350.6, 22, 22),
  ('card', 20, 563.1, 460, 50),
  ('card icon', 35, 577.6, 21, 21),
  ('card name', 67, 576.1, null, 24),
];
const coworkPageAndroid = <Drawn>[
  ('back', 14, 60, 24, 24),
  ('title', 20, 108, null, 37.5),
  ('byline', 20, 155.5, null, 24),
  ('face', 20, 155.5, 24, 24),
  ('note', 20, 197.5, 460, 75.6),
  ('heading', 20, 297.1, null, 31.5),
  ('todo', 20, 334.6, 460, 40),
  ('check', 20, 343.6, 22, 22),
  ('card', 20, 556.1, 460, 50),
  ('card icon', 35, 570.6, 21, 21),
  ('card name', 67, 569.1, null, 24),
];

final coworkRecentTexts = <(String, double, int, int)>[
  ('title', 26, 700, _foreground),
  ('day head', 14, 400, _muted),
  ('row title', 16.5, 550, _foreground),
  ('row time', 13, 400, _muted),
  ('row under', 14.5, 400, _muted),
];

final coworkPagesTexts = <(String, double, int, int)>[
  ('page title', 16.5, 400, _foreground),
];

final coworkFilesTexts = <(String, double, int, int)>[
  ('row size', 13, 400, _muted),
];

final coworkPageTexts = <(String, double, int, int)>[
  ('title', 30, 700, _foreground),
  ('by name', 14, 400, _muted),
  ('heading', 21, 650, _foreground),
  ('card name', 16, 400, _foreground),
];

/// The new task screen with everything set, and its two sheets
/// (center-window/phone-task-filled, -who and -due).
const newTaskIos = <Drawn>[
  ('close', 4, 55, 44, 44),
  ('make', 295.8, 57, 78.2, 40),
  ('title', 0, 107, 390, 42),
  ('text', 0, 149, 390, null),
  ('document chip', 16, 594, 131.6, 44),
  ('first answer', 155.6, 594, 121.5, 44),
  ('second answer', 16, 646, 121.5, 44),
  ('org chip', 16, 702, 103.9, 44),
  ('assignee chip', 127.9, 702, 109.9, 44),
  ('due chip', 245.9, 702, 121.9, 44),
  ('documents', 16, 754, 78.9, 44),
  ('add answer', 102.9, 754, 108.6, 44),
];

/// The title and the body are fields, whose words are not paragraphs.
final newTaskTexts = <(String, double, int, int)>[
  ('make', 15.5, 600, 0xfffbfcfe),
  ('first answer', 15, 500, _foreground),
  ('org name', 15, 500, _foreground),
  ('documents', 15, 400, _muted),
];
const assigneeSheetIos = <Drawn>[
  ('search', 20, 420, 350, 46),
  ('first', 0, 474, 390, 56),
  ('second', 0, 530, 390, 56),
  ('first face', 20, 484, 36, 36),
];
const dueSheetIos = <Drawn>[
  ('month', 16, 442, 358, 48),
  ('sunday', 16, 490, 51.1, 32),
  ('chosen day', 67.1, 570, 51.2, 48),
];

// A comment of the Inbox opened (phone-open-mention), iPhone alone. The
// dot on the header's face is not built, there being nothing that says
// whether a person is in.
const commentIos = <Drawn>[
  ('header', 0, 47, 500, 64),
  ('back', 4, 56.5, 44, 44),
  ('face', 48, 56.5, 44, 44),
  ('name', 104, 57, null, 23),
  ('org mark', 104, 81, 18, 18),
  ('open', 398.5, 56.5, 85.5, 44),
  ('title', 16, 133, null, 29.7),
  ('first face', 16, 184.7, 32, 32),
  ('first name', 60, 185.1, null, 23.3),
  ('first time', 447.4, 186.6, 36.6, 20.3),
  ('first words', 60, 218.7, null, 24),
  ('second face', 16, 264.7, 32, 32),
  ('second words', 60, 298.7, null, 24),
  ('box', 16, 340.7, 468, 50),
  ('hint', 31, null, null, 24),
];

final commentTexts = <(String, double, int, int)>[
  ('name', 17, 650, _foreground),
  ('title', 22, 680, _foreground),
  ('first name', 15.5, 600, _foreground),
  ('first time', 13.5, 400, _muted),
];

/// One task opened with its question, laid out 500x1300.
const openTaskIos = <Drawn>[
  ('header', 0, 47, 500, 64),
  ('back', 4, 56.5, 44, 44),
  ('org mark', 48, 69.5, 18, 18),
  ('head', 371.1, 56.5, 80.9, 44),
  ('more', 452, 56.5, 44, 44),
  ('title', 16, 133, null, 29.7),
  ('status label', 16, 181.1, null, 23.25),
  ('glyph', 104, 183.7, 18, 18),
  ('assignee face', 104, 223.7, 26, 26),
  ('requester face', 104, 267.7, 26, 26),
  ('due label', 16, 313.1, null, 23.25),
  ('text', 16, 371.7, null, 49.6),
  ('card', 16, 441.3, 468, 235.6),
  ('asker face', 31, 455.3, 26, 26),
  ('asker name', 66, 455.9, null, 24.8),
  ('question', 31, 488.3, null, 49.6),
  ('first button', 31, 551.9, 214, 48),
  ('second button', 255, 551.9, 214, 48),
  ('answer box', 31, 609.9, 438, 50),
  ('link button', 398.5, 696.9, 85.5, 44),
  ('first document', 16, 748.9, 468, 52),
  ('second document', 16, 800.9, 468, 52),
  ('first face', 16, 924.9, 32, 32),
  ('first words', 60, 958.9, null, 24),
  ('second face', 16, 1004.9, 32, 32),
  ('second words', 60, 1038.9, null, 24),
  ('box', 16, 1084.9, 468, 50),
];

final openTaskTexts = <(String, double, int, int)>[
  ('title', 22, 680, _foreground),
  ('status label', 15.5, 400, _muted),
  ('status', 15.5, 650, _foreground),
  ('assignee', 15.5, 400, _foreground),
  ('asker name', 16.5, 600, _foreground),
  ('asker time', 13.5, 400, _muted),
  ('text', 16, 400, _foreground),
];

// A held line of the Inbox (phone-rest 1-가), iPhone alone, laid out
// 390x850. Heights are read from the face of the line at the head.
const lineSheetIos = <Drawn>[
  ('head face', 20, 514, 48, 48),
  ('head title', 82, 514.1, null, 24.8),
  ('head time', 334.8, 516.8, 35.2, 19.5),
  ('tomorrow', 0, 586, 390, 56),
  ('tomorrow icon', 20, 603, 22, 22),
  ('tomorrow words', 56, 601.3, null, 25.5),
  ('next week', 0, 642, 390, 56),
  ('done', 0, 698, 390, 56),
  ('unread', 0, 754, 390, 56),
];

// Picking an organization (phone-rest 2-나), iPhone alone, 390x850.
const orgChipIos = <Drawn>[('chip', 16, 112, 101.6, 34)];
const orgSheetIos = <Drawn>[
  ('all', 0, 642, 390, 56),
  ('all icon', 22, 659, 22, 22),
  ('all words', 60, 657.3, null, 25.5),
  ('all check', 348, 659, 22, 22),
  ('first', 0, 698, 390, 56),
  ('first mark', 20, 713, 26, 26),
  ('second', 0, 754, 390, 56),
];

// Changing a task, its comments and its question, and asking whether
// its documents are shared (phone-rest 3 to 6), iPhone alone. A title
// of a sheet is a block as wide as the sheet in the drawing, so only its
// height and place from the top are read.
const editIos = <Drawn>[
  ('close', 4, 55, 44, 44),
  ('save', 309.2, 57, 64.8, 40),
  ('title', null, 107, null, 42),
];
const moreIos = <Drawn>[
  ('edit row', 0, 692, 390, 56),
  ('delete row', 0, 748, 390, 56),
];
const discardIos = <Drawn>[
  ('title', null, 663.7, null, 31.1),
  ('about', null, 700.8, null, 23.3),
  ('no', 20, 748, 170, 54),
  ('yes', 200, 748, 170, 54),
];
const withdrawAskIos = <Drawn>[
  ('title', null, 640.5, null, 31.1),
  ('about', null, 677.5, null, 46.5),
  ('no', 20, 748, 170, 54),
  ('yes', 200, 748, 170, 54),
];
const withdrawIos = <Drawn>[('button', 31, null, 102.4, 44)];
const myCommentIos = <Drawn>[
  ('face', 16, 672.5, 32, 32),
  ('more', 342, 662.5, 44, 44),
];
// The drawing's keyboard is up and no picture here has one, so under
// the dock there is the home indicator's room and its height is not
// compared.
const editCommentIos = <Drawn>[
  ('dock', 0, 413, 390, null),
  ('heading', 18, 431.1, null, 21.8),
  ('stop', 342, 420, 44, 44),
  ('box', 12, 462, 366, 54),
];
const mentionIos = <Drawn>[
  ('list', null, 341, null, null),
  ('first', null, 348, null, 52),
  ('second', null, 400, null, 52),
];
const shareIos = <Drawn>[
  ('title', 20, 579, null, 27),
  ('first', 20, 620, 350, 52),
  ('second', 20, 672, 350, 52),
  ('role', 344.9, 635.6, 25.1, 21.8),
  ('no', 20, 748, 170, 54),
  ('yes', 200, 748, 170, 54),
];

// A bot's card (7-나). The drawing's button to the chat is not drawn.
const cardIos = <Drawn>[
  ('header', 0, 47, 390, 64),
  ('back', 4, 56.5, 44, 44),
  ('face', 48, 56.5, 44, 44),
  ('name', 104, 57, null, 23),
  ('question', 16, 133, null, 29.7),
  ('first', 16, 180.7, 174, 48),
  ('second', 200, 180.7, 174, 48),
  ('box', 16, 238.7, 358, 50),
];
final cardTexts = <(String, double, int, int)>[
  ('name', 17, 650, _foreground),
  ('org', 14, 400, _muted),
  ('question', 22, 680, _foreground),
];

// An organization's mail (7-가).
const orgMailIos = <Drawn>[
  ('header', 0, 47, 390, 64),
  ('back', 4, 56.5, 44, 44),
  ('face', 48, 56.5, 44, 44),
  ('name', 104, 57, null, 23),
  ('everyone', 104, 80, null, 20),
  ('subject', 16, 133, null, 29.7),
  ('body', 16, 172.7, 358, 132),
];
final orgMailTexts = <(String, double, int, int)>[
  ('name', 17, 650, _foreground),
  ('everyone', 14, 400, _muted),
  ('subject', 22, 680, _foreground),
  ('body', 16, 400, _foreground),
];
