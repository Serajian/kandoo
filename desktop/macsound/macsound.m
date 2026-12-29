#import <CoreAudio/AudioHardwareTapping.h>
#import <CoreAudio/CATapDescription.h>
#import <CoreAudio/CoreAudio.h>
#import <Foundation/Foundation.h>
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <unistd.h>

#include "macsound.h"

// Which program a process works for. The page of Kandoo plays its sound in a process of
// WebKit, and every program with a page has one of the same name. Only this tells them
// apart, and it is in no header.
static pid_t (*owner)(pid_t);

static AudioObjectPropertyAddress at(AudioObjectPropertySelector what) {
	return (AudioObjectPropertyAddress){what, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
}

bool macsound_can(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{ owner = dlsym(RTLD_DEFAULT, "responsibility_get_pid_responsible_for_pid"); });
	if (@available(macOS 14.4, *)) return owner != NULL;
	return false;
}

// ours are the processes that play for Kandoo itself: the voice of the other one in a
// call is among them, and must not go back there.
// shortcut: a process that begins to play after the start is not left out. In a call the
// one of the page plays already; look again when Kandoo gets another that plays.
static NSArray<NSNumber *> *ours(void) {
	AudioObjectPropertyAddress all = at(kAudioHardwarePropertyProcessObjectList), pid = at(kAudioProcessPropertyPID);
	UInt32 size = 0;
	if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &all, 0, NULL, &size)) return @[];
	NSMutableData *list = [NSMutableData dataWithLength:size];
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &all, 0, NULL, &size, list.mutableBytes)) return @[];
	const AudioObjectID *process = list.bytes;
	NSMutableArray *found = [NSMutableArray new];
	for (UInt32 i = 0; i < size / sizeof *process; i++) {
		pid_t p = 0;
		UInt32 n = sizeof p;
		if (!AudioObjectGetPropertyData(process[i], &pid, 0, NULL, &n, &p) && owner(p) == owner(getpid())) [found addObject:@(process[i])];
	}
	return found;
}

@interface KandooListener : NSObject {
	@public
	AudioObjectID tap, device;
	AudioDeviceIOProcID proc;
	int in; // the end that is written to. Only the queue uses it, -1 when closed
	dispatch_queue_t queue;
	AudioObjectPropertyListenerBlock changed;
}
@end
@implementation KandooListener
@end

// put writes what fits. A reader that hangs loses sound, and nothing waits for it. Pieces
// up to PIPE_BUF go in whole or not at all, so no sample is ever cut.
static void put(int fd, const char *from, size_t left) {
	while (left > 0) {
		size_t n = MIN(left, (size_t)PIPE_BUF);
		if (write(fd, from, n) < 0 && errno != EINTR) return;
		from += n;
		left -= n;
	}
}

// finish ends the sound for the reader. It runs on the queue.
static void finish(KandooListener *l) {
	if (!l || l->in < 0) return;
	close(l->in);
	l->in = -1;
}

void macsound_stop(void *listener) {
	KandooListener *l = CFBridgingRelease(listener);
	AudioObjectPropertyAddress form = at(kAudioTapPropertyFormat), output = at(kAudioHardwarePropertyDefaultOutputDevice);
	if (l->changed) {
		AudioObjectRemovePropertyListenerBlock(l->tap, &form, l->queue, l->changed);
		AudioObjectRemovePropertyListenerBlock(kAudioObjectSystemObject, &output, l->queue, l->changed);
	}
	if (l->proc) {
		AudioDeviceStop(l->device, l->proc);
		AudioDeviceDestroyIOProcID(l->device, l->proc);
	}
	if (l->device) AudioHardwareDestroyAggregateDevice(l->device);
	if (@available(macOS 14.4, *)) {
		if (l->tap) AudioHardwareDestroyProcessTap(l->tap);
	}
	dispatch_sync(l->queue, ^{ finish(l); });
}

