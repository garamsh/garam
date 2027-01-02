/// Every size, gap and text setting of the approved drawings, in logical
/// pixels. A screen names one of these and writes no number of its own.
/// lib/design's scale does not hold them, so they are kept here.
library;

import 'package:flutter/painting.dart';

import 'drawn.dart';
import 'type.dart';

abstract final class BodyMeasures {
  static const text = TypeScale.body;
}

abstract final class HeaderMeasures {
  static const double minHeight = 60;
  static const double start = Places.screenSide;
  static const double end = 8;
  static const double icon = 23;

  /// How far the title grows with the phone's text size.
  static const double maxTextScale = 1.6;
  static const title = TypeScale.screenTitle;
}

abstract final class NoticeMeasures {
  static const double padding = 24;
  static const text = TextSpec(size: 15);
}

abstract final class ChatRowMeasures {
  static const double listBottom = 12;
  static const double minHeight = 70;
  static const double side = 16;
  static const double face = 48;
  static const double faceGap = 14;
  static const double nameLine = 24;
  static const double timeGap = 10;
  static const double previewLine = 23;
  static const double markGap = 7;
  static const double questionIcon = 17;
  static const double questionGap = 5;
  static const name = TextSpec(size: 16.5, weight: 600);
  static const time = TextSpec(size: 13, tabular: true);
  static const preview = TextSpec(size: 14.5);
}

abstract final class ChatMarkMeasures {
  static const double side = 20;
}

/// The chat list's words on a bot with several chats.
abstract final class SeveralChatsMeasures {
  static const double mark = 17;
  static const double gap = 7;
  static const double chevron = 16;
  static const count = TextSpec(size: 14);
}

abstract final class BotChatsMeasures {
  static const double listTop = 8;
  static const double row = 66;
  static const double start = 20;
  static const double mark = 22;
  static const double gap = 12;
  static const double archivedRow = 56;
  static const double icon = 20;
  static const double chevron = 17;
  static const archivedText = TextSpec(size: 15.5);
}

abstract final class ChatMenuMeasures {
  static const double side = 24;
  static const double headTop = 12;
  static const double headBottom = 12;
  static const double listTop = 6;
  static const double listBottom = 8;
  static const double row = 54;
  static const double gap = 15;
  static const double icon = 22;
  static const head = TextSpec(size: 16.5, weight: 600);
  static const item = TextSpec(size: 16.5);
}

abstract final class SpaceMarkMeasures {
  static const double side = 18;
  static const double radius = 5;

  /// How much of the foreground the tile is tinted with.
  static const double personalTint = 0.24;
  static const double organizationTint = 0.13;
  static const letter = TextSpec(size: 11, weight: 600, height: 1);
}

abstract final class StateDotMeasures {
  static const double outset = 1;
  static const double side = 16;
  static const double dot = 10;
  static const double ring = 12;
  static const double ringWidth = 2.2;
  static const double ringTrack = 0.28;
  static const turn = Duration(milliseconds: 900);
}

abstract final class MenuMeasures {
  static const double side = 6;
  static const double height = 60;
  static const double tabHeight = 52;
  static const double icon = 24;
  static const double stroke = 1.7;
  static const double labelGap = 3;

  /// As the system's own bars, the labels grow only so far.
  static const double maxTextScale = 1.3;

  /// The most an iPhone leaves under the menu, inside the inset the
  /// system reports for its home bar.
  static const double iosBottom = 26;
  static const double badge = 18;
  static const double badgeStart = 15;
  static const double badgeRise = 5;
  static const double badgeSide = 5;
  static const double badgeRing = 2;
  static const badgeText = TextSpec(size: 11.5, weight: 650, tabular: true);
  static const label = TextSpec(size: 12, weight: 500, height: 1.2);
  static const selectedLabel = TextSpec(size: 12, weight: 650, height: 1.2);
}

abstract final class ChatHeaderMeasures {
  static const double minHeight = 64;
  static const double start = 4;
  static const double end = 6;
  static const double button = 44;
  static const double icon = 24;
  static const double face = 44;
  static const double faceGap = 12;
  static const double nameLine = 23;
  static const double secondLine = 20;
  static const double pcIcon = 16;
  static const double pcGap = 7;
  static const double maxTextScale = 1.6;
  static const name = TextSpec(size: 17, weight: 650, height: 23 / 17);
  static const second = TextSpec(size: 14, height: 20 / 14);
}

abstract final class ConversationMeasures {
  static const double side = 16;
  static const double gap = 16;

  /// The action row of a reply hangs this far into the gap under it.
  static const double actionsHang = 8;

  /// The line that says part of a chat is read on the PC alone.
  static const double keptLine = 36;
  static const double bubbleWidth = 0.86;
  static const double bubbleRadius = 18;
  static const double bubbleSide = 16;
  static const double bubbleTop = 11;
  static const double actions = 44;
  static const double timeGap = 4;
  static const double actionIcon = 17;
  static const double statusTop = 7;

  static const double statusIcon = 15;
  static const double statusGap = 6;

  /// How near the end still counts as reading the end.
  static const double olderWithin = 300;
  static const double moreHeight = 44;
  static const double followWithin = 40;
  static const text = TextSpec(size: 16, height: 1.55);
  static const time = TextSpec(size: 13.5, height: 1.55, tabular: true);
  static const status = TextSpec(size: 13.5, height: 1.55);
  static const code = TextSpec(size: 13.5);
}

