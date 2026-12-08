//go:build darwin

package seal

// ChooseSECustody decides the DEK custody mode. Auto (the -se-custody flag NOT explicitly set): SE custody
// iff this is a signed bundle claiming the keychain entitlement — the shipped default (24WIRE-P1 part 2).
// An explicit -se-custody honours the operator either way. A signing-info read error fails toward PBKDF2
// (treating the binary as dev), NEVER toward assuming signed — assuming signed would risk the AMFI SIGKILL.
//
// The "never silent" property lives HERE together with provisionSealedStore: this returns SE=true for a
// signed bundle BY DEFAULT, and provisionSealedStore makes an SE-true request MANDATORY — a failure is a
// refusal, not a PBKDF2 fallback (gates/L2.3 g-l23j-se-custody-falls-back-to-pbkdf2). So the only route to
// PBKDF2 on a signed bundle is an EXPLICIT operator override, which is loud, not silent.
func ChooseSECustody(flagSet, flagVal, claimsEntitlement bool, claimErr error) (seCustody bool, reason string) {
	if flagSet {
		if flagVal {
			return true, "explicit -se-custody: Secure-Enclave custody"
		}
		return false, "explicit -se-custody=false: PBKDF2 override"
	}
	if claimErr != nil {
		return false, "signing info unreadable — defaulting to PBKDF2 (treated as dev)"
	}
	if claimsEntitlement {
		return true, "signed bundle claims keychain entitlement — Secure-Enclave custody (default)"
	}
	return false, "no keychain entitlement — PBKDF2 (dev)"
}
