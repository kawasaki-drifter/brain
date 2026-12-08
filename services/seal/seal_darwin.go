//go:build darwin && cgo

// Package l23seal — L2.3 sealed-at-rest + crypto-shred, SE-wrapped DEK.
// docs/02 L2.3: SE-wrapped DEK; a software P-256 key with the right tag must be REFUSED.
// docs/00 §3: sealed under an SE-held key; destroying the key destroys the data (crypto-shred);
//             passive capture-response, total scope under one key.
//
// This build proves the seal MECHANISM on real Enclave hardware using an EPHEMERAL SE wrapping key
// (in-process, no keychain persistence) so it needs NO entitlement / provisioning profile — the same
// path the ephemeral non-extractability proof used. Persistence across a reboot is the separate
// provisioning-profile follow-on; the SECURITY PROPERTY (wrap to SE pubkey, unwrap only via the
// non-extractable SE privkey, refuse a software key, refuse a tampered blob) is proven here.
package seal

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>
#include <string.h>

#define SC_ALGO kSecKeyAlgorithmECIESEncryptionCofactorVariableIVX963SHA256AESGCM

// Create an EPHEMERAL Secure-Enclave P-256 key (isPermanent=false -> no keychain, no entitlement).
// Returns the SecKeyRef (caller releases) or NULL on failure.
static SecKeyRef l23_ephemeral_se_key(void) {
    CFErrorRef acErr = NULL;
    SecAccessControlRef ac = SecAccessControlCreateWithFlags(kCFAllocatorDefault,
        kSecAttrAccessibleWhenUnlockedThisDeviceOnly, kSecAccessControlPrivateKeyUsage, &acErr);
    if (ac == NULL) { if (acErr) CFRelease(acErr); return NULL; }
    const void* pkKeys[] = { kSecAttrIsPermanent, kSecAttrAccessControl };
    const void* pkVals[] = { kCFBooleanFalse, ac };
    CFDictionaryRef priv = CFDictionaryCreate(kCFAllocatorDefault, pkKeys, pkVals, 2,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    int bits = 256;
    CFNumberRef sizeNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &bits);
    const void* keys[] = { kSecAttrKeyType, kSecAttrKeySizeInBits, kSecAttrTokenID, kSecPrivateKeyAttrs };
    const void* vals[] = { kSecAttrKeyTypeECSECPrimeRandom, sizeNum, kSecAttrTokenIDSecureEnclave, priv };
    CFDictionaryRef attrs = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 4,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFErrorRef e = NULL;
    SecKeyRef k = SecKeyCreateRandomKey(attrs, &e);
    if (e) CFRelease(e);
    CFRelease(attrs); CFRelease(sizeNum); CFRelease(priv); CFRelease(ac);
    return k; // NULL on failure
}

// Create an EPHEMERAL SOFTWARE P-256 key (NOT in the Enclave) — the v1 impostor L2.3 must refuse.
static SecKeyRef l23_ephemeral_software_key(void) {
    const void* pkKeys[] = { kSecAttrIsPermanent };
    const void* pkVals[] = { kCFBooleanFalse };
    CFDictionaryRef priv = CFDictionaryCreate(kCFAllocatorDefault, pkKeys, pkVals, 1,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    int bits = 256;
    CFNumberRef sizeNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &bits);
    // NOTE: no kSecAttrTokenID -> software key.
    const void* keys[] = { kSecAttrKeyType, kSecAttrKeySizeInBits, kSecPrivateKeyAttrs };
    const void* vals[] = { kSecAttrKeyTypeECSECPrimeRandom, sizeNum, priv };
    CFDictionaryRef attrs = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 3,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFErrorRef e = NULL;
    SecKeyRef k = SecKeyCreateRandomKey(attrs, &e);
    if (e) CFRelease(e);
    CFRelease(attrs); CFRelease(sizeNum); CFRelease(priv);
    return k;
}

