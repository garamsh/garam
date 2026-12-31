import Flutter
import LocalAuthentication
import Security

// The keys this phone has as one of the account's devices
// (lib/devices/phone_keys.dart). The two P-256 keys are made in the
// Secure Enclave; the receiving key, which the Enclave cannot hold, is
// in the keychain. All are for this device alone and in no backup. A
// simulator has no Enclave and asks for nobody.
enum PhoneKeys {
  private static let service = "sh.garam.mobile.receiving"
  private static let owners = "sh.garam.mobile.keys-owner"
  private static let second = "b."
  // A signature waits for the person, so it has a line of its own: the
  // other keys serve while the system asks.
  private static let signing = DispatchQueue(label: "sh.garam.mobile.signing")
  private static let queue = DispatchQueue(label: "sh.garam.mobile.device-keys")

  private struct Refused: Error {
    let code: String
    let message: String
  }

  static func register(with messenger: FlutterBinaryMessenger) {
    FlutterMethodChannel(name: "sh.garam.mobile/device-keys", binaryMessenger: messenger)
      .setMethodCallHandler { call, result in
        (call.method == "sign" ? signing : queue).async {
          let answer: Any?
          do {
            answer = try handle(call.method, call.arguments as? [String: Any] ?? [:])
          } catch let refused as Refused {
            answer = FlutterError(code: refused.code, message: refused.message, details: nil)
          } catch {
            answer = FlutterError(code: "key", message: "\(error)", details: nil)
          }
          DispatchQueue.main.async { result(answer) }
        }
      }
  }

  // For what the app keeps of each PC (lib/host/link/peer_state.dart),
  // left out of every backup.
  private static func stateDirectory() throws -> String {
    var directory = try FileManager.default.url(
      for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true
    ).appendingPathComponent("peers", isDirectory: true)
    try FileManager.default.createDirectory(
      at: directory, withIntermediateDirectories: true,
      attributes: [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication])
    var values = URLResourceValues()
    values.isExcludedFromBackup = true
    try directory.setResourceValues(values)
    return directory.path
  }

  private static func handle(_ method: String, _ arguments: [String: Any]) throws -> Any? {
    func bytes(_ name: String) -> Data { (arguments[name] as! FlutterStandardTypedData).data }
    func number() -> String { String(arguments["number"] as! Int) }
    let current = try slot()
    // The place the call is about: the one in use, or the other.
    let place = arguments["next"] as? Bool == true ? other(current) : current
    switch method {
    case "stateDirectory":
      return try stateDirectory()
    case "begin":
      try begin(current)
    case "beginNext":
      try begin(other(current))
    case "adopt":
      try adopt(arguments["account"] as! String, identity: bytes("identity"))
    case "discardNext":
      try remove(other(current))
    case "own":
      try own(arguments["account"] as! String)
    case "owner":
      return try owned()?.first
    case "publicKey":
      return try publicKey(place, arguments["key"] as! String)
    case "sign":
      return FlutterStandardTypedData(
        bytes: try sign(
          place + (arguments["key"] as! String), bytes("message"),
          arguments["reason"] as! String))
    case "makeReceiving":
      // The Enclave holds no X25519 key.
      return false
    case "keepReceiving":
      try keep(place, number(), public: bytes("public"), private: bytes("private"))
    case "receiving":
      return try read(place, number(), kSecReturnAttributes).map {
        let point = ($0 as! [String: Any])[kSecAttrGeneric as String] as! Data
        return ["public": FlutterStandardTypedData(bytes: point), "held": false] as [String: Any]
      }
    case "receivingPrivate":
      guard let found = try read(current, number(), kSecReturnData) else {
        throw Refused(code: "gone", message: "no receiving key")
      }
      let key = found as! Data
      guard key.count == 32 else {
        throw Refused(code: "gone", message: "the receiving key is not readable")
      }
      return FlutterStandardTypedData(bytes: key)
    case "removeReceiving":
      try delete(receiving(current, number()))
    case "destroy":
      // The owner goes first: what a failure leaves behind is nobody's.
      try delete([kSecClass: kSecClassGenericPassword, kSecAttrService: owners])
      try remove("")
      try remove(second)
    default:
      return FlutterMethodNotImplemented
    }
    return nil
  }

