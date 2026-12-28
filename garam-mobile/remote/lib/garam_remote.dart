/// What an owner's devices sign and seal for each other, for the phone
/// app (specs/remote-devices). It stores nothing, opens no connection and
/// draws nothing.
library;

export 'src/approval.dart' hide checkNumber;
export 'src/at_rest.dart';
export 'src/codec.dart'
    show Hash, Json, RandomId, fromBase64, toBase64, validName;
export 'src/device.dart';
export 'src/device_list.dart';
export 'src/document.dart' show Signed;
export 'src/envelope.dart';
export 'src/key_document.dart' hide opensSuite;
export 'src/keys.dart'
    show
        AgreementKey,
        NewAgreementKey,
        ReadAgreementKey,
        SigningKey,
        WipeBytes,
        newAgreementKey,
        provesItself;
export 'src/numbers.dart' hide isPast;
export 'src/offer.dart' show ListPlace, Way;
export 'src/refusal.dart';
export 'src/send.dart' hide sendDocument;
export 'src/space.dart';
export 'src/word.dart' hide readWord;
