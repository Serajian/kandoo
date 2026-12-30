#import <AVFoundation/AVFoundation.h>
#import <UserNotifications/UserNotifications.h>
#include <dlfcn.h>

#include "macaccess.h"

// The Mac tells about the sound of other programs only here, and it is in no header.
static CFStringRef const sound = CFSTR("kTCCServiceAudioCapture");
static int (*preflight)(CFStringRef, CFDictionaryRef);
static void (*request)(CFStringRef, CFDictionaryRef, void (^)(BOOL));

static bool hasSound(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		void *tcc = dlopen("/System/Library/PrivateFrameworks/TCC.framework/Versions/A/TCC", RTLD_LAZY);
		if (!tcc) return;
		preflight = dlsym(tcc, "TCCAccessPreflight");
		request = dlsym(tcc, "TCCAccessRequest");
	});
	return preflight && request;
}

static int notifications(void) {
	__block int state = macaccess_unknown;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	[UNUserNotificationCenter.currentNotificationCenter getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *s) {
		switch (s.authorizationStatus) {
			case UNAuthorizationStatusNotDetermined: state = macaccess_unasked; break;
			case UNAuthorizationStatusDenied: state = macaccess_denied; break;
			default: state = macaccess_given;
		}
		dispatch_semaphore_signal(done);
	}];
	if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC))) return macaccess_unknown;
	return state;
}

static int device(AVMediaType type) {
	switch ([AVCaptureDevice authorizationStatusForMediaType:type]) {
		case AVAuthorizationStatusNotDetermined: return macaccess_unasked;
		case AVAuthorizationStatusAuthorized: return macaccess_given;
		default: return macaccess_denied;
	}
}

int macaccess_state(int what) {
	@autoreleasepool {
		switch (what) {
			case macaccess_notifications: return notifications();
			case macaccess_microphone: return device(AVMediaTypeAudio);
			case macaccess_camera: return device(AVMediaTypeVideo);
			case macaccess_sound:
				if (!hasSound()) return macaccess_unknown;
				switch (preflight(sound, NULL)) {
					case 0: return macaccess_given;
					case 1: return macaccess_denied;
					default: return macaccess_unasked;
				}
		}
		return macaccess_unknown;
	}
}

void macaccess_ask(int what) {
	@autoreleasepool {
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		void (^answered)(BOOL) = ^(BOOL yes) { dispatch_semaphore_signal(done); };
		if (what == macaccess_notifications) {
			[UNUserNotificationCenter.currentNotificationCenter
				requestAuthorizationWithOptions:UNAuthorizationOptionAlert | UNAuthorizationOptionSound | UNAuthorizationOptionBadge
				completionHandler:^(BOOL yes, NSError *error) { answered(yes); }];
		} else if (what == macaccess_microphone || what == macaccess_camera) {
			[AVCaptureDevice requestAccessForMediaType:what == macaccess_camera ? AVMediaTypeVideo : AVMediaTypeAudio completionHandler:answered];
		} else if (what == macaccess_sound && hasSound()) {
			request(sound, NULL, answered);
		} else {
			return;
		}
		dispatch_semaphore_wait(done, what == macaccess_notifications ? dispatch_time(DISPATCH_TIME_NOW, 30 * NSEC_PER_SEC) : DISPATCH_TIME_FOREVER);
	}
}
