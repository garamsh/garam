/// The colours and places of the phone's drawings that lib/design's
/// stylesheet does not hold.
library;

import 'package:flutter/painting.dart';

import 'tokens.g.dart';

extension DrawnColours on Palette {
  bool get _dark => identical(this, Palette.dark);

  /// Words that wait for the person's answer.
  Color get asking => Color(_dark ? 0xff7ba3ff : 0xff2f5fd6);

  /// A soft button on a sheet.
  Color get sheetSoft => Color(_dark ? 0xff2c2e32 : 0xfff2f3f6);

  /// The faint part of a working ring, whose strong part is [info].
  Color get workingTrack => Color(_dark ? 0xff1e4a66 : 0xffb9dcf0);

  /// The dot of what is switched off.
  Color get off => Color(_dark ? 0xff85888e : 0xff8a8d93);

  /// The question card: its fill, edge and shadow, which the dark theme
  /// has none of.
  Color get cardFill => Color(_dark ? 0xff191b1e : 0xffffffff);
  Color get cardEdge => Color(_dark ? 0x1cffffff : 0x12141c2b);
  List<BoxShadow> get cardShadow => _dark
      ? const []
      : const [
          BoxShadow(
            color: Color(0x14141c2b),
            offset: Offset(0, 14),
            blurRadius: 36,
          ),
          BoxShadow(
            color: Color(0x0a141c2b),
            offset: Offset(0, 1),
            blurRadius: 2,
          ),
        ];

  /// A card's words under its question, and an option's under its name.
  Color get cardSecond => Color(_dark ? 0xffb9bcc2 : 0xff4b4f57);
  Color get optionSecond => Color(_dark ? 0xffa9acb2 : 0xff565a62);
  Color get option => Color(_dark ? 0xff25272b : 0xfff5f6f8);
  Color get optionPressed => Color(_dark ? 0xff2e3035 : 0xffeceef1);

  /// A card's chevron and document icon.
  Color get cardMark => Color(_dark ? 0xff85888e : 0xff8a8d93);

  /// The check of an answered card.
  Color get chosenMark => Color(_dark ? 0xff7ba3ff : 0xff2f5fd6);

  /// A see-through surface, and what it is filled with where it is solid.
  Color get glass => Color(_dark ? 0xd12a2c30 : 0xc7ffffff);
  Color get glassSolid => popover;
  Color get glassEdge => Color(_dark ? 0x1fffffff : 0x1a141c2b);
  Color get glassShadow => Color(_dark ? 0x87000000 : 0x21141c2b);

  /// Words and icons on a see-through surface.
  Color get onGlass => Color(_dark ? 0xffc9ccd1 : 0xff474b52);
}

/// Where things stand on every screen, in logical pixels.
abstract final class Places {
  static const double screenSide = 20;

  static const double menuSide = 22;
  static const double menuBottom = 28;
  static const double menuHeight = 60;
  static const double menuRadius = 30;

  static const double composerSide = 14;
  static const double composerBottom = 30;
  static const double composerOverKeyboard = 8;
  static const double composerHeight = 52;
  static const double composerRadius = 26;
  static const double composerButton = 40;

  /// How far the composer's words grow with the phone's text size.
  static const double composerMaxTextScale = 1.9;

  /// What a button that looks smaller still takes a press over.
  static const double touch = 48;
  static const double smallButton = 40;

  static const double face = 48;
  static const double faceGap = 14;
  static const double row = 69;
  static const double stateDot = 9;
  static const double stateDotRing = 2.5;

  /// What a list ends above a floating surface by.
  static const double listClearance = 18;

  /// The foot of a screen faded into its background.
  static const double bottomFade = 76;
}
