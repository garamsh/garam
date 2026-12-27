/// Why something of the format is refused, by the names of the
/// specification.
enum Refusal implements Exception {
  // A document.
  form('form'),
  size('size'),
  version('version'),
  signature('signature'),
  account('account'),
  device('device'),

  // An entry of the list, or the list as a whole.
  first('first'),
  previous('previous'),
  signer('signer'),
  signerKind('signer_kind'),
  deviceKnown('device_known'),
  deviceUnknown('device_unknown'),
  tooMany('too_many'),
  fork('fork'),
  older('older'),

  // A key document.
  sequenceLow('sequence_low'),
  sequenceSame('sequence_same'),

  // A step of an approval.
  offer('offer'),
  kind('kind'),
  code('code'),
  proof('proof'),
  commit('commit'),
  number('number'),
  tries('tries'),
  approvalList('approval_list'),

  /// It came after its time, or a second time where it is worth something
  /// once.
  ended('ended'),

  // An envelope.
  recipient('recipient'),
  sender('sender'),
  role('role'),
  listUnknown('list_unknown'),
  suite('suite'),
  ciphertext('ciphertext'),
  envelopeClass('class'),
  clock('clock'),
  notEnded('not_ended'),
  seen('seen'),
  key('key'),
  open('open'),
  unknownWord('unknown_word'),
  word('word'),

  // A word that was opened.
  numberUsed('number_used'),
  idUsed('id_used'),

  /// The send has no such button.
  approval('approval'),

  /// The word was taken before: it gets the receipt it got then, and
  /// nothing is done.
  again('again');

  const Refusal(this.reason);

  final String reason;

  @override
  String toString() => 'refused: $reason';
}
