/// A message being written, apart from the screen that draws it. It is
/// held in memory alone, so closing a screen keeps what was written.
library;

import 'dart:convert';

import 'package:flutter/material.dart';

import '../api/new_id.dart';
import '../l10n/app_localizations.dart';
import 'messages_port.dart';

class MessageDraft extends ChangeNotifier {
  final words = TextEditingController();

  /// Whom it is to, where it is chosen with it.
  Recipient? _to;
  Recipient? get to => _to;
  set to(Recipient? to) {
    _to = to;
    problem = null;
    notifyListeners();
  }

  var sending = false;

  /// What is said under it where it did not go.
  String? problem;

  /// The ID of what was last sent, kept while that is unchanged so that
  /// sending it again sends one message.
  String? _id, _sent;
  var _gone = false;

  /// Whether there are words that can be sent.
  bool get ready => !sending && words.text.trim().isNotEmpty;

  /// Sends the words to [to] of [org], answering what was kept, or null
  /// where nothing was told to be. A second press while one is on its
  /// way sends nothing.
  Future<DirectMessage?> send(
    MessagesPort port,
    String org,
    String to,
    Words said,
  ) async {
    final body = words.text.trim();
    if (sending || body.isEmpty) return null;
    if (utf8.encode(body).length > messageByteLimit) {
      problem = said.messageTooLong;
      notifyListeners();
      return null;
    }
    final what = '$org\n$to\n$body';
    if (what != _sent) _id = null;
    _sent = what;
    sending = true;
    problem = null;
    notifyListeners();
    DirectMessage? kept;
    try {
      kept = await port.send(
        org,
        to: to,
        requestId: _id ??= newId(),
        body: body,
      );
    } on NotSent catch (not) {
      if (not.why == SendWhy.reused) _id = null;
      problem = switch (not.why) {
        SendWhy.unsure => said.messageUnsure,
        SendWhy.unavailable => said.messageUnavailable,
        SendWhy.limit => said.messageLimit,
        SendWhy.reused || SendWhy.other => said.messageFailed,
      };
    }
    if (_gone) return kept;
    sending = false;
    if (kept != null) {
      _id = _sent = null;
      _to = null;
      words.clear();
    }
    notifyListeners();
    return kept;
  }

  @override
  void dispose() {
    _gone = true;
    words.dispose();
    super.dispose();
  }
}
