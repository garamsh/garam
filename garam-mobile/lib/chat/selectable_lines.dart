import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';

/// Text to select and copy. Flutter joins what it copies from several
/// blocks with nothing between them, so the line breaks are put back.
class SelectableLines extends StatefulWidget {
  const SelectableLines({super.key, required this.child});

  final Widget child;

  @override
  State<SelectableLines> createState() => _SelectableLinesState();
}

class _SelectableLinesState extends State<SelectableLines> {
  final _blocks = _JoinedByLine();

  @override
  void dispose() {
    _blocks.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => SelectionArea(
    child: SelectionContainer(delegate: _blocks, child: widget.child),
  );
}

class _JoinedByLine extends StaticSelectionContainerDelegate {
  @override
  SelectedContent? getSelectedContent() {
    final parts = [
      for (final block in selectables) ?block.getSelectedContent()?.plainText,
    ];
    return parts.isEmpty ? null : SelectedContent(plainText: parts.join('\n'));
  }
}