  // There are two places for the keys, so that those of a new list are
  // made beside those in use. The owner's item names, on its second line,
  // the place in use where that is not the first.
  private static func other(_ slot: String) -> String { slot.isEmpty ? second : "" }

  private static func own(_ account: String) throws {
    let named: [CFString: Any] = [kSecClass: kSecClassGenericPassword, kSecAttrService: owners]
    let data = Data(account.utf8)
    // One update, so that the owner is never left out.
    let status = SecItemUpdate(named as CFDictionary, [kSecValueData: data] as CFDictionary)
    if status != errSecItemNotFound { return try check(status) }
    var item = named
    item[kSecAttrAccessible] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
    item[kSecValueData] = data
    try check(SecItemAdd(item as CFDictionary, nil))
  }

  private static func owned() throws -> [String]? {
    var found: CFTypeRef?
    let status = SecItemCopyMatching(
      [kSecClass: kSecClassGenericPassword, kSecAttrService: owners, kSecReturnData: true]
        as CFDictionary, &found)
    if status == errSecItemNotFound { return nil }
    try check(status)
    return String(data: found as! Data, encoding: .utf8)?.components(separatedBy: "\n")
  }

  private static func slot() throws -> String {
    let lines = try owned() ?? []
    return lines.count > 1 ? lines[1] : ""
  }

  // One write moves the owner to the other place, and only then are the
  // old keys removed. A second ask finds the new ones in use.
  private static func adopt(_ account: String, identity: Data) throws {
    let current = try slot()
    if try publicKey(current, "identity")?.data == identity {
      return try remove(other(current))
    }
    let next = other(current)
    guard try publicKey(next, "identity")?.data == identity,
      try publicKey(next, "approval") != nil
    else {
      throw Refused(code: "gone", message: "no keys of the new list")
    }
    try own(next.isEmpty ? account : "\(account)\n\(next)")
    try remove(current)
  }

  // The keys of one place.
  private static func remove(_ slot: String) throws {
    try delete(query("\(slot)identity"))
    try delete(query("\(slot)approval"))
    try delete([kSecClass: kSecClassGenericPassword, kSecAttrService: services(slot)])
  }

  private static func services(_ slot: String) -> String {
    slot.isEmpty ? service : "\(service).\(slot)"
  }

  private static func query(_ name: String) -> [CFString: Any] {
    [
      kSecClass: kSecClassKey,
      kSecAttrApplicationTag: Data("sh.garam.mobile.\(name)".utf8),
      kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom,
    ]
  }

  private static func begin(_ slot: String) throws {
    #if !targetEnvironment(simulator)
      guard LAContext().canEvaluatePolicy(.deviceOwnerAuthentication, error: nil) else {
        throw Refused(code: "no-lock", message: "the phone has no passcode")
      }
      try make(
        "\(slot)identity", kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly, .privateKeyUsage)
      try make(
        "\(slot)approval", kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly,
        [.privateKeyUsage, .userPresence])
    #else
      try make("\(slot)identity", kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly, [])
      try make("\(slot)approval", kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [])
    #endif
  }

  private static func make(
    _ name: String, _ accessible: CFString, _ flags: SecAccessControlCreateFlags
  ) throws {
    var error: Unmanaged<CFError>?
    guard let access = SecAccessControlCreateWithFlags(nil, accessible, flags, &error) else {
      throw error!.takeRetainedValue()
    }
    var attributes: [CFString: Any] = [
      kSecAttrKeyType: kSecAttrKeyTypeECSECPrimeRandom,
      kSecAttrKeySizeInBits: 256,
      kSecPrivateKeyAttrs: [
        kSecAttrIsPermanent: true,
        kSecAttrApplicationTag: Data("sh.garam.mobile.\(name)".utf8),
        kSecAttrAccessControl: access,
      ] as [CFString: Any],
    ]
    #if !targetEnvironment(simulator)
      attributes[kSecAttrTokenID] = kSecAttrTokenIDSecureEnclave
    #endif
    guard SecKeyCreateRandomKey(attributes as CFDictionary, &error) != nil else {
      throw error!.takeRetainedValue()
    }
  }

