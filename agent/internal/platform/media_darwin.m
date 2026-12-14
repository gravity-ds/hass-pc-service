#define OS_OBJECT_USE_OBJC 0
#import <Foundation/Foundation.h>
#import <CoreFoundation/CoreFoundation.h>
#include <dlfcn.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>
#include <string.h>

// MediaRemote is a private framework that powers Now Playing and the media
// keys on macOS. It is loaded dynamically so the agent still starts when a
// future macOS restricts it; callers fall back to AppleScript for Music and
// Spotify in that case.

typedef void (^PcMRNowPlayingBlock)(CFDictionaryRef info);
typedef void (^PcMRPlayingBlock)(Boolean playing);
typedef void (^PcMRPIDBlock)(int pid);

typedef void (*PcMRGetNowPlayingFn)(dispatch_queue_t queue, PcMRNowPlayingBlock block);
typedef void (*PcMRGetPlayingFn)(dispatch_queue_t queue, PcMRPlayingBlock block);
typedef Boolean (*PcMRSendCommandFn)(int command, CFTypeRef options);
typedef void (*PcMRGetPIDFn)(dispatch_queue_t queue, PcMRPIDBlock block);

static void *pc_mr_handle = NULL;
static int pc_mr_loaded = 0;
static PcMRGetNowPlayingFn pc_mr_get_now_playing = NULL;
static PcMRGetPlayingFn pc_mr_get_playing = NULL;
static PcMRSendCommandFn pc_mr_send_command = NULL;
static PcMRGetPIDFn pc_mr_get_pid = NULL;

static void pc_mr_load(void) {
	if (pc_mr_loaded) {
		return;
	}
	pc_mr_loaded = 1;
	pc_mr_handle = dlopen("/System/Library/PrivateFrameworks/MediaRemote.framework/MediaRemote", RTLD_LAZY);
	if (pc_mr_handle == NULL) {
		return;
	}
	pc_mr_get_now_playing = (PcMRGetNowPlayingFn)dlsym(pc_mr_handle, "MRMediaRemoteGetNowPlayingInfo");
	pc_mr_get_playing = (PcMRGetPlayingFn)dlsym(pc_mr_handle, "MRMediaRemoteGetNowPlayingApplicationIsPlaying");
	pc_mr_send_command = (PcMRSendCommandFn)dlsym(pc_mr_handle, "MRMediaRemoteSendCommand");
	pc_mr_get_pid = (PcMRGetPIDFn)dlsym(pc_mr_handle, "MRMediaRemoteGetNowPlayingApplicationPID");
}

static char *pc_copy_cfstring_utf8(CFStringRef value) {
	if (value == NULL) {
		return NULL;
	}
	CFIndex size = CFStringGetMaximumSizeForEncoding(CFStringGetLength(value), kCFStringEncodingUTF8) + 1;
	char *buffer = (char *)malloc((size_t)size);
	if (buffer == NULL) {
		return NULL;
	}
	if (!CFStringGetCString(value, buffer, size, kCFStringEncodingUTF8)) {
		free(buffer);
		return NULL;
	}
	return buffer;
}

static char *pc_copy_string_key(CFDictionaryRef info, CFStringRef key) {
	CFTypeRef value = CFDictionaryGetValue(info, key);
	if (value == NULL || CFGetTypeID(value) != CFStringGetTypeID()) {
		return NULL;
	}
	return pc_copy_cfstring_utf8((CFStringRef)value);
}

static double pc_number_key(CFDictionaryRef info, CFStringRef key) {
	CFTypeRef value = CFDictionaryGetValue(info, key);
	if (value == NULL || CFGetTypeID(value) != CFNumberGetTypeID()) {
		return 0.0;
	}
	double number = 0.0;
	CFNumberGetValue((CFNumberRef)value, kCFNumberDoubleType, &number);
	return number;
}

int pc_media_available(void) {
	pc_mr_load();
	return pc_mr_get_now_playing != NULL ? 1 : 0;
}

