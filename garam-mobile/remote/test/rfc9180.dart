/// The vectors of RFC 9180 for the base mode with DHKEM(X25519,
/// HKDF-SHA256) and HKDF-SHA256, the first message of each: from
/// test-vectors.json of github.com/cfrg/draft-irtf-cfrg-hpke at
/// 5f503c564da00b0687b3de75f1dfbdfc4079ad31.
library;

typedef Rfc9180 = ({
  int aead,
  String info,
  String recipientPrivate,
  String oncePrivate,
  String recipient,
  String enc,
  String shared,
  String key,
  String nonce,
  String aad,
  String plaintext,
  String ciphertext,
});

const rfc9180 = <Rfc9180>[
  (
    aead: 2,
    info: '4f6465206f6e2061204772656369616e2055726e',
    recipientPrivate:
        '497b4502664cfea5d5af0b39934dac72242a74f8480451e1aee7d6a53320333d',
    oncePrivate:
        '179d4b53b6365c45b600c4163b61d95cbc2f4d9e36f1695558dce265ab8bab11',
    recipient:
        '430f4b9859665145a6b1ba274024487bd66f03a2dd577d7753c68d7d7d00c00c',
    enc: '6c93e09869df3402d7bf231bf540fadd35cd56be14f97178f0954db94b7fc256',
    shared: '3101c54c3a4f87439eaac080699ed9bbcc726ffe44e860c0424ccb7e3e2ead7b',
    key: 'f50b0609186798729ed0564b36ef2ef8044f1f9d05636874d1f46c819c7a669f',
    nonce: '151d9929e2449747889bc923',
    aad: '436f756e742d30',
    plaintext: '4265617574792069732074727574682c20747275746820626561757479',
    ciphertext: 'e5d84cd531cfb583096e7cfa9641bd3079cf3a91cda813c52deb5f512be9931980a41de125a925cdad859d5b7a',
  ),
  (
    aead: 3,
    info: '4f6465206f6e2061204772656369616e2055726e',
    recipientPrivate:
        '8057991eef8f1f1af18f4a9491d16a1ce333f695d4db8e38da75975c4478e0fb',
    oncePrivate:
        'f4ec9b33b792c372c1d2c2063507b684ef925b8c75a42dbcbf57d63ccd381600',
    recipient:
        '4310ee97d88cc1f088a5576c77ab0cf5c3ac797f3d95139c6c84b5429c59662a',
    enc: '1afa08d3dec047a643885163f1180476fa7ddb54c6a8029ea33f95796bf2ac4a',
    shared: '0bbe78490412b4bbea4812666f7916932b828bba79942424abb65244930d69a7',
    key: 'ad2744de8e17f4ebba575b3f5f5a8fa1f69c2a07f6e7500bc60ca6e3e3ec1c91',
    nonce: '5c4d98150661b848853b547f',
    aad: '436f756e742d30',
    plaintext: '4265617574792069732074727574682c20747275746820626561757479',
    ciphertext: '1c5250d8034ec2b784ba2cfd69dbdb8af406cfe3ff938e131f0def8c8b60b4db21993c62ce81883d2dd1b51a28',
  ),
];