abstract final class ComposerMeasures {
  static const double stopSquare = 13;
  static const double stopRadius = 3;
  static const double side = 12;
  static const double bottom = 4;
  static const double radius = 18;
  static const double start = 4;
  static const double top = 10;
  static const double end = 8;
  static const double inner = 8;
  static const double lineStart = 14;
  static const double lineTop = 2;
  static const double lineEnd = 10;
  static const double lineMin = 28;
  static const int lines = 5;

  /// Fewer lines from this text scale, to leave the chat in sight.
  static const double largeTextScale = 1.6;
  static const int linesAtLargeText = 2;
  static const double send = 44;
  static const double sendRadius = 13;
  static const double sendIcon = 20;
  static const double cursor = 2;
  static const text = TextSpec(size: 16);
}

abstract final class HomeMeasures {
  /// The text scale from which a row's sender has a line of their own.
  static const double largeTextScale = 1.6;

  static const double sectionChevron = 18;
  static const double countGap = 9;
  static const count = TextSpec(
    size: 20,
    weight: 600,
    height: 1,
    tabular: true,
  );

  static const double listBottomIos = 4;
  static const double listBottomAndroid = 12;
  static const double side = 16;

  static const double cardTop = 4;
  static const double cardBottom = 6;
  static const double cardRadius = 18;
  static const double cardSide = 16;
  static const double cardPadTopIos = 12;
  static const double cardPadTopAndroid = 14;
  static const double cardPadBottomIos = 14;
  static const double cardPadBottomAndroid = 16;
  static const double cardFace = 52;
  static const double cardFaceGap = 12;
  static const double cardTitleTop = 12;
  static const double whyTop = 6;
  static const double choicesTopIos = 14;
  static const double choicesTopAndroid = 16;
  static const cardName = TextSpec(size: 16, weight: 600);
  static const cardTitle = TextSpec(
    size: 19,
    weight: 650,
    height: 1.35,
    letterSpacing: -0.015,
  );
  static const why = TextSpec(size: 15, height: 1.55);

  static const double answerTop = 14;
  static const double answerHeight = 48;
  static const double answerRadius = 12;
  static const double answerGap = 12;
  static const double answerIcon = 16;
  static const double answerIconGap = 7;
  static const double undoTop = 8;
  static const answered = TextSpec(size: 16, weight: 600);
  static const answerState = TextSpec(size: 14.5);

  static const double rowMinIos = 62;
  static const double rowMinAndroid = 66;
  static const double rowFace = 48;
  static const double initialText = 0.36;

  static const double offlineHeight = 42;
  static const double offlineIcon = 18;
  static const double offlineGap = 8;
  static const offlinePc = TextSpec(size: 14.5, weight: 600);
  static const offline = TextSpec(size: 14.5, tabular: true);

  static const double sectionTopIos = 4;
  static const double sectionTopAndroid = 12;
  static const double sectionHeight = 44;
  static const double sectionGap = 9;
  static const section = TextSpec(size: 18, weight: 650, letterSpacing: -0.01);
  static const sectionCount = TextSpec(size: 15, tabular: true);

  /// What a line is, under its time.
  static const kind = TextSpec(size: 14);
  static const unknown = TextSpec(size: 15);
  static const double unknownTop = 2;

  static const double workMinIos = 55;
  static const double workMinAndroid = 66;
  static const double workFace = 40;
  static const double workFaceMargin = 4;
  static const double barWidth = 120;
  static const double barHeight = 4;
  static const double barStart = 3;
  static const workName = TextSpec(size: 16, weight: 600);

  static const double emptyTop = 4;
  static const double emptyBottom = 14;
  static const double emptyHeight = 64;
  static const double emptySide = 18;
  static const double emptyIcon = 22;
  static const double emptyGap = 10;
  static const empty = TextSpec(size: 16.5, weight: 600);
}

/// A button as wide as its place.
abstract final class ButtonMeasures {
  static const double height = 48;
  static const double radius = 12;
  static const double tallHeight = 54;
  static const double tallRadius = 15;
  static const double gap = 10;

  static const double edgeWidth = 1;

  /// How much of the foreground an outlined button's edge takes.
  static const double edge = 0.18;

  /// What is left of a button while its press is carried out.
  static const double busy = 0.62;

  /// Buttons stand one over another from this text scale.
  static const double stackFrom = 1.6;
  static const label = TextSpec(size: 16, weight: 600);

  /// A choice's note, the second line in its button.
  static const note = TextSpec(size: 13);
  static const double noteInset = 7;

  /// A choice longer than this many characters takes a line of its own.
  static const int shortChoice = 10;
}

/// A mail an organization sent to every member, read.
abstract final class OrgMailMeasures {
  static const double mark = 44;
  static const double markRadius = 12;
  static const double bodyTop = 10;
  static const double side = 16;
  static const double top = 22;
  static const double bottom = 24;
  static const markLetter = TextSpec(size: 18, weight: 600);
  static const subject = TextSpec(
    size: 22,
    weight: 680,
    height: 1.35,
    letterSpacing: -0.015,
  );
  static const body = TextSpec(size: 16, height: 1.65);
}

abstract final class CompanyMeasures {
  static const double between = 18;
  static const said = TextSpec(size: 16, weight: 600, height: 1.5);
  static const who = TextSpec(size: 14, height: 1.5);
}