int pc_media_snapshot(
	char **title,
	char **artist,
	char **album,
	double *position,
	double *duration,
	int *playing,
	int *pid,
	unsigned char **artwork,
	int *artwork_len
) {
	*title = NULL;
	*artist = NULL;
	*album = NULL;
	*position = 0.0;
	*duration = 0.0;
	*playing = 0;
	*pid = 0;
	*artwork = NULL;
	*artwork_len = 0;

	pc_mr_load();
	if (pc_mr_get_now_playing == NULL) {
		return 0;
	}

	__block CFDictionaryRef info = NULL;
	dispatch_semaphore_t semaphore = dispatch_semaphore_create(0);
	dispatch_queue_t queue = dispatch_get_global_queue(DISPATCH_QUEUE_PRIORITY_DEFAULT, 0);
	pc_mr_get_now_playing(queue, ^(CFDictionaryRef dictionary) {
		if (dictionary != NULL) {
			info = (CFDictionaryRef)CFRetain(dictionary);
		}
		dispatch_semaphore_signal(semaphore);
	});
	dispatch_semaphore_wait(semaphore, dispatch_time(DISPATCH_TIME_NOW, 700 * NSEC_PER_MSEC));
	dispatch_release(semaphore);
	if (info == NULL) {
		return 0;
	}

	*title = pc_copy_string_key(info, CFSTR("kMRMediaRemoteNowPlayingInfoTitle"));
	*artist = pc_copy_string_key(info, CFSTR("kMRMediaRemoteNowPlayingInfoArtist"));
	*album = pc_copy_string_key(info, CFSTR("kMRMediaRemoteNowPlayingInfoAlbum"));
	*duration = pc_number_key(info, CFSTR("kMRMediaRemoteNowPlayingInfoDuration"));
	*position = pc_number_key(info, CFSTR("kMRMediaRemoteNowPlayingInfoElapsedTime"));
	double rate = pc_number_key(info, CFSTR("kMRMediaRemoteNowPlayingInfoPlaybackRate"));
	if (rate > 0.0) {
		*playing = 1;
	} else if (pc_mr_get_playing != NULL) {
		__block Boolean isPlaying = false;
		dispatch_semaphore_t playingSemaphore = dispatch_semaphore_create(0);
		pc_mr_get_playing(queue, ^(Boolean value) {
			isPlaying = value;
			dispatch_semaphore_signal(playingSemaphore);
		});
		dispatch_semaphore_wait(playingSemaphore, dispatch_time(DISPATCH_TIME_NOW, 300 * NSEC_PER_MSEC));
		dispatch_release(playingSemaphore);
		*playing = isPlaying ? 1 : 0;
	}

	CFTypeRef art = CFDictionaryGetValue(info, CFSTR("kMRMediaRemoteNowPlayingInfoArtworkData"));
	if (art != NULL && CFGetTypeID(art) == CFDataGetTypeID()) {
		CFIndex length = CFDataGetLength((CFDataRef)art);
		if (length > 0 && length <= 4 * 1024 * 1024) {
			unsigned char *copy = (unsigned char *)malloc((size_t)length);
			if (copy != NULL) {
				CFDataGetBytes((CFDataRef)art, CFRangeMake(0, length), copy);
				*artwork = copy;
				*artwork_len = (int)length;
			}
		}
	}

	if (pc_mr_get_pid != NULL) {
		__block int processID = 0;
		dispatch_semaphore_t pidSemaphore = dispatch_semaphore_create(0);
		pc_mr_get_pid(queue, ^(int value) {
			processID = value;
			dispatch_semaphore_signal(pidSemaphore);
		});
		dispatch_semaphore_wait(pidSemaphore, dispatch_time(DISPATCH_TIME_NOW, 300 * NSEC_PER_MSEC));
		dispatch_release(pidSemaphore);
		*pid = processID;
	}

	CFRelease(info);
	if (*title == NULL && *artist == NULL && *album == NULL) {
		if (*artwork != NULL) {
			free(*artwork);
			*artwork = NULL;
			*artwork_len = 0;
		}
		return 0;
	}
	return 1;
}

// Commands follow the MediaRemote enumeration: 0 play, 1 pause,
// 2 toggle, 3 stop, 4 next, 5 previous.
int pc_media_command(int command) {
	pc_mr_load();
	if (pc_mr_send_command == NULL) {
		return 0;
	}
	return pc_mr_send_command(command, NULL) ? 1 : 0;
}
