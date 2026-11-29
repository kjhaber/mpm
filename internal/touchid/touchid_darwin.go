//go:build darwin && cgo

package touchid

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication

#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>
#import <Security/Security.h>
#include <stdlib.h>
#include <string.h>

// mpm_policy is Touch ID or a paired companion device (Apple Watch); the
// Watch-only constant is deprecated from macOS 15.
static LAPolicy mpm_policy(void) {
	if (@available(macOS 15.0, *)) {
		return LAPolicyDeviceOwnerAuthenticationWithBiometricsOrCompanion;
	}
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	return LAPolicyDeviceOwnerAuthenticationWithBiometricsOrWatch;
#pragma clang diagnostic pop
}

enum { MPM_OK = 0, MPM_UNAVAILABLE = 1, MPM_CANCELLED = 2, MPM_NOT_FOUND = 3 };

static int mpm_la_available(void) {
	LAContext *ctx = [LAContext new];
	return [ctx canEvaluatePolicy:mpm_policy() error:nil] ? 1 : 0;
}

// mpm_la_auth shows the Touch ID / Apple Watch dialog and waits for the result.
static int mpm_la_auth(const char *reason) {
	LAContext *ctx = [LAContext new];
	ctx.localizedFallbackTitle = @"Enter vault password";
	if (![ctx canEvaluatePolicy:mpm_policy() error:nil]) {
		return MPM_UNAVAILABLE;
	}
	__block int result = MPM_UNAVAILABLE;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	[ctx evaluatePolicy:mpm_policy()
	    localizedReason:[NSString stringWithUTF8String:reason]
	              reply:^(BOOL ok, NSError *err) {
		if (ok) {
			result = MPM_OK;
		} else {
			switch (err.code) {
			case LAErrorUserCancel:
			case LAErrorSystemCancel:
			case LAErrorAppCancel:
			case LAErrorUserFallback:
				result = MPM_CANCELLED;
				break;
			default:
				result = MPM_UNAVAILABLE;
			}
		}
		dispatch_semaphore_signal(done);
	}];
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	// Using ctx after the wait keeps ARC from releasing it (which would cancel
	// the evaluation) while the dialog is up.
	[ctx invalidate];
	return result;
}

static NSMutableDictionary *mpm_kc_query(const char *account) {
	NSMutableDictionary *q = [NSMutableDictionary dictionary];
	q[(__bridge id)kSecClass] = (__bridge id)kSecClassGenericPassword;
	q[(__bridge id)kSecAttrService] = @"mpm";
	q[(__bridge id)kSecAttrAccount] = [NSString stringWithUTF8String:account];
	return q;
}

// mpm_kc_find looks up the item. With wantData it copies the password into a
// malloc'd buffer the caller must zero and free; otherwise it only checks
// existence (attributes only, which never prompts).
static OSStatus mpm_kc_find(const char *account, int wantData, char **out, size_t *outLen) {
	NSMutableDictionary *q = mpm_kc_query(account);
	q[(__bridge id)kSecMatchLimit] = (__bridge id)kSecMatchLimitOne;
	if (wantData) {
		q[(__bridge id)kSecReturnData] = @YES;
	} else {
		q[(__bridge id)kSecReturnAttributes] = @YES;
	}
	CFTypeRef res = NULL;
	OSStatus st = SecItemCopyMatching((__bridge CFDictionaryRef)q, &res);
	if (st != errSecSuccess) {
		return st;
	}
	if (wantData) {
		NSData *d = (__bridge_transfer NSData *)res;
		*outLen = d.length;
		*out = malloc(d.length > 0 ? d.length : 1);
		memcpy(*out, d.bytes, d.length);
	} else {
		CFRelease(res);
	}
	return errSecSuccess;
}

static OSStatus mpm_kc_set(const char *account, const char *label, const void *data, size_t len) {
	NSMutableDictionary *q = mpm_kc_query(account);
	NSData *d = [NSData dataWithBytes:data length:len];
	OSStatus st = SecItemUpdate((__bridge CFDictionaryRef)q,
	                            (__bridge CFDictionaryRef)@{(__bridge id)kSecValueData: d});
	if (st != errSecItemNotFound) {
		return st;
	}
	q[(__bridge id)kSecAttrLabel] = [NSString stringWithUTF8String:label];
	q[(__bridge id)kSecValueData] = d;
	return SecItemAdd((__bridge CFDictionaryRef)q, NULL);
}

static OSStatus mpm_kc_delete(const char *account) {
	OSStatus st = SecItemDelete((__bridge CFDictionaryRef)mpm_kc_query(account));
	return st == errSecItemNotFound ? errSecSuccess : st;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// Available reports whether Touch ID or an Apple Watch can authenticate now.
func (k *Keyring) Available() bool { return C.mpm_la_available() != 0 }

// Enabled reports whether a password is stored for repo. It never prompts.
func (k *Keyring) Enabled(repo string) bool {
	acct := C.CString(k.account(repo))
	defer C.free(unsafe.Pointer(acct))
	return C.mpm_kc_find(acct, 0, nil, nil) == C.errSecSuccess
}

// Get asks for Touch ID, then reads the stored password. Touch ID runs first
// so that choosing to type the password never touches the Keychain.
func (k *Keyring) Get(repo string) (string, error) {
	reason := C.CString("unlock mpm repository " + repo)
	rc := C.mpm_la_auth(reason)
	C.free(unsafe.Pointer(reason))
	switch rc {
	case C.MPM_OK:
	case C.MPM_CANCELLED:
		return "", ErrCancelled
	default:
		return "", ErrUnavailable
	}

	acct := C.CString(k.account(repo))
	defer C.free(unsafe.Pointer(acct))
	var buf *C.char
	var n C.size_t
	st := C.mpm_kc_find(acct, 1, &buf, &n)
	switch st {
	case C.errSecSuccess:
	case C.errSecItemNotFound:
		return "", ErrNotFound
	default:
		return "", keychainErr(st)
	}
	pw := C.GoStringN(buf, C.int(n))
	C.memset(unsafe.Pointer(buf), 0, n)
	C.free(unsafe.Pointer(buf))
	return pw, nil
}

// Set stores password for repo, replacing any existing item.
func (k *Keyring) Set(repo, password string) error {
	acct := C.CString(k.account(repo))
	defer C.free(unsafe.Pointer(acct))
	label := C.CString("mpm: " + repo)
	defer C.free(unsafe.Pointer(label))
	b := []byte(password)
	data := C.CBytes(b)
	for i := range b {
		b[i] = 0
	}
	st := C.mpm_kc_set(acct, label, data, C.size_t(len(b)))
	C.memset(data, 0, C.size_t(len(b)))
	C.free(data)
	if st != C.errSecSuccess {
		return keychainErr(st)
	}
	return nil
}

// Remove deletes the stored password for repo, if any.
func (k *Keyring) Remove(repo string) error {
	acct := C.CString(k.account(repo))
	defer C.free(unsafe.Pointer(acct))
	if st := C.mpm_kc_delete(acct); st != C.errSecSuccess {
		return keychainErr(st)
	}
	return nil
}

func keychainErr(st C.OSStatus) error { return fmt.Errorf("keychain error %d", int(st)) }
