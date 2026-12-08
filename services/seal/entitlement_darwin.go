//go:build darwin && cgo

// SE-custody-as-default rests on knowing, SAFELY, whether this running binary is a signed bundle that
// CLAIMS the keychain-access-group entitlement — WITHOUT touching the keychain (a keychain request from a
// mis-provisioned/expired bundle is the AMFI SIGKILL, the silent-brick risk). SecCodeCopySelf +
// SecCodeCopySigningInformation read our OWN signing information; no keychain access, so no SIGKILL.
package seal

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <CoreFoundation/CoreFoundation.h>

// Returns 1 if our signature claims a keychain-access-groups entitlement, 0 if the signing info is
// readable but claims none, -1 on error reading the signing info. Reads OWN signing info only.
static int sc_claims_keychain_entitlement(void) {
    SecCodeRef self = NULL;
    if (SecCodeCopySelf(kSecCSDefaultFlags, &self) != errSecSuccess || self == NULL) return -1;
    SecStaticCodeRef stat = NULL;
    OSStatus st = SecCodeCopyStaticCode(self, kSecCSDefaultFlags, &stat);
    CFRelease(self);
    if (st != errSecSuccess || stat == NULL) return -1;
    CFDictionaryRef info = NULL;
    st = SecCodeCopySigningInformation(stat, kSecCSRequirementInformation, &info);
    CFRelease(stat);
    if (st != errSecSuccess || info == NULL) { if (info) CFRelease(info); return -1; }
    int has = 0;
    CFTypeRef ents = CFDictionaryGetValue(info, kSecCodeInfoEntitlementsDict);
    if (ents != NULL && CFGetTypeID(ents) == CFDictionaryGetTypeID()) {
        if (CFDictionaryContainsKey((CFDictionaryRef)ents, CFSTR("keychain-access-groups"))) has = 1;
    }
    CFRelease(info);
    return has;
}
*/
import "C"

// ClaimsKeychainEntitlement reports whether this running binary's signature claims a keychain-access-group
// entitlement — i.e. it is a signed bundle that intends SE custody. It reads our own signing information
// and NEVER touches the keychain, so it cannot trigger the AMFI SIGKILL. A read error is reported as
// (false, error): the caller treats "cannot confirm signed" as "not signed" (fail toward the safe,
// catchable PBKDF2 path in dev), never as "assume signed" (which would risk the SIGKILL).
func ClaimsKeychainEntitlement() (bool, error) {
	switch C.sc_claims_keychain_entitlement() {
	case 1:
		return true, nil
	case 0:
		return false, nil
	default:
		return false, ErrSigningInfoUnreadable
	}
}
