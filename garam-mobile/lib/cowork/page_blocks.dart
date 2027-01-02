import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'page_body.dart';

typedef OnLink = void Function(String address);

/// One block of a page's words.
class BlockView extends StatelessWidget {
  const BlockView(this.block, {super.key, required this.onLink});

  final BodyBlock block;
  final OnLink onLink;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final body = PageMeasures.text.style(palette.foreground);
    final line = PageMeasures.line.style(palette.foreground);
    Widget words(String text, TextStyle style, {TextAlign? align}) =>
        MarkedWords(text, style: style, align: align, onLink: onLink);
    Widget gapped(Widget child) => Padding(
      padding: const EdgeInsets.symmetric(vertical: PageMeasures.gap / 2),
      child: child,
    );
    Widget marked(Widget mark, Widget text) => ConstrainedBox(
      constraints: const BoxConstraints(minHeight: PageMeasures.listRow),
      child: Row(
        children: [
          mark,
          const SizedBox(width: PageMeasures.checkGap),
          Expanded(child: text),
        ],
      ),
    );

    return switch (block) {
      Heading(:final level, :final text) => Padding(
        padding: const EdgeInsets.only(
          top: PageMeasures.headingTop,
          bottom: PageMeasures.headingBottom,
        ),
        child: Semantics(
          header: true,
          child: words(
            text,
            switch (level) {
              1 => PageMeasures.h1,
              2 => PageMeasures.h2,
              _ => PageMeasures.h3,
            }.style(palette.foreground),
          ),
        ),
      ),
      Paragraph(:final text) => gapped(words(text, body)),
      ListLine(:final text, :final mark) => marked(
        SizedBox(
          width: PageMeasures.check,
          child: Text(
            mark == null ? '•' : '$mark.',
            textAlign: TextAlign.center,
            softWrap: false,
            overflow: TextOverflow.visible,
            style: line,
          ),
        ),
        words(text, line),
      ),
      TodoLine(:final text, :final done) => MergeSemantics(
        child: marked(
          CheckMark(done),
          words(
            text,
            done
                ? line.copyWith(
                    color: palette.mutedForeground,
                    decoration: TextDecoration.lineThrough,
                  )
                : line,
          ),
        ),
      ),
      Quote(:final text) => gapped(
        Container(
          padding: const EdgeInsets.only(left: PageMeasures.boxPad),
          decoration: BoxDecoration(
            border: Border(
              left: BorderSide(
                color: palette.input,
                width: PageMeasures.quoteBar,
              ),
            ),
          ),
          child: words(text, PageMeasures.text.style(palette.mutedForeground)),
        ),
      ),
      // Nothing under it, so that a heading stands as far from it as
      // from a list.
      Note(:final text) => Padding(
        padding: const EdgeInsets.only(top: PageMeasures.gap / 2),
        child: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: PageMeasures.notePadX,
            vertical: PageMeasures.notePadY,
          ),
          decoration: BoxDecoration(
            color: Color.alphaBlend(
              palette.brand.withValues(alpha: PageMeasures.noteTint),
              palette.background,
            ),
            borderRadius: BorderRadius.circular(PageMeasures.noteRadius),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: PageMeasures.noteGap,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Line(
                  LineIcon.bulb,
                  size: PageMeasures.noteIcon,
                  color: palette.brand,
                ),
              ),
              Expanded(child: words(text, body)),
            ],
          ),
        ),
      ),
      Code(:final text) => gapped(
        Container(
          width: double.infinity,
          decoration: BoxDecoration(
            color: palette.muted,
            borderRadius: BorderRadius.circular(PageMeasures.boxRadius),
          ),
          child: SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.all(PageMeasures.boxPad),
            child: Text(
              text,
              style: PageMeasures.code
                  .style(palette.foreground)
                  .copyWith(fontFamily: 'monospace'),
            ),
          ),
        ),
      ),
      Rule() => gapped(Divider(height: 1, color: palette.border)),
      BodyTable(:final rows, :final align) => gapped(
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Table(
            defaultColumnWidth: const IntrinsicColumnWidth(),
            border: TableBorder.all(color: palette.border),
            children: [
              for (final (at, row) in rows.indexed)
                TableRow(
                  children: [
                    for (final (column, cell) in row.indexed)
                      _cell(
                        words(
                          cell,
                          (at == 0 ? PageMeasures.cellHead : PageMeasures.cell)
                              .style(palette.foreground),
                          align: switch (align[column]) {
                            CellAlign.start => TextAlign.left,
                            CellAlign.center => TextAlign.center,
                            CellAlign.end => TextAlign.right,
                          },
                        ),
                      ),
                  ],
                ),
            ],
          ),
        ),
      ),
      PageLine(:final title, :final id) => PageCard(
        icon: LineIcon.document,
        name: title.isEmpty ? Words.of(context).coworkUntitled : title,
        onTap: () => onLink('node:$id'),
      ),
      FileLine(:final name) => PageCard.file(name: name),
    };
  }

  static Widget _cell(Widget child) => ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: PageMeasures.cellMost),
    child: Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: PageMeasures.cellPadX,
        vertical: PageMeasures.cellPadY,
      ),
      // As wide as its column, so that it can be aligned in it.
      child: SizedBox(width: double.infinity, child: child),
    ),
  );
}