abstract final class SendMeasures {
  static const double side = 20;
  static const double top = 4;
  static const double titleTop = 18;
  static const double toTop = 10;
  static const double toHeight = 52;
  static const double toLabelGap = 14;
  static const double toFace = 30;
  static const double toGap = 8;
  static const double spaceGap = 12;
  static const double bodyRadius = 18;
  static const double bodySide = 18;
  static const double bodyTop = 16;
  static const double paragraphGap = 12;
  static const double factTop = 8;
  static const double barTop = 10;
  static const double barBottom = 8;
  static const double barGap = 12;
  static const title = TextSpec(size: 25, weight: 700, letterSpacing: -0.02);
  static const toLabel = TextSpec(size: 15);
  static const toName = TextSpec(size: 16, weight: 600);
  static const body = TextSpec(size: 16, height: 1.6);
}

abstract final class LockMeasures {
  static const double side = 24;
  static const double bottom = 14;
  static const double tile = 88;
  static const double tileRadius = 26;
  static const double icon = 40;
  static const double titleTop = 26;
  static const double bodyTop = 6;
  static const title = TextSpec(
    size: 23,
    weight: 650,
    height: 1.35,
    letterSpacing: -0.02,
  );
  static const body = TextSpec(size: 15.5);
}

abstract final class SettingsMeasures {
  static const double side = 16;
  static const double sectionTop = 16;
  static const double sectionBottom = 4;
  static const double rowMin = 68;
  static const double rowPad = 8;
  static const double gap = 14;

  /// A row that does one thing, without a note under its name.
  static const double actionRow = 52;
  static const action = TextSpec(size: 16.5, weight: 500);
  static const double switchWidth = 50;
  static const double switchHeight = 30;
  static const double switchInset = 3;
  static const double knob = 24;
  static const title = TextSpec(size: 19, weight: 650, letterSpacing: -0.01);
  static const section = TextSpec(size: 14);
  static const name = TextSpec(size: 16.5, weight: 600);
  static const note = TextSpec(size: 14.5);
  static const version = TextSpec(size: 16);
  static const double chevron = 20;
}

/// The licences of what the app holds, by name and then in words.
abstract final class LicenceMeasures {
  static const double listTop = 4;
  static const double side = 16;
  static const double top = 8;
  static const double bottom = 24;
  static const double paragraph = 14;

  /// What one step of a paragraph's indent takes.
  static const double indent = 16;
  static const text = TextSpec(size: 15, height: 23 / 15);
}

/// Deleting the account, and an account being deleted.
abstract final class DeletionMeasures {
  /// Where text starts; the buttons at the foot stand a little wider.
  static const double side = 24;
  static const double footSide = 20;
  static const double bottom = 8;
  static const double top = 8;

  /// In place of the header, on a screen with no way back.
  static const double noHeader = 56;
  static const double subtitleTop = 6;
  static const double lineGap = 14;
  static const double buttonGap = 12;
  static const double providerGap = 11;
  static const double orgTop = 14;
  static const double orgRow = 44;
  static const double orgGap = 10;
  static const double orgButtonsTop = 8;
  static const double heldListTop = 22;
  static const double heldAskTop = 18;
  static const subtitle = TextSpec(size: 16, height: 1.5);
  static const account = TextSpec(size: 16.5, weight: 600, height: 1.5);
  static const line = TextSpec(size: 16, height: 1.55);
  static const org = TextSpec(size: 16.5, weight: 600, height: 1.5);
}

/// The first screen, before a session.
abstract final class StartMeasures {
  static const double side = 24;
  static const double bottom = 14;
  static const double faceLarge = 124;
  static const double face = 92;
  static const double faceOverlap = 6;
  static const double mark = 30;
  static const double markGap = 10;
  static const double buttonGap = 12;
  static const word = TextSpec(size: 25, weight: 650, letterSpacing: 0.02);

  // Where Sign in with Apple stands, every button is its height.
  static const double appleButtonHeight = 48;
  static const double appleButtonGap = 11;
  static const appleRowLabel = TextSpec(size: 17, weight: 600);
  static const appleRowGoogle = TextSpec(size: 20.5, weight: 500);
  static const double providerIcon = 22;
  static const double providerGap = 10;

  /// Under what a sign-in was refused with, beside the gap of the
  /// buttons.
  static const double refusalBottom = 20;
  static const refusal = TextSpec(size: 15);
  static const double legalGap = 12;
  static const double legalHeight = 44;

  /// The least Android takes a press on.
  static const double legalHeightAndroid = 48;
  static const double legalWidth = 64;
  static const legal = TextSpec(size: 14);
  static const create = TextSpec(size: 16, weight: 600);

  // garam not reached.
  static const double offlineMarkBottom = 34;
  static const double offlineBottom = 30;
  static const double offlineBodyTop = 6;
  static const offlineTitle = TextSpec(
    size: 23,
    weight: 650,
    height: 1.35,
    letterSpacing: -0.02,
  );
  static const offlineBody = TextSpec(size: 15.5);
}

