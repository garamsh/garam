# References

Every source cited in [spec.md](spec.md). All were checked on **2026-12-27**.

## Normative

| Tag | Title | Status | URL |
|---|---|---|---|
| RFC2104 | HMAC: Keyed-Hashing for Message Authentication | Informational, 1997-02 | https://www.rfc-editor.org/rfc/rfc2104 |
| RFC2119 | Key words for use in RFCs to Indicate Requirement Levels | BCP 14, 1997-03 | https://www.rfc-editor.org/rfc/rfc2119 |
| RFC4648 | The Base16, Base32, and Base64 Data Encodings | Proposed Standard, 2006-10 | https://www.rfc-editor.org/rfc/rfc4648 |
| RFC5280 | Internet X.509 Public Key Infrastructure Certificate and Certificate Revocation List (CRL) Profile | Proposed Standard, 2008-05 | https://www.rfc-editor.org/rfc/rfc5280 |
| RFC7518 | JSON Web Algorithms (JWA) | Proposed Standard, 2015-05 | https://www.rfc-editor.org/rfc/rfc7518 |
| RFC7748 | Elliptic Curves for Security | Informational, 2016-01 | https://www.rfc-editor.org/rfc/rfc7748 |
| RFC8174 | Ambiguity of Uppercase vs Lowercase in RFC 2119 Key Words | BCP 14, 2017-05 | https://www.rfc-editor.org/rfc/rfc8174 |
| RFC8259 | The JavaScript Object Notation (JSON) Data Interchange Format | Internet Standard (STD 90), 2017-12 | https://www.rfc-editor.org/rfc/rfc8259 |
| RFC8785 | JSON Canonicalization Scheme (JCS) | Informational, 2020-06 | https://www.rfc-editor.org/rfc/rfc8785 |
| RFC9180 | Hybrid Public Key Encryption | Informational, 2022-02 | https://www.rfc-editor.org/rfc/rfc9180 |
| FIPS180-4 | Secure Hash Standard (SHS) | NIST standard, final | https://csrc.nist.gov/pubs/fips/180-4/upd1/final |
| FIPS186-5 | Digital Signature Standard (DSS) | NIST standard, final | https://csrc.nist.gov/pubs/fips/186-5/final |
| SEC1 | SEC 1: Elliptic Curve Cryptography, Version 2.0 | Standards for Efficient Cryptography, 2009-05 | https://www.secg.org/sec1-v2.pdf |
| WEBAUTHN-3 | Web Authentication: An API for accessing Public Key Credentials, Level 3 | W3C Recommendation, 2026-08-25 | https://www.w3.org/TR/webauthn-3/ |
| JSON-SCHEMA | JSON Schema, Draft 2020-12 | Published by the JSON Schema project, not a standard of a standards body | https://json-schema.org/draft/2020-12 |

## Notes on choices

- **The two numbers.** Sending a hash first and the value later, so that something in between has one guess, is how ZRTP ([RFC 6189](https://www.rfc-editor.org/rfc/rfc6189), Informational, 2011-04) makes a short code safe. Here each number is typed and not compared by eye.
- **A narrowed JCS.** RFC 8785 fixes the form of any number by ECMAScript's rules. This spec has integers alone, so no number formatting has to be the same in every language.
