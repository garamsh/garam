/// The steps of one work, put together from a PC's `steps` words
/// (`specs/remote-devices` §10.2).
library;

import 'dart:convert';

import 'package:garam_remote/garam_remote.dart' show Hash, Json, RandomId;

import '../chat.dart';

class StepsReading {
  StepsReading(this.host, this.chat, this.work);

  final Hash host;

  /// The IDs at the PC.
  final String chat;
  final String work;

  /// The steps by their IDs, in the order the PC first told them.
  final _steps = <String, Json>{};
  int? _number;
  RandomId? _asked;

  /// Set once an answer came that left nothing to be asked for.
  var whole = false;

  /// The data of the next `steps.get`, which is told apart by [id].
  Json ask(RandomId id) {
    _asked = id;
    return {'work': work, 'after': ?_number};
  }

  /// Takes the answer to the latest request. Returns false for another.
  bool take(Json data, {required RandomId answers}) {
    if (answers.text != _asked?.text) return false;
    _asked = null;
    _number = data['number']! as int;
    for (final step in (data['steps']! as List<Object?>).cast<Json>()) {
      _steps[step['id']! as String] = step;
    }
    whole = data['more'] != true;
    return true;
  }

  List<WorkStep> get steps => [for (final step in _steps.values) _step(step)];

  static WorkStep _step(Json step) {
    String? said(String name) => switch (step[name]) {
      final String text when text.isNotEmpty => text,
      _ => null,
    };
    final output = said('output');
    return WorkStep(
      id: step['id']! as String,
      title: said('title') ?? said('name') ?? said('tool') ?? '',
      state: StepStatus.values.asNameMap()[step['state']] ?? StepStatus.running,
      nested: said('parent') != null,
      command: said('command'),
      output: output,
      outputCut:
          (step['outputBytes'] as int? ?? 0) > utf8.encode(output ?? '').length,
      exitCode: step['exitCode'] as int?,
      lasted: _lasted(step['startedAt'], step['endedAt']),
    );
  }

  /// From the milliseconds a PC tells; null where either is missing.
  static Duration? _lasted(Object? started, Object? ended) =>
      started is int && ended is int && started > 0 && ended >= started
      ? Duration(milliseconds: ended - started)
      : null;
}