// Report whether a key lives in the Secure Enclave (kSecAttrTokenID == ...SecureEnclave).
// Returns 1 = SE-resident, 0 = software, negative on error. This is the REFUSE discriminator:
// L2.3 must reject a wrapping key that is not SE-resident.
static int l23_is_se_resident(SecKeyRef k) {
    if (k == NULL) return -1;
    CFDictionaryRef a = SecKeyCopyAttributes(k);
    if (a == NULL) return -2;
    int res = 0;
    CFTypeRef tok = CFDictionaryGetValue(a, kSecAttrTokenID);
    if (tok != NULL && CFGetTypeID(tok) == CFStringGetTypeID()
        && CFStringCompare((CFStringRef)tok, kSecAttrTokenIDSecureEnclave, 0) == kCFCompareEqualTo) {
        res = 1;
    }
    CFRelease(a);
    return res;
}

// Wrap dek with key's public part (ECIES). out malloc'd. 0 on success.
static int l23_wrap(SecKeyRef priv, const void* dek, int dek_len, void** out, int* out_len) {
    SecKeyRef pub = SecKeyCopyPublicKey(priv);
    if (pub == NULL) return -1;
    CFDataRef plain = CFDataCreate(kCFAllocatorDefault, (const UInt8*)dek, dek_len);
    CFErrorRef err = NULL;
    CFDataRef ct = SecKeyCreateEncryptedData(pub, SC_ALGO, plain, &err);
    CFRelease(plain); CFRelease(pub);
    if (ct == NULL) { if (err) CFRelease(err); return -2; }
    CFIndex n = CFDataGetLength(ct);
    void* buf = malloc(n); memcpy(buf, CFDataGetBytePtr(ct), n);
    *out = buf; *out_len = (int)n; CFRelease(ct);
    return 0;
}

// Unwrap wrapped with key's private part. out malloc'd. 0 on success, -2 on decrypt failure (tamper).
// errOut carries the failure's own OSStatus/CFError code (mirrors l23_persist_create's own errOut
// convention in this file) so the Go caller can tell a locked-session refusal apart from a genuinely
// tampered/foreign blob instead of collapsing both into one catch-all (24SEAL-P7, D-109 Option 1).
static int l23_unwrap(SecKeyRef priv, const void* wrapped, int wrapped_len, void** out, int* out_len, long* errOut) {
    CFDataRef ct = CFDataCreate(kCFAllocatorDefault, (const UInt8*)wrapped, wrapped_len);
    CFErrorRef err = NULL;
    CFDataRef pt = SecKeyCreateDecryptedData(priv, SC_ALGO, ct, &err);
    CFRelease(ct);
    if (pt == NULL) {
        if (errOut) *errOut = err ? (long)CFErrorGetCode(err) : -2;
        if (err) CFRelease(err);
        return -2;
    }
    CFIndex n = CFDataGetLength(pt);
    void* buf = malloc(n); memcpy(buf, CFDataGetBytePtr(pt), n);
    *out = buf; *out_len = (int)n; CFRelease(pt);
    return 0;
}


// --- PERSISTENT SE key (24WIRE-P1 part 2): survives across processes/reboot via the keychain, keyed by
// application-tag + access-group. REQUIRES a signed bundle with an embedded provisioning profile carrying
// the access-group (else: no group -> errSecKeychainDenied -34018 returnable; group but no profile -> AMFI
// SIGKILL). The wrap/unwrap (l23_wrap/l23_unwrap above) work unchanged on the persistent key. Pattern ported
// from the PROVEN packaging/se-persist-gate (create/find/delete by tag+group). ---

