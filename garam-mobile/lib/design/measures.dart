/// Every size, gap and text setting of the approved drawings, in logical
/// pixels. A screen names one of these and writes no number of its own.
/// lib/design's scale does not hold them, so they are kept here.
library;

import 'type.dart';

abstract final class BodyMeasures {
  static const text = TextSpec(size: 16);
}

abstract final class HeaderMeasures {
  static const double minHeight = 60;
  static const double start = 16;
  static const double end = 8;

  /// How far the title grows with the phone's text size.
  static const double maxTextScale = 1.6;
  static const title = TextSpec(
    size: 27,
    weight: 700,
    height: 1,
    letterSpacing: -0.02,
  );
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
  static const double selectedStroke = 2.1;
  static const double labelGap = 3;

  /// As the system's own bars, the labels grow only so far.
  static const double maxTextScale = 1.3;

  /// The most an iPhone leaves under the menu, inside the inset the
  /// system reports for its home bar.
  static const double iosBottom = 26;
  static const label = TextSpec(size: 11.5, weight: 500, height: 1.2);
  static const selectedLabel = TextSpec(size: 11.5, weight: 650, height: 1.2);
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
  static const double followWithin = 40;
  static const text = TextSpec(size: 16, height: 1.55);
  static const time = TextSpec(size: 13.5, height: 1.55, tabular: true);
  static const status = TextSpec(size: 13.5, height: 1.55);
  static const code = TextSpec(size: 13.5);
}

abstract final class ComposerMeasures {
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