// begin returns 0, or a code and in *step what failed. macsound_stop cleans up after both.
static int begin(KandooListener *l, int *out, double *rate, const char **step) API_AVAILABLE(macos(14.4)) {
	OSStatus code;
	*step = "find the sound of Kandoo";
	NSArray *own = ours();
	if (own.count == 0) return -1;

	*step = "make a tap";
	CATapDescription *what = [[CATapDescription alloc] initMonoGlobalTapButExcludeProcesses:own];
	what.privateTap = YES;
	what.name = @"Kandoo";
	if ((code = AudioHardwareCreateProcessTap(what, &l->tap))) return code;

	*step = "read the form of the sound";
	AudioStreamBasicDescription form = {0};
	UInt32 size = sizeof form;
	AudioObjectPropertyAddress formOf = at(kAudioTapPropertyFormat), output = at(kAudioHardwarePropertyDefaultOutputDevice);
	if ((code = AudioObjectGetPropertyData(l->tap, &formOf, 0, NULL, &size, &form))) return code;
	if (!(form.mFormatFlags & kAudioFormatFlagIsFloat) || form.mBitsPerChannel != 32 || form.mChannelsPerFrame != 1) return -1;
	*rate = form.mSampleRate;

	*step = "make a device";
	NSDictionary *plan = @{
		@kAudioAggregateDeviceNameKey : @"Kandoo",
		@kAudioAggregateDeviceUIDKey : NSUUID.UUID.UUIDString,
		@kAudioAggregateDeviceIsPrivateKey : @YES,
		@kAudioAggregateDeviceTapAutoStartKey : @YES,
		@kAudioAggregateDeviceTapListKey : @[ @{@kAudioSubTapUIDKey : what.UUID.UUIDString, @kAudioSubTapDriftCompensationKey : @YES} ],
	};
	if ((code = AudioHardwareCreateAggregateDevice((__bridge CFDictionaryRef)plan, &l->device))) return code;

	*step = "open a pipe";
	int ends[2];
	if (pipe(ends)) return errno;
	for (int i = 0; i < 2; i++) {
		fcntl(ends[i], F_SETFD, FD_CLOEXEC);
		fcntl(ends[i], F_SETFL, O_NONBLOCK);
	}
	fcntl(ends[1], F_SETNOSIGPIPE, 1);
	*out = ends[0];
	l->in = ends[1];

	// Headphones that come or go change the rate, and the reader begins anew.
	__weak KandooListener *weak = l;
	l->changed = ^(UInt32 n, const AudioObjectPropertyAddress *which) { finish(weak); };
	AudioObjectAddPropertyListenerBlock(l->tap, &formOf, l->queue, l->changed);
	AudioObjectAddPropertyListenerBlock(kAudioObjectSystemObject, &output, l->queue, l->changed);

	*step = "listen";
	code = AudioDeviceCreateIOProcIDWithBlock(&l->proc, l->device, l->queue, ^(const AudioTimeStamp *now, const AudioBufferList *sound, const AudioTimeStamp *then, AudioBufferList *none, const AudioTimeStamp *later) {
		KandooListener *l = weak;
		if (l && l->in >= 0 && sound->mNumberBuffers > 0) put(l->in, sound->mBuffers[0].mData, sound->mBuffers[0].mDataByteSize);
	});
	return code ? code : AudioDeviceStart(l->device, l->proc);
}

void *macsound_start(int *out, double *rate, const char **step, int *code) {
	*out = -1;
	if (@available(macOS 14.4, *)) {
		@autoreleasepool {
			KandooListener *l = [KandooListener new];
			l->in = -1;
			l->queue = dispatch_queue_create("com.serajian.kandoo.macsound", NULL);
			void *held = (void *)CFBridgingRetain(l);
			if (!(*code = begin(l, out, rate, step))) return held;
			macsound_stop(held);
			if (*out >= 0) close(*out);
			return NULL;
		}
	}
	*step = "find macOS 14.4";
	*code = -1;
	return NULL;
}