/// The confirmation of age before an account is made.
abstract final class AgeMeasures {
  static const double nameTop = 6;
  static const double boxTop = 18;
  static const double rowHeight = 48;
  static const double box = 24;
  static const double boxRadius = 7;
  static const double boxEdge = 1.6;
  static const double boxGap = 12;
  static const double tick = 18;
  static const double buttonTop = 16;
  static const double consentTop = 16;
  static const double againTop = 12;
  static const double againGap = 2;
  static const double linkSide = 6;
  static const name = TextSpec(size: 16);
  static const age = TextSpec(size: 16.5);
  static const error = TextSpec(size: 14);
  static const consent = TextSpec(size: 13.5, height: 1.55);
  static const again = TextSpec(size: 15.5);
  static const againLink = TextSpec(size: 15.5, weight: 600);
}

/// A screen of fields to fill in.
abstract final class FormMeasures {
  static const double side = 24;
  static const double top = 8;
  static const double footSide = 20;
  static const double footTop = 10;
  static const double footBottom = 8;
  static const double fieldTop = 24;
  static const double labelGap = 8;
  static const double fieldHeight = 54;
  static const double fieldStart = 16;
  static const double fieldEnd = 5;
  static const double refusalTop = 18;
  static const double buttonTop = 28;
  static const double refusedButtonTop = 16;
  static const double linkTop = 8;
  static const double asideTop = 12;
  static const double linkHeight = 44;
  static const double reveal = 44;
  static const double noteTop = 8;
  static const note = TextSpec(size: 14);
  static const title = TextSpec(
    size: 27,
    weight: 700,
    height: 1.3,
    letterSpacing: -0.02,
  );
  static const label = TextSpec(size: 15, weight: 600);
  static const input = TextSpec(size: 16);
  static const refusal = TextSpec(size: 15);
  static const link = TextSpec(size: 15.5, weight: 500);
}

/// Making an account, whose fields stand closer than a sign-in's.
abstract final class RegisterMeasures {
  static const double providersTop = 16;
  static const double appleProvidersTop = 12;
  static const double orTop = 12;
  static const double orGap = 14;
  static const or = TextSpec(size: 14);
  static const double firstFieldTop = 4;
  static const double fieldTop = 12;
  static const double labelGap = 6;
  static const double fieldHeight = 48;
  static const double noteTop = 5;
  static const double ticksTop = 6;
  static const double tickHeight = 44;

  /// How far up a box's refusal stands, into the room under its words.
  static const double tickRefusalLift = 4;
  static const double buttonTop = 8;
  static const double buttonHeight = 50;
  static const double againTop = 2;

  /// Under the words of the privacy link, within what it takes to press
  /// it.
  static const double privacyUnder = 20;
}

/// The code mailed to an address.
abstract final class CodeMeasures {
  static const double sentTop = 14;
  static const address = TextSpec(size: 16.5, weight: 600, height: 1.5);
  static const sent = TextSpec(size: 16, height: 1.5);
  static const code = TextSpec(size: 21, letterSpacing: 0.14);
  static const double hintTop = 4;
  static const hint = TextSpec(size: 14, height: 1.5);
  static const double sayTop = 22;
  static const double secondTop = 10;

  /// Over the buttons of an account made with a provider.
  static const double madeWithTop = 24;
}

/// The screens that link this phone to a PC.
abstract final class LinkMeasures {
  static const double side = 24;
  static const double bottom = 14;
  static const double middleBottom = 30;
  static const double footGap = 12;
  static const title = TextSpec(
    size: 23,
    weight: 650,
    height: 1.35,
    letterSpacing: -0.02,
  );
  static const double lineTop = 6;
  static const line = TextSpec(size: 15.5);
  static const double tile = 88;
  static const double tileRadius = 26;
  static const double tileIcon = 40;
  static const double tileBottom = 26;
  static const double crewBottom = 30;
  static const none = TextSpec(size: 14.5, weight: 500);
  static const later = TextSpec(size: 16, weight: 600);
}

/// Asking whether to be told of new messages.
abstract final class NotifyMeasures {
  static const double tileIcon = 42;
  static const double buttonGap = 12;
}

/// Allowing a PC by two numbers.
abstract final class NumberMeasures {
  static const int digits = 6;
  static const line = TextSpec(size: 16, height: 1.5);
  static const double cellsTop = 34;
  static const double cellWidth = 50;
  static const double cellHeight = 60;
  static const double cellRadius = 13;
  static const double cellGap = 8;

  /// What the two groups of three stand further apart by.
  static const double groupGap = 8;
  static const digit = TextSpec(size: 27, weight: 600);
  static const double glow = 0.35;
  static const double glowWidth = 3;
  static const double caretWidth = 2;
  static const double caretHeight = 28;
  static const double shownTop = 64;
  static const double shownGap = 18;
  static const shown = TextSpec(
    size: 54,
    weight: 650,
    height: 1,
    letterSpacing: 0.03,
    tabular: true,
  );
  static const double leftTop = 22;
}

/// The code this phone shows.
abstract final class QrMeasures {
  static const double card = 248;
  static const double pad = 18;
  static const double radius = 20;
  static const double top = 26;
  static const double bottom = 12;
  static const paper = Color(0xFFFFFFFF);
  static const ink = Color(0xFF000000);
}

/// The PC drawn showing its code.
abstract final class PcDrawingMeasures {
  static const double width = 236;
  static const double screen = 154;
  static const double edge = 7;
  static const double radius = 14;
  static const double gap = 9;
  static const double code = 86;
  static const double standWidth = 64;
  static const double standHeight = 20;
  static const double bottom = 34;
  static const says = TextSpec(size: 10.5, weight: 650);
}

