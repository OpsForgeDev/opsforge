// opsforge-helper: Secure Enclave key that requires user presence.
//   create <keyfile>   write the wrapped key, print the public key (PEM)
//   sign <keyfile>     read a canonical operation on stdin, print the
//                      ECDSA P-256 / SHA-256 signature (DER, base64)
// The key file is usable only by this Mac's Secure Enclave.
import CryptoKit
import Foundation
import LocalAuthentication
import Security

func fail(_ message: String) -> Never {
    FileHandle.standardError.write(Data("opsforge-helper: \(message)\n".utf8))
    exit(1)
}

// Printable ASCII only: the text appears in the system prompt.
func clean(_ value: Any?) -> String {
    let text = (value as? String) ?? ""
    return String(text.unicodeScalars.map { $0.isASCII && $0.value >= 32 && $0.value < 127 ? Character($0) : "?" }.prefix(60))
}

let args = CommandLine.arguments
guard args.count == 3, ["create", "sign"].contains(args[1]) else { fail("usage: create|sign <keyfile>") }
guard SecureEnclave.isAvailable else { fail("this Mac has no Secure Enclave") }
let keyURL = URL(fileURLWithPath: args[2])

do {
    if args[1] == "create" {
        var error: Unmanaged<CFError>?
        guard let access = SecAccessControlCreateWithFlags(
            nil, kSecAttrAccessibleWhenUnlockedThisDeviceOnly, [.privateKeyUsage, .userPresence], &error)
        else { fail("cannot create access control") }
        let key = try SecureEnclave.P256.Signing.PrivateKey(accessControl: access)
        guard FileManager.default.createFile(
            atPath: keyURL.path, contents: key.dataRepresentation, attributes: [.posixPermissions: 0o600])
        else { fail("cannot write the key file") }
        print(key.publicKey.pemRepresentation)
    } else {
        let operation = FileHandle.standardInput.readDataToEndOfFile()
        guard operation.count > 0, operation.count <= 1 << 20,
              let fields = try JSONSerialization.jsonObject(with: operation) as? [String: Any]
        else { fail("bad input") }
        let context = LAContext()
        context.touchIDAuthenticationAllowableReuseDuration = 0
        let digest = SHA256.hash(data: operation).map { String(format: "%02x", $0) }.joined()
        let target = (fields["target"] as? [String: Any])?["production"] as? Bool == true ? " PRODUCTION" : ""
        context.localizedReason =
            "approve \(clean(fields["operation"])) on \(clean(fields["project_name"])) \(clean(fields["environment"]))\(target) [\(digest.prefix(12))]"
        let key = try SecureEnclave.P256.Signing.PrivateKey(
            dataRepresentation: try Data(contentsOf: keyURL), authenticationContext: context)
        let signature = try key.signature(for: operation)
        print(signature.derRepresentation.base64EncodedString())
    }
} catch {
    fail(error.localizedDescription)
}