// Find a persistent SE key by tag+group. Returns the SecKeyRef (caller releases) or NULL if absent.
static SecKeyRef l23_persist_find(const char* tag, const char* group) {
    CFDataRef tagd = CFDataCreate(kCFAllocatorDefault, (const UInt8*)tag, (CFIndex)strlen(tag));
    CFStringRef grp = CFStringCreateWithCString(kCFAllocatorDefault, group, kCFStringEncodingUTF8);
    const void* qk[] = { kSecClass, kSecAttrApplicationTag, kSecAttrKeyType, kSecAttrAccessGroup, kSecReturnRef };
    const void* qv[] = { kSecClassKey, tagd, kSecAttrKeyTypeECSECPrimeRandom, grp, kCFBooleanTrue };
    CFDictionaryRef q = CFDictionaryCreate(kCFAllocatorDefault, qk, qv, 5,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    SecKeyRef key = NULL;
    SecItemCopyMatching(q, (CFTypeRef*)&key);
    CFRelease(q); CFRelease(tagd); CFRelease(grp);
    return key; // NULL if not found
}

// Create a PERSISTENT (isPermanent=true) SE key in the access group, tagged. Returns SecKeyRef or NULL;
// on NULL, *errOut carries the OSStatus/CFError code so the caller can distinguish -34018 (no entitlement,
// returnable) from other failures. The caller MUST be a signed bundle with the profile, or AMFI kills it.
static SecKeyRef l23_persist_create(const char* tag, const char* group, long* errOut) {
    CFErrorRef acErr = NULL;
    SecAccessControlRef ac = SecAccessControlCreateWithFlags(kCFAllocatorDefault,
        kSecAttrAccessibleWhenUnlockedThisDeviceOnly, kSecAccessControlPrivateKeyUsage, &acErr);
    if (ac == NULL) { if (acErr) CFRelease(acErr); if (errOut) *errOut = -1; return NULL; }
    CFDataRef tagd = CFDataCreate(kCFAllocatorDefault, (const UInt8*)tag, (CFIndex)strlen(tag));
    CFStringRef grp = CFStringCreateWithCString(kCFAllocatorDefault, group, kCFStringEncodingUTF8);
    const void* pk[] = { kSecAttrIsPermanent, kSecAttrApplicationTag, kSecAttrAccessControl, kSecAttrAccessGroup };
    const void* pv[] = { kCFBooleanTrue, tagd, ac, grp };
    CFDictionaryRef priv = CFDictionaryCreate(kCFAllocatorDefault, pk, pv, 4,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    int bits = 256;
    CFNumberRef sizeNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &bits);
    const void* keys[] = { kSecAttrKeyType, kSecAttrKeySizeInBits, kSecAttrTokenID, kSecPrivateKeyAttrs };
    const void* vals[] = { kSecAttrKeyTypeECSECPrimeRandom, sizeNum, kSecAttrTokenIDSecureEnclave, priv };
    CFDictionaryRef attrs = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 4,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFErrorRef e = NULL;
    SecKeyRef k = SecKeyCreateRandomKey(attrs, &e);
    if (k == NULL && errOut) *errOut = e ? (long)CFErrorGetCode(e) : -2;
    if (e) CFRelease(e);
    CFRelease(attrs); CFRelease(sizeNum); CFRelease(priv); CFRelease(ac); CFRelease(tagd); CFRelease(grp);
    return k;
}

// Report whether a persistent key EXISTS for tag+group, returning the OSStatus rather than a pointer.
// 0 = present, errSecItemNotFound (-25300) = absent, anything else = the keychain could not answer.
//
// This is the OBSERVATION half of the crypto-shred (OPEN-FINDINGS 24ZERO-P2, gates/zeroize-shred/
// CONTRACT.md §3). l23_persist_find above cannot serve: it returns NULL for "absent" AND for "the query
// failed", so "the key is gone" and "I could not look" are the same answer — which is the exact
// conflation the finding is about, and on a LOCKED keychain (-25308, measured on this box, the state a
// captured appliance is in when the operator fires zeroize) it is the answer that would be given.
//
// No kSecReturnRef: this asks whether the item is there and deliberately does not copy the key out. An
// observation that materialises the thing it is checking is one more handle to release on the one path
// where a leak matters.
static int l23_persist_present(const char* tag, const char* group) {
    CFDataRef tagd = CFDataCreate(kCFAllocatorDefault, (const UInt8*)tag, (CFIndex)strlen(tag));
    CFStringRef grp = CFStringCreateWithCString(kCFAllocatorDefault, group, kCFStringEncodingUTF8);
    const void* qk[] = { kSecClass, kSecAttrApplicationTag, kSecAttrKeyType, kSecAttrAccessGroup };
    const void* qv[] = { kSecClassKey, tagd, kSecAttrKeyTypeECSECPrimeRandom, grp };
    CFDictionaryRef q = CFDictionaryCreate(kCFAllocatorDefault, qk, qv, 4,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    OSStatus st = SecItemCopyMatching(q, NULL);
    CFRelease(q); CFRelease(tagd); CFRelease(grp);
    return (int)st;
}

// Delete the persistent key (crypto-shred of the wrapping key -> the sealed DEK is unrecoverable).
static int l23_persist_delete(const char* tag, const char* group) {
    CFDataRef tagd = CFDataCreate(kCFAllocatorDefault, (const UInt8*)tag, (CFIndex)strlen(tag));
    CFStringRef grp = CFStringCreateWithCString(kCFAllocatorDefault, group, kCFStringEncodingUTF8);
    const void* qk[] = { kSecClass, kSecAttrApplicationTag, kSecAttrKeyType, kSecAttrAccessGroup };
    const void* qv[] = { kSecClassKey, tagd, kSecAttrKeyTypeECSECPrimeRandom, grp };
    CFDictionaryRef q = CFDictionaryCreate(kCFAllocatorDefault, qk, qv, 4,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    OSStatus st = SecItemDelete(q);
    CFRelease(q); CFRelease(tagd); CFRelease(grp);
    return (int)st; // 0 = deleted, errSecItemNotFound = already gone
}

static void l23_release(SecKeyRef k){ if(k) CFRelease(k); }
static int l23_isnull(SecKeyRef k){ return k==NULL ? 1 : 0; }
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// ErrNotSEResident is the L2.3 refusal: a wrapping key that is not Secure-Enclave-resident
// (e.g. the v1 software P-256 impostor) must be REFUSED, never accepted and logged as SE.
var ErrNotSEResident = errors.New("l23seal: wrapping key is not Secure-Enclave-resident — REFUSED")

// ErrUnsealTamper is returned when unwrap fails: a tampered/foreign sealed blob does not decrypt,
// so the store fails closed rather than degrading to open.
var ErrUnsealTamper = errors.New("l23seal: sealed blob failed to unwrap — REFUSED (fail closed)")

// ErrUnsealLocked is returned by UnsealDEKPersistent specifically when the unwrap failure's own OSStatus
// is errSecInteractionNotAllowed (-25308) — the Secure Enclave refusing a private-key operation because
// the session is locked, not because the blob is tampered or foreign. Every OTHER unwrap failure
// (including a genuinely tampered/foreign blob, and any OSStatus this amendment does not name) keeps
// returning ErrUnsealTamper, unchanged — this amendment narrows ONE already-measured cause out of the
// existing catch-all, it does not loosen the catch-all itself (D-109: "a genuine tamper... still
// escalates").
var ErrUnsealLocked = errors.New("l23seal: sealed blob unwrap refused — session is locked, not tampered")

const errSecInteractionNotAllowed = -25308 // matches this file's own PersistentKeyPresent doc comment

type EphemeralKey struct{ k C.SecKeyRef }

func NewSEKey() (*EphemeralKey, error) {
	k := C.l23_ephemeral_se_key()
	if C.l23_isnull(k) == 1 {
		return nil, errors.New("l23seal: SE unavailable (unsigned/unentitled/non-Apple-Silicon)")
	}
	return &EphemeralKey{k}, nil
}
func NewSoftwareKey() (*EphemeralKey, error) {
	k := C.l23_ephemeral_software_key()
	if C.l23_isnull(k) == 1 {
		return nil, errors.New("l23seal: could not create software key")
	}
	return &EphemeralKey{k}, nil
}
func (e *EphemeralKey) Release() { C.l23_release(e.k) }

// SealDEK wraps dek under the given key, REFUSING if the key is not SE-resident (the L2.3 gate).
func SealDEK(e *EphemeralKey, dek []byte) ([]byte, error) {
	if C.l23_is_se_resident(e.k) != 1 {
		return nil, ErrNotSEResident
	}
	var out unsafe.Pointer
	var n C.int
	if C.l23_wrap(e.k, unsafe.Pointer(&dek[0]), C.int(len(dek)), &out, &n) != 0 {
		return nil, errors.New("l23seal: wrap failed")
	}
	defer C.free(out)
	return C.GoBytes(out, n), nil
}

// UnsealDEK unwraps; a tampered/foreign blob fails closed with ErrUnsealTamper.
func UnsealDEK(e *EphemeralKey, wrapped []byte) ([]byte, error) {
	// OPEN-FINDINGS 24SEAL-P3. The empty slice is a member of []byte and `&wrapped[0]` below indexes it, so
	// without this guard a zero-length blob is a runtime panic rather than the refusal the caller is written
	// to handle. See UnsealDEKPersistent for the reachable path; this twin has the identical defect and is
	// fixed with it rather than left as the one that still crashes.
	if len(wrapped) == 0 {
		return nil, ErrUnsealTamper
	}
	var out unsafe.Pointer
	var n C.int
	var errOut C.long // threaded for signature symmetry with UnsealDEKPersistent; not classified here —
	// the ephemeral key does not survive a process restart, so there is no "superd respawns a box whose
	// ephemeral key is still locked" scenario for it to matter to (CONTRACT.md amendment, round 5).
	if C.l23_unwrap(e.k, unsafe.Pointer(&wrapped[0]), C.int(len(wrapped)), &out, &n, &errOut) != 0 {
		return nil, ErrUnsealTamper
	}
	defer C.free(out)
	return C.GoBytes(out, n), nil
}

// PersistentKey is an SE-resident wrapping key that survives across processes/reboot, keyed by an
// application tag within a keychain access group (24WIRE-P1 part 2). It REQUIRES a signed bundle with an
// embedded provisioning profile carrying the access group — see LoadOrCreatePersistentKey's contract.
type PersistentKey struct{ k C.SecKeyRef }

// ErrNoEntitlement is the returnable failure when a persistent key is requested WITHOUT the keychain
// access-group entitlement (errSecKeychainDenied / -34018). It is the SAFE, catchable failure; the caller
// falls back to the software-derived path. (The UNSAFE case — group present but no embedded profile — is an
// AMFI SIGKILL that no Go error can catch, so the caller must only reach here from a properly bundled binary.)
var ErrSigningInfoUnreadable = errors.New("l23seal: could not read this binary's own signing information")

var ErrNoEntitlement = errors.New("l23seal: persistent SE key needs the keychain access-group entitlement (signed bundle + provisioning profile) — falling back")

const errSecKeychainDenied = -34018

// LoadOrCreatePersistentKey finds the persistent SE key for (tag, accessGroup), creating it if absent. The
// SAME key is returned across processes/reboot, so a mission reopens under it; deleting it (DeletePersistentKey)
// crypto-shreds every DEK it wrapped. CONTRACT: call this ONLY from a signed .app bundle whose embedded
// provisioning profile authorizes accessGroup. From an unbundled binary WITH the group, AMFI SIGKILLs the
// process (uncatchable) — so the caller must gate on being bundled, never try/catch. WITHOUT the group it
// returns ErrNoEntitlement (safe, catchable). This is the persistent counterpart to NewSEKey; wrap/unwrap
// (SealDEK/UnsealDEK below accept it via keyRef) are identical.
func LoadOrCreatePersistentKey(tag, accessGroup string) (*PersistentKey, error) {
	ctag := C.CString(tag)
	defer C.free(unsafe.Pointer(ctag))
	cgrp := C.CString(accessGroup)
	defer C.free(unsafe.Pointer(cgrp))

	if k := C.l23_persist_find(ctag, cgrp); C.l23_isnull(k) == 0 {
		// OPEN-FINDINGS 24SEAL-P5. This is the REOPEN branch — the one every restart of a provisioned
		// mission takes — and it used to return the found key with nothing between. The refusal below is
		// the same one the CREATE branch has carried since the beginning; the asymmetry was the whole
		// defect. The find query constrains class, tag, key type and access group but NOT
		// kSecAttrTokenID, so an Enclave key and a SOFTWARE key under one tag are the same key to it: the
		// prover planted a software P-256 key under the product's own tag and access group, unbundled,
		// with no identity or entitlement, and the reopen path handed back the attacker's chosen DEK.
		//
		// A software key is EXPORTABLE (96 bytes of private key came out of the planted one), so
		// DeletePersistentKey shreds NOTHING and docs/00 §3's "destroying the key destroys the data —
		// mathematically, not physically" is void for any mission reopened under one, while the box
		// reports SE custody throughout. It needs no adversary to arrive first: the create-time check
		// protects only the FIRST boot, so if a key of the wrong kind ever lands under that tag — a
		// rollback, a restored keychain, a host where SE creation degrades — every later reopen accepted
		// it silently and forever. A transient defect frozen into permanent state.
		//
		// RELEASE, NEVER DELETE. l23_release drops our CFTypeRef; the keychain item stays exactly where it
		// was. A loader that shredded a key it disliked would convert a refusal into an unconfirmed wipe
		// of whatever that key protected — the automatic trigger docs/00 §3 rules out. G-L23n asserts the
		// key is still there afterwards.
		if C.l23_is_se_resident(k) != 1 {
			C.l23_release(k)
			return nil, ErrNotSEResident
		}
		return &PersistentKey{k}, nil
	}
	var code C.long
	k := C.l23_persist_create(ctag, cgrp, &code)
	if C.l23_isnull(k) == 1 {
		if int(code) == errSecKeychainDenied {
			return nil, ErrNoEntitlement
		}
		return nil, fmt.Errorf("l23seal: create persistent SE key: OSStatus %d", int(code))
	}
	// Must be SE-resident (never a software impostor), same refusal as the ephemeral path.
	if C.l23_is_se_resident(k) != 1 {
		C.l23_release(k)
		return nil, ErrNotSEResident
	}
	return &PersistentKey{k}, nil
}

// SealDEKPersistent wraps dek to the persistent key's SE public part (ECIES). Identical crypto to the
// ephemeral SealDEK; the difference is only that this key survives.
func SealDEKPersistent(p *PersistentKey, dek []byte) ([]byte, error) {
	if C.l23_is_se_resident(p.k) != 1 {
		return nil, ErrNotSEResident
	}
	var out unsafe.Pointer
	var n C.int
	if C.l23_wrap(p.k, unsafe.Pointer(&dek[0]), C.int(len(dek)), &out, &n) != 0 {
		return nil, errors.New("l23seal: persistent wrap failed")
	}
	defer C.free(out)
	return C.GoBytes(out, n), nil
}

// UnsealDEKPersistent unwraps via the persistent key's non-extractable SE private part. Fails closed on a
// tampered/foreign blob (ErrUnsealTamper).
func UnsealDEKPersistent(p *PersistentKey, wrapped []byte) ([]byte, error) {
	// OPEN-FINDINGS 24SEAL-P3, and this is the SHIPPING unwrap path: `cmd/scd/provision.go:46` reads the
	// wrapped-DEK blob with os.ReadFile, which returns err == nil for a ZERO-BYTE file, so the reopen branch
	// is entered with an empty slice — and `&wrapped[0]` below is then `index out of range [0] with length
	// 0`. A truncated `.dek` is what a crashed provision, a full disk or an interrupted copy leaves behind
	// (the blob is written non-atomically at provision.go:67), and under docs/00 §3's capture scenario an
	// adversary with filesystem access can truncate it deliberately. A panic is not fail-closed: it replaces
	// the legible refusal with a process death, which on the serving path is a crash loop.
	//
	// ErrUnsealTamper, not a bespoke error: provision.go:50 frames this failure as the catchable
	// "tampered/foreign?" refusal, and callers discriminate on the sentinel to tell "this store is not ours"
	// from an operational fault. An empty blob IS a blob that does not authenticate.
	if len(wrapped) == 0 {
		return nil, ErrUnsealTamper
	}
	var out unsafe.Pointer
	var n C.int
	var errOut C.long
	if C.l23_unwrap(p.k, unsafe.Pointer(&wrapped[0]), C.int(len(wrapped)), &out, &n, &errOut) != 0 {
		// Classify ONLY errSecInteractionNotAllowed as the lock-caused refusal (24SEAL-P7, D-109
		// Option 1, "forbidden" clause: every other OSStatus — including one this amendment does not
		// name — keeps the fail-closed ErrUnsealTamper, unchanged).
		if int64(errOut) == errSecInteractionNotAllowed {
			return nil, ErrUnsealLocked
		}
		return nil, ErrUnsealTamper
	}
	defer C.free(out)
	return C.GoBytes(out, n), nil
}

// DeletePersistentKey crypto-shreds the wrapping key: after this, no blob it sealed can be unwrapped. This
// is the persistent-key zeroize (docs/00 §3 crypto-shred).
func DeletePersistentKey(tag, accessGroup string) error {
	ctag := C.CString(tag)
	defer C.free(unsafe.Pointer(ctag))
	cgrp := C.CString(accessGroup)
	defer C.free(unsafe.Pointer(cgrp))
	if st := int(C.l23_persist_delete(ctag, cgrp)); st != 0 && st != -25300 { // -25300 = errSecItemNotFound
		return fmt.Errorf("l23seal: delete persistent key: OSStatus %d", st)
	}
	return nil
}

// errSecItemNotFound is the keychain's "there is no such item" — the ONE status that is positive
// evidence of absence. Everything else is either presence or an inability to tell.
const errSecItemNotFound = -25300

// PersistentKeyPresent reports whether a persistent key still EXISTS for (tag, accessGroup). It is the
// independent observation half of the crypto-shred (OPEN-FINDINGS 24ZERO-P2,
// gates/zeroize-shred/CONTRACT.md §3): cryptoshred.Half.Gone must be the PRODUCT's own query and not a
// second implementation of it, so it runs the same class/tag/keytype/group query SecItemDelete runs.
//
// It answers (false, err) when the keychain cannot say — never (true, err). "I could not look" is not
// "it is gone", and this is the direction in which being wrong is unrecoverable: a locked
// data-protection keychain returns -25308, and that is exactly the state a captured box is in when the
// operator fires zeroize. DeletePersistentKey's tolerance of -25300 is right for idempotency and is not
// a substitute for asking.
func PersistentKeyPresent(tag, accessGroup string) (bool, error) {
	ctag := C.CString(tag)
	defer C.free(unsafe.Pointer(ctag))
	cgrp := C.CString(accessGroup)
	defer C.free(unsafe.Pointer(cgrp))

	switch st := int(C.l23_persist_present(ctag, cgrp)); st {
	case 0:
		return true, nil
	case errSecItemNotFound:
		return false, nil
	default:
		// The bool is false and the error is non-nil TOGETHER, deliberately. A caller that reads only
		// the bool gets "not known to be present", which routes a shred to a refusal rather than to a
		// success; a caller that reads only the error gets the OSStatus it needs to act on (-25308 is a
		// locked keychain — unlock and retry; -34018 is a missing entitlement — this binary can never
		// shred). Neither reading can be talked into "destroyed".
		return false, fmt.Errorf("l23seal: cannot determine whether the persistent key for %q still "+
			"exists: OSStatus %d", tag, st)
	}
}

// Close releases the in-process handle (does NOT delete the persistent key — use DeletePersistentKey to shred).
func (p *PersistentKey) Close() { C.l23_release(p.k) }