  private static func find(_ name: String, context: LAContext? = nil) throws -> SecKey? {
    var wanted = query(name)
    wanted[kSecReturnRef] = true
    if let context { wanted[kSecUseAuthenticationContext] = context }
    var found: CFTypeRef?
    let status = SecItemCopyMatching(wanted as CFDictionary, &found)
    if status == errSecItemNotFound { return nil }
    try check(status)
    return (found as! SecKey)
  }

  private static func publicKey(
    _ slot: String, _ name: String
  ) throws -> FlutterStandardTypedData? {
    guard let key = try find(slot + name) else { return nil }
    var error: Unmanaged<CFError>?
    guard
      let point = SecKeyCopyExternalRepresentation(SecKeyCopyPublicKey(key)!, &error)
    else { throw error!.takeRetainedValue() }
    return FlutterStandardTypedData(bytes: point as Data)
  }

  private static func sign(_ name: String, _ message: Data, _ reason: String) throws -> Data {
    // A context of its own each time, so that no earlier unlock serves.
    let context = LAContext()
    if !reason.isEmpty { context.localizedReason = reason }
    guard let key = try find(name, context: context) else {
      throw Refused(code: "gone", message: "no \(name) key")
    }
    var error: Unmanaged<CFError>?
    guard
      let signature = SecKeyCreateSignature(
        key, .ecdsaSignatureMessageX962SHA256, message as CFData, &error)
    else {
      let failed = error!.takeRetainedValue() as Error as NSError
      let cancels = [
        LAError.userCancel.rawValue, LAError.appCancel.rawValue,
        LAError.systemCancel.rawValue, LAError.userFallback.rawValue,
      ]
      if (failed.domain == LAError.errorDomain && cancels.contains(failed.code))
        || failed.code == Int(errSecUserCanceled)
      {
        throw Refused(code: "cancelled", message: "\(failed)")
      }
      throw failed
    }
    return signature as Data
  }

  private static func receiving(_ slot: String, _ number: String) -> [CFString: Any] {
    [
      kSecClass: kSecClassGenericPassword,
      kSecAttrService: services(slot),
      kSecAttrAccount: number,
    ]
  }

  private static func keep(
    _ slot: String, _ number: String, public: Data, private: Data
  ) throws {
    var item = receiving(slot, number)
    item[kSecAttrAccessible] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    item[kSecAttrGeneric] = `public`
    item[kSecValueData] = `private`
    let status = SecItemAdd(item as CFDictionary, nil)
    if status == errSecDuplicateItem {
      throw Refused(code: "taken", message: "receiving key \(number) is there already")
    }
    try check(status)
  }

  private static func read(_ slot: String, _ number: String, _ what: CFString) throws -> Any? {
    var wanted = receiving(slot, number)
    wanted[what] = true
    var found: CFTypeRef?
    let status = SecItemCopyMatching(wanted as CFDictionary, &found)
    if status == errSecItemNotFound { return nil }
    try check(status)
    return found
  }

  private static func delete(_ wanted: [CFString: Any]) throws {
    let status = SecItemDelete(wanted as CFDictionary)
    if status != errSecItemNotFound { try check(status) }
  }

  private static func check(_ status: OSStatus) throws {
    if status == errSecInteractionNotAllowed {
      throw Refused(code: "locked", message: "the phone is locked")
    }
    guard status == errSecSuccess else {
      throw Refused(code: "key", message: "keychain status \(status)")
    }
  }
}