/// The drawing's own greys, the same in both themes but for the edge.
abstract final class PcDrawingColours {
  static const edge = Color(0xFF262628);
  static const edgeDark = Color(0xFF47474A);
  static const screen = Color(0xFFF9FAFB);
  static const ink = Color(0xFF17181C);
  static const code = Color(0xFF000000);
  static const stand = Color(0xFF6E6F72);
}

/// The camera's screen.
abstract final class ScanMeasures {
  static const double frame = 220;

  /// Where the frame's middle stands, of the way down the screen.
  static const double frameMiddle = 0.447;
  static const double corner = 44;
  static const double cornerWidth = 4;
  static const double cornerRadius = 18;
  static const double closeTop = 10;
  static const double aimBottom = 56;
  static const aim = TextSpec(size: 18, weight: 600);
  static const numbers = TextSpec(size: 16, weight: 600);
  static const double numbersSide = 14;
  static const double numbersBottom = 58;
  static const double numbersUnder = 2;
}

abstract final class ScanColours {
  static const behind = Color(0xFF000000);
  static const ink = Color(0xFFFFFFFF);
}

/// The devices of the account, in the settings and on allowing one.
abstract final class DeviceMeasures {
  static const double icon = 24;
  static const double chevron = 20;
  static const double addRow = 56;
  static const double buttonWidth = 58;
  static const double buttonHeight = 44;
  static const double buttonSide = 15;
  static const double buttonRadius = 12;
  static const button = TextSpec(size: 15, weight: 600);
  static const double warningStart = 54;
  static const double warningBottom = 8;
  static const double warningSide = 15;
  static const double warningTop = 12;
  static const double warningRadius = 14;
  static const double warningGap = 3;
  static const double warningTint = 0.13;
  static const warningTitle = TextSpec(size: 15, weight: 600, height: 1.5);
  static const warningText = TextSpec(size: 14.5, height: 1.5);
  static const double doneIcon = 44;
}

/// A sheet that rises from the foot to ask before something is done.
abstract final class SheetMeasures {
  static const double radius = 28;
  static const double side = 20;
  static const double top = 10;
  static const double bottom = 8;
  static const double grabWidth = 38;
  static const double grabHeight = 5;
  static const double grabBottom = 22;
  static const double tile = 60;
  static const double tileRadius = 18;
  static const double tileIcon = 28;
  static const double titleTop = 16;
  static const double buttonsTop = 24;
  static const double buttonGap = 10;
  static const double scrim = 0.45;
  static const double scrimDark = 0.6;

  /// A sheet of rows to choose from: they reach both sides.
  static const double rowsTop = 14;
  static const double rowsBottom = 6;
}

abstract final class WaysMeasures {
  static const double accountTop = 16;
  static const double accountBottom = 4;
  static const account = TextSpec(size: 14, height: 1.5);
  static const note = TextSpec(size: 14.5, height: 1.5);
  static const double notePad = 10;

  /// Above what is asked under the title, before a way is connected.
  static const double askTop = 6;
  static const double markBox = 24;
  static const double mark = 22;
  static const double appleWidth = 17;
  static const double appleHeight = 20;
  static const name = TextSpec(size: 16.5, weight: 600, height: 1.5);
  static const double buttonWidth = 64;
  static const sheetTitle = TextSpec(
    size: 23,
    weight: 650,
    height: 1.35,
    letterSpacing: -0.02,
  );
  static const double textTop = 6;
  static const sheetText = TextSpec(size: 15.5, height: 1.5);
}

/// The word that the account's list is another (b-differ).
abstract final class DifferMeasures {
  static const margin = EdgeInsets.fromLTRB(16, 4, 16, 10);
  static const dockedMargin = EdgeInsets.fromLTRB(12, 8, 12, 10);
  static const padding = EdgeInsets.fromLTRB(16, 12, 12, 12);
  static const double radius = 16;
  static const double gap = 12;
  static const double tint = 0.13;
  static const words = TextSpec(size: 15.5, weight: 600, height: 1.45);

  /// Past this scale of text the button goes under the words.
  static const double stackAt = 1.5;
}

abstract final class SessionsMeasures {
  /// Above the press that reads the list again.
  static const double retryTop = 22;
  static const double unreadSide = 24;

  /// Under the words of a list not read, which sit a little high.
  static const double unreadBottom = 30;
  static const double retryHeight = 48;
  static const double retrySide = 24;
}

/// The task list.
abstract final class TaskMeasures {
  static const double side = 16;
  static const double row = 68;
  static const double segments = 44;
  static const double segmentsTop = 4;
  static const double segmentsBottom = 8;
  static const double segmentsPad = 3;
  static const double segmentsRadius = 12;
  static const double segmentRadius = 9;

  /// How much of the foreground the chosen side is tinted with in the
  /// dark.
  static const double raisedTint = 0.16;
  static const title = TextSpec(size: 19, weight: 650, letterSpacing: -0.01);
  static const chosen = TextSpec(size: 15, weight: 600, tabular: true);
  static const other = TextSpec(size: 15, tabular: true);
  static const stage = TextSpec(size: 14);
  static const yours = TextSpec(size: 14, weight: 600);
}

