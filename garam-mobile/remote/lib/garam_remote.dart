/// What an owner's devices sign and seal for each other, for the phone
/// app (specs/remote-devices). It stores nothing, opens no connection and
/// draws nothing.
library;

export 'src/keys.dart'
    show AgreementKey, ReadAgreementKey, SigningKey, newAgreementKey;
