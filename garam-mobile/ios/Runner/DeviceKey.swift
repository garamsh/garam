import Flutter
import Security

// The P-256 key the session is proved with (lib/auth/device_key.dart),
// made in the Secure Enclave. A simulator has none, so there the
// Keychain keeps it.
enum DeviceKey {
  private static let tag = Data("sh.garam.mobile.session".utf8)

  static func register(with messenger: FlutterBinaryMessenger) {
    FlutterMethodChannel(name: "sh.garam.mobile/key", binaryMessenger: messenger)
      .setMethodCallHandler { call, result in
        do {
          switch call.method {
          case "publicPoint":
            result(FlutterStandardTypedData(bytes: try publicPoint()))
          case "sign":
            let message = (call.arguments as! FlutterStandardTypedData).data
            result(FlutterStandardTypedData(bytes: try sign(message)))
          case "delete":
            SecItemDelete(query() as CFDictionary)
            result(nil)
          default:
            result(FlutterMethodNotImplemented)
          }
        } catch {
          result(FlutterError(code: "key", message: "\(error)", details: nil))
        }
      }
  }

  private static func query() -> [CFString: Any] {
    [
      kSecClass: kSecClassKey,
      kSecAttrApplicationTag: tag,
      kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom,
    ]
  }

  private static func find() -> SecKey? {
    var wanted = query()
    wanted[kSecReturnRef] = true
    var found: CFTypeRef?
    guard SecItemCopyMatching(wanted as CFDictionary, &found) == errSecSuccess else {
      return nil
    }
    return (found as! SecKey)
  }

  private static func make() throws -> SecKey {
    var error: Unmanaged<CFError>?
    #if targetEnvironment(simulator)
      let flags: SecAccessControlCreateFlags = []
    #else
      let flags: SecAccessControlCreateFlags = .privateKeyUsage
    #endif
    guard
      let access = SecAccessControlCreateWithFlags(
        nil, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly, flags, &error)
    else { throw error!.takeRetainedValue() }
    var attributes: [CFString: Any] = [
      kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom,
      kSecAttrKeySizeInBits: 256,
      kSecPrivateKeyAttrs: [
        kSecAttrIsPermanent: true,
        kSecAttrApplicationTag: tag,
        kSecAttrAccessControl: access,
      ] as [CFString: Any],
    ]
    #if !targetEnvironment(simulator)
      attributes[kSecAttrTokenID] = kSecAttrTokenIDSecureEnclave
    #endif
    guard let key = SecKeyCreateRandomKey(attributes as CFDictionary, &error) else {
      throw error!.takeRetainedValue()
    }
    return key
  }

  private static func publicPoint() throws -> Data {
    let key = try find() ?? make()
    var error: Unmanaged<CFError>?
    guard
      let point = SecKeyCopyExternalRepresentation(SecKeyCopyPublicKey(key)!, &error)
    else { throw error!.takeRetainedValue() }
    return point as Data
  }

  private static func sign(_ message: Data) throws -> Data {
    let key = try find() ?? make()
    var error: Unmanaged<CFError>?
    guard
      let signature = SecKeyCreateSignature(
        key, .ecdsaSignatureMessageX962SHA256, message as CFData, &error)
    else { throw error!.takeRetainedValue() }
    return signature as Data
  }
}
