# Chef test keys

THROWAWAY KEYS. They have no access to anything: they were generated for the
tests, are not registered with any Chef server, and protect nothing. Do not
reuse them and do not treat their presence in git as a leak.

- `test_client.pem`: 2048-bit RSA, PKCS#1. `test_client.pub.pem` is its public half.
- `test_client.pkcs8.pem`: the same key in PKCS#8.
- `test_ec.pem`: an EC key, to test that non-RSA keys are rejected.
- `test_encrypted.pem`: a passphrase-protected RSA key, to test that encrypted keys are rejected.
- `test_other.pem`: a second RSA key the fake server does not trust, for wrong-key tests.
