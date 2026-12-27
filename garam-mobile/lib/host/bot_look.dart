/// What a bot is drawn with, by the names of lib/design's character kit
/// (ADR-0403).
library;

enum BotColor { indigo, amber, teal, orange, rose, lime }

enum BotFace { glasses }

enum BotHeadwear { headset, hardhat, cap, beanie, antenna }

enum BotTool { clipboard, magnifier, wrench, pencil }

final class BotLook {
  const BotLook(this.color, {this.face, this.head, this.tool});

  final BotColor color;
  final BotFace? face;
  final BotHeadwear? head;
  final BotTool? tool;
}