/// The question before a new list of devices is begun.
abstract final class StartOverMeasures {
  static const double textTop = 6;
  static const double listTop = 28;
  static const double rowHeight = 52;
  static const double icon = 22;
  static const double iconGap = 14;
  static const line = TextSpec(size: 16.5, height: 1.4);
}

/// The line of what a bot did for a message, and the sheet of its steps.
/// The line of a send that waits, under what asked for it.
abstract final class SendLineMeasures {
  static const double height = 44;
  static const double gap = 8;
  static const double icon = 19;
  static const double chevron = 16;
  static const text = TextSpec(size: 16, weight: 600, height: 1.55);
  static const under = TextSpec(size: 15, height: 22 / 15);

  /// Above one that names a PC, under the line of a work.
  static const double namedTop = 10;
}

abstract final class WorkMeasures {
  static const double height = 26;

  /// With the gap above, what makes the line 44 to press.
  static const double reachBelow = 2;
  static const double gap = 7;
  static const double icon = 16;
  static const double chevron = 15;
  static const text = TextSpec(size: 14);
  static const title = TextSpec(size: 18, weight: 700);
  static const step = TextSpec(size: 15);
  static const code = TextSpec(size: 13, height: 1.45);
  static const time = TextSpec(size: 13, tabular: true);

  /// Above and below a step, so that 16 is between one and the next.
  static const double stepTop = 8;

  /// Between the name of a step, its command and what it put out.
  static const double lineGap = 2;

  /// From this text scale the time of a step is under its name.
  static const double timeBelowFrom = 1.6;
  static const double nest = 24;

  /// The most of the screen the sheet of steps takes.
  static const double sheet = 0.8;
}

/// A task's question, opened.
/// The one card a bot's question is drawn as.
abstract final class CardMeasures {
  static const double radius = 24;
  static const EdgeInsets padding = EdgeInsets.fromLTRB(20, 22, 20, 20);
  static const EdgeInsets donePadding = EdgeInsets.symmetric(
    horizontal: 20,
    vertical: 18,
  );

  /// At the largest text the card is wider and holds less room in it.
  static const double largeSide = 8;
  static const EdgeInsets largePadding = EdgeInsets.all(14);
  static const double underTop = 8;
  static const double documentsTop = 1;
  static const double document = 44;
  static const double documentIcon = 17;
  static const double documentGap = 6;
  static const double optionsTop = 20;
  static const double optionsGap = 8;
  static const double optionRadius = 17;
  static const EdgeInsets optionPadding = EdgeInsets.fromLTRB(17, 14, 16, 14);
  static const double chevron = 19;
  static const double chevronGap = 14;
  static const double resultTop = 1;
  static const double saidTop = 5;
  static const double check = 17;
  static const double checkGap = 8;
  static const question = TextSpec(
    size: 20,
    weight: 700,
    height: 1.36,
    letterSpacing: -0.028,
  );
  static const under = TextSpec(size: 15.5, height: 1.58);
  static const documentTitle = TextSpec(size: 14.5, weight: 500);
  static const option = TextSpec(
    size: 17,
    weight: 650,
    height: 1.4,
    letterSpacing: -0.02,
  );
  static const result = TextSpec(size: 14.5);
  static const doneQuestion = TextSpec(
    size: 15.5,
    weight: 500,
    letterSpacing: -0.015,
  );
  static const said = TextSpec(
    size: 17,
    weight: 650,
    height: 1.45,
    letterSpacing: -0.02,
  );
}

abstract final class QuestionMeasures {
  static const double boxTop = 14;
  static const double top = 22;
  static const double bottom = 24;
  static const outside = TextSpec(size: 14, height: 1.5);

  /// The line of a card's sources: tall enough to press.
  static const double sourceHeight = 44;
  static const double sourceGap = 8;
  static const double boxMin = 50;
  static const double boxRadius = 12;
  static const double boxSide = 14;
  static const double boxPadding = 13;
  static const double document = 52;
  static const double documentIcon = 19;
  static const double documentGap = 12;
  static const double timeGap = 8;
  static const box = TextSpec(size: 16);
  static const answeredBy = TextSpec(size: 15);
  static const documentTitle = TextSpec(size: 16);
  static const time = TextSpec(size: 14, tabular: true);
}

/// The lists of Cowork.
abstract final class CoworkMeasures {
  static const double segmentsTop = 2;
  static const double side = 16;

  /// The head over the rows of one day or one part.
  static const double headTop = 18;
  static const double headBottom = 4;
  static const head = TextSpec(size: 14, height: 1.5);

  /// A row of two lines.
  static const double row = 64;
  static const double rowTop = 8.5;
  static const double icon = 22;
  static const double iconTop = 16;
  static const double iconGap = 16;
  static const double asideGap = 10;
  static const title = TextSpec(size: 16.5, weight: 550, height: 1.5);
  static const under = TextSpec(size: 14.5, height: 1.5);
  static const aside = TextSpec(size: 13, height: 1.5);

  /// Past this text scale a row's two sides stand one under the other.
  static const double stackedScale = 1.6;

  /// A row of the tree.
  static const double treeRow = 48;
  static const double treeIcon = 21;
  static const double treeGap = 13;

  /// How far each level stands in.
  static const double indent = 34;
  static const double chevron = 18;
  static const double chevronReach = 48;
  static const name = TextSpec(size: 16.5, height: 1.5);
}