/// A to-do's box.
class CheckMark extends StatelessWidget {
  const CheckMark(this.done, {super.key});

  final bool done;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Semantics(
      label: done ? words.coworkChecked : words.coworkUnchecked,
      child: Container(
        width: PageMeasures.check,
        height: PageMeasures.check,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: done ? palette.brand : null,
          borderRadius: BorderRadius.circular(PageMeasures.checkRadius),
          border: Border.all(
            color: done ? palette.brand : palette.input,
            width: PageMeasures.checkBorder,
          ),
        ),
        child: done
            ? Line(
                LineIcon.check,
                size: PageMeasures.checkIcon,
                color: palette.brandForeground,
              )
            : null,
      ),
    );
  }
}

/// A file the page holds, or a page under it.
class PageCard extends StatelessWidget {
  const PageCard({
    super.key,
    required this.icon,
    required this.name,
    this.aside,
    this.onTap,
  });

  const PageCard.file({super.key, required this.name, this.aside})
    : icon = LineIcon.paperclip,
      onTap = null;

  final LineIcon icon;
  final String name;
  final String? aside;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(PageMeasures.cardRadius);
    return Padding(
      padding: const EdgeInsets.only(bottom: PageMeasures.gap),
      child: MergeSemantics(
        child: Semantics(
          button: onTap != null,
          child: InkWell(
            onTap: onTap,
            borderRadius: radius,
            child: Container(
              constraints: const BoxConstraints(
                minHeight: PageMeasures.cardHeight,
              ),
              padding: const EdgeInsets.symmetric(
                horizontal: PageMeasures.cardPad,
              ),
              decoration: BoxDecoration(
                border: Border.all(color: palette.border),
                borderRadius: radius,
              ),
              child: Row(
                spacing: PageMeasures.cardGap,
                children: [
                  Line(
                    icon,
                    size: PageMeasures.cardIcon,
                    color: palette.mutedForeground,
                  ),
                  Expanded(
                    child: Text(
                      name,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: PageMeasures.cardName.style(palette.foreground),
                    ),
                  ),
                  if (aside case final aside?)
                    Text(
                      aside,
                      style: PageMeasures.byline.style(palette.mutedForeground),
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// A page with no words of its own to show.
class CoworkEmptyPage extends StatelessWidget {
  const CoworkEmptyPage(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: PageMeasures.gap),
    child: Text(
      text,
      style: PageMeasures.text.style(paletteOf(context).mutedForeground),
    ),
  );
}

/// The words of a line with their marks. A link is opened only when it
/// is pressed, and one that goes nowhere allowed is words alone.
class MarkedWords extends StatefulWidget {
  const MarkedWords(
    this.text, {
    super.key,
    this.markMentions = false,
    required this.style,
    required this.onLink,
    this.align,
  });

  final String text;

  /// Whether a named person's name stands out, as in a comment.
  final bool markMentions;
  final TextStyle style;
  final TextAlign? align;
  final OnLink onLink;

  @override
  State<MarkedWords> createState() => _MarkedWordsState();
}

class _MarkedWordsState extends State<MarkedWords> {
  final _taps = <TapGestureRecognizer>[];

  void _drop() {
    for (final tap in _taps) {
      tap.dispose();
    }
    _taps.clear();
  }

  @override
  void dispose() {
    _drop();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    _drop();
    final palette = paletteOf(context);
    final spans = readSpans(widget.text, picture: Words.of(context).picture);
    return Text.rich(
      style: widget.style,
      textAlign: widget.align,
      TextSpan(
        children: [
          for (final span in spans) _span(span, palette.brand, palette.muted),
        ],
      ),
    );
  }

  TextSpan _span(Span span, Color brand, Color box) {
    final address = span.link;
    final named = widget.markMentions && span.mention;
    TapGestureRecognizer? tap;
    if (address != null && readLink(address) != null) {
      tap = TapGestureRecognizer()..onTap = () => widget.onLink(address);
      _taps.add(tap);
    }
    return TextSpan(
      text: span.text,
      recognizer: tap,
      style: TextStyle(
        fontWeight: span.bold || named ? FontWeight.w600 : null,
        fontVariations: span.bold
            ? const [FontVariation('wght', 600)]
            : named
            ? const [FontVariation('wght', 550)]
            : null,
        fontStyle: span.italic ? FontStyle.italic : null,
        fontFamily: span.code ? 'monospace' : null,
        backgroundColor: span.code ? box : null,
        color: tap != null || named ? brand : null,
        decoration: TextDecoration.combine([
          if (span.struck) TextDecoration.lineThrough,
          if (tap != null) TextDecoration.underline,
          ?widget.style.decoration,
        ]),
        decorationColor: tap == null ? null : brand,
      ),
    );
  }
}
