import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/document.dart' show Purpose;
import 'package:test/test.dart';

import 'cast.dart';

void main() {
  test("what a phone approves is what the host's own rows give", () async {
    final cases = casesOf(vectors<Object>('send-approvals.json'));
    final c = await newCast();
    final approved = <bool>{};
    for (final one in cases) {
      final send = one['send']! as Json;
      final button = send['button'];
      // What a host is shown to refuse has buttons a viewer cannot name.
      if (button != 'allow_once' && button != 'reject_once') continue;
      final approval = SendApproval(
        account: send['account']! as String,
        allows: button == 'allow_once',
        card: send['card']! as String,
        device: Hash.read(send['device']),
        digest: send['digest']! as String,
        host: Hash.read(send['host']),
        value: Hash.read(send['value']),
      );
      final document = approval.document;
      expect(
        Purpose.send.hash([document]).text,
        one['challenge'],
        reason: '${one['name']}',
      );
      final signature = await approval.sign(c.phone.approval);
      final point = c.phone.approval.publicKey;
      expect(Signed(document, signature).isBy(point, Purpose.send), isTrue);
      expect(Signed(document, signature).isBy(point, Purpose.offer), isFalse);

      // The phone's own approval in the vectors, as Go signed it.
      if (one['refused'] != null) continue;
      final key = Device.of(one['device']).approvalKey!;
      if (key.algorithm != 'p256') continue;
      final given = (one['approval']! as Json)['signature'];
      expect(
        Signed(document, fromBase64(given)).isBy(key.key, Purpose.send),
        isTrue,
      );
      approved.add(approval.allows);
    }
    expect(approved, {true, false}, reason: 'the vectors hold both answers');
  });
}