/// One page of Cowork, read.
abstract final class PageMeasures {
  static const double headerHeight = 64;
  static const double side = 20;
  static const double top = 4;
  static const double bottom = 34;
  static const title = TextSpec(size: 30, weight: 700, height: 1.25);
  static const double bylineTop = 10;
  static const double face = 24;
  static const double faceGap = 8;
  static const byline = TextSpec(size: 14, height: 1.5);
  static const double bodyTop = 14;

  static const double gap = 8;
  static const h1 = TextSpec(size: 25, weight: 700, height: 1.4);
  static const h2 = TextSpec(size: 21, weight: 650, height: 1.5);
  static const h3 = TextSpec(size: 17, weight: 650, height: 1.5);
  static const double headingTop = 24;
  static const double headingBottom = 6;
  static const text = TextSpec(size: 16, height: 1.55);
  static const line = TextSpec(size: 16.5, height: 1.5);
  static const code = TextSpec(size: 13.5, height: 1.5);
  static const double listRow = 40;
  static const double check = 22;
  static const double checkRadius = 6;
  static const double checkBorder = 1.7;
  static const double checkIcon = 15;
  static const double checkGap = 12;

  static const double noteRadius = 14;
  static const double notePadX = 15;
  static const double notePadY = 13;
  static const double noteIcon = 20;
  static const double noteGap = 11;

  /// How much of the brand colour a note is tinted with.
  static const double noteTint = 0.09;

  static const double cardHeight = 50;
  static const double cardRadius = 12;
  static const double cardPad = 14;
  static const double cardIcon = 21;
  static const double cardGap = 11;
  static const cardName = TextSpec(size: 16, height: 1.5);

  static const double quoteBar = 3;
  static const double boxRadius = 12;
  static const double boxPad = 12;
  static const cell = TextSpec(size: 14, height: 1.5);
  static const cellHead = TextSpec(size: 14, weight: 600, height: 1.5);
  static const double cellPadX = 12;
  static const double cellPadY = 6;

  /// The widest a column grows before its words wrap.
  static const double cellMost = 240;
}

/// The screen a new task is written on, and the sheets it chooses from.
abstract final class NewTaskMeasures {
  static const double bar = 60;
  static const double closeStart = 2;
  static const double closeSize = 44;
  static const double closeIcon = 24;
  static const double side = 16;
  static const double make = 40;
  static const double makeSide = 19;
  static const double titleTop = 12;
  static const double textGap = 10;
  static const double chip = 44;
  static const double chipSide = 15;
  static const double chipRadius = 12;
  static const double chipGap = 8;
  static const double chipInner = 7;
  static const double chipIcon = 16;
  static const double chipFace = 24;
  static const double orgMark = 18;
  static const double orgMarkRadius = 5;
  static const double orgMarkTint = 0.13;
  static const double rowsBottom = 12;
  static const double sheetRadius = 20;
  static const double sheetTop = 10;
  static const double option = 56;
  static const double optionSide = 20;
  static const double optionGap = 14;
  static const double optionFace = 36;
  static const double optionIcon = 20;
  static const double search = 46;
  static const double searchTop = 6;
  static const double searchBottom = 8;
  static const double searchPad = 15;
  static const double searchLine = 11;
  static const double searchIcon = 16;
  static const double searchGap = 10;
  static const double calendarSide = 16;
  static const double calendarTop = 6;
  static const double month = 48;
  static const double weekday = 32;
  static const double day = 48;
  static const double monthIcon = 22;
  static const title = TextSpec(size: 22, weight: 650, height: 30 / 22);
  static const text = TextSpec(size: 16, height: 26 / 16);
  static const makeLabel = TextSpec(size: 15.5, weight: 600);
  static const chosen = TextSpec(size: 15, weight: 500);
  static const unset = TextSpec(size: 15);
  static const orgInitial = TextSpec(size: 11, weight: 600);
  static const name = TextSpec(size: 16);
  static const monthName = TextSpec(size: 17, weight: 600, tabular: true);
  static const weekdayName = TextSpec(size: 13);
  static const date = TextSpec(size: 16, tabular: true);
  static const chosenDate = TextSpec(size: 16, weight: 600, tabular: true);
}

abstract final class CommentMeasures {
  /// The button beside a comment's time, which reaches past the row.
  static const double more = 44;
  static const double moreIcon = 20;
  static const double moreTop = -10;
  static const double moreEnd = -12;
  static const double side = 16;
  static const double top = 22;
  static const double bottom = 24;
  static const double gap = 22;
  static const double face = 32;
  static const double faceGap = 12;
  static const double nameLine = 24;
  static const double timeGap = 8;
  static const double textTop = 2;
  static const double boxTop = 18;
  static const double boxMin = 50;
  static const double boxRadius = 12;

  /// With the 4 that an outlined field adds, the words start 14 inside
  /// the border.
  static const double boxSide = 11;
  static const double boxPadding = 13;
  static const double problemTop = 10;
  static const double openHeight = 44;
  static const double openSide = 14;
  static const double openRadius = 12;
  static const double openEnd = 10;
  static const double openGap = 8;
  static const title = TextSpec(
    size: 22,
    weight: 680,
    height: 1.35,
    letterSpacing: -0.015,
  );
  static const name = TextSpec(size: 15.5, weight: 600);
  static const time = TextSpec(size: 13.5, tabular: true);
  static const text = TextSpec(size: 16, height: 1.5);
  static const box = TextSpec(size: 16);
  static const note = TextSpec(size: 14, height: 1.5);
  static const open = TextSpec(size: 15, weight: 550);
}

/// The screen of one task.
abstract final class TaskScreenMeasures {
  static const double bar = 64;
  static const double orgStart = 48;
  static const double end = 4;
  static const double markGap = 7;
  static const double headIcon = 18;
  static const double more = 44;
  static const double moreIcon = 24;
  static const double side = 16;
  static const double top = 22;
  static const double bottom = 28;
  static const double titleBottom = 8;
  static const double label = 88;
  static const double row = 44;
  static const double valueGap = 9;
  static const double face = 26;
  static const double glyph = 18;
  static const double chevron = 18;
  static const double rowsBottom = 8;
  static const double textTop = 16;
  static const double cardTop = 20;
  static const double sectionTop = 20;
  static const double section = 44;
  static const double documentsTop = 8;
  static const double commentsTop = 8;
  static const double boxTop = 22;
  static const double sheetTop = 10;
  static const double sheetBottom = 6;
  static const double sheetRow = 56;
  static const double withdrawSide = 16;
  static const double sheetSide = 20;
  static const double sheetGap = 14;
  static const double sheetIcon = 22;
  static const double sheetScrim = 0.32;
  static const double headSide = 4;
  static const orgName = TextSpec(size: 15);
  static const rowLabel = TextSpec(size: 15.5);
  static const value = TextSpec(size: 15.5);
  static const yours = TextSpec(size: 15.5, weight: 650);
  static const text = TextSpec(size: 16, height: 1.55);
  static const heading = TextSpec(size: 17, weight: 650);
  static const count = TextSpec(size: 15);
  static const sheetName = TextSpec(size: 17);
}

abstract final class OrgFilterMeasures {
  static const double target = 44;
  static const double chip = 34;
  static const double start = 13;
  static const double end = 10;
  static const double gap = 7;
  static const double bottom = 2;
  static const double chevron = 16;
  static const double mark = 26;
  static const name = TextSpec(size: 14.5, weight: 550);
  static const count = TextSpec(size: 15, tabular: true);
}

/// Asking whether to share a task's documents too.
abstract final class ShareMeasures {
  static const title = TextSpec(
    size: 20,
    weight: 650,
    height: 1.35,
    letterSpacing: -0.02,
  );
  static const double listTop = 14;
  static const double row = 52;
  static const role = TextSpec(size: 14.5);
}

/// The list of whom to call, and the box a comment is changed in.
abstract final class MentionMeasures {
  static const double row = 52;
  static const double shown = 4;
  static const double side = 18;
  static const double gap = 12;
  static const double face = 32;
  static const double top = 6;
  static const double bottom = 2;
  static const name = TextSpec(size: 16);

  static const double dockTop = 6;
  static const double listBottom = 8;
  static const double dockBottom = 10;
  static const double head = 44;
  static const headWords = TextSpec(size: 14.5, weight: 600);
  static const double headEnd = 4;
  static const double stop = 20;
  static const double boxMargin = 12;
  static const double boxRadius = 18;
  static const double boxPadding = 4;
  static const double send = 44;
  static const double sendRadius = 13;
  static const double sendIcon = 20;
  static const words = TextSpec(size: 16, height: 1.5);
  static const double wordsStart = 12;
  static const double wordsEnd = 8;
  static const double wordsTop = 10;
}

/// A message being written, read and answered.
abstract final class MessageMeasures {
  /// The text scale from which a recipient's organization has a line
  /// of its own.
  static const double largeTextScale = 1.6;

  static const double scrim = 0.32;
  static const double sheetTop = 292;
  static const double searchingTop = 15;
  static const double row = 56;
  static const double face = 42;
  static const double searchTop = 16;
  static const double searchBottom = 10;
  static const double chipFace = 24;
  static const double chipInner = 7;
  static const double chipBottom = 16;
  static const double textTop = 12;
  static const double textBottom = 10;

  static const double head = 64;
  static const double headSide = 4;
  static const double headFace = 44;
  static const double headGap = 12;
  static const double timeGap = 8;
  static const double listTop = 22;
  static const double listSide = 16;
  static const double listBottom = 28;
  static const double said = 22;
  static const double saidFace = 32;
  static const double saidGap = 12;
  static const double bodyTop = 10;
  static const double problemTop = 6;
  static const double box = 50;
  static const double boxSide = 14;
  static const double boxRadius = 12;
  static const double dockTop = 8;
  static const double dockBottom = 10;
  static const double dockSide = 12;
  static const double dockPad = 4;
  static const double dockRadius = 18;
  static const dockText = EdgeInsets.fromLTRB(12, 10, 8, 10);
  static const int dockLines = 8;
  static const double send = 44;
  static const double sendRadius = 13;
  static const double sendIcon = 20;

  static const text = TextSpec(size: 16, height: 1.625);
  static const person = TextSpec(size: 16);
  static const org = TextSpec(size: 14.5);
  static const title = TextSpec(size: 17, weight: 650, height: 1.353);
  static const time = TextSpec(size: 14, tabular: true);
  static const name = TextSpec(size: 15.5, weight: 600);
  static const saidTime = TextSpec(size: 13.5, tabular: true);
  static const body = TextSpec(size: 16, height: 1.5);
}
