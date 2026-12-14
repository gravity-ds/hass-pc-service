#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <CoreAudio/CoreAudio.h>
#import <CoreGraphics/CoreGraphics.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static char *pc_copy_nsstring(NSString *value) {
	if (value == nil) {
		return NULL;
	}
	const char *utf8 = [value UTF8String];
	if (utf8 == NULL) {
		return NULL;
	}
	return strdup(utf8);
}

static char *pc_copy_cfstring(CFStringRef value) {
	if (value == NULL) {
		return NULL;
	}
	NSString *string = (__bridge NSString *)value;
	return pc_copy_nsstring(string);
}

static const char *pc_transport_name(UInt32 transport) {
	switch (transport) {
		case kAudioDeviceTransportTypeBuiltIn: return "built-in";
		case kAudioDeviceTransportTypeUSB: return "usb";
		case kAudioDeviceTransportTypeBluetooth: return "bluetooth";
		case kAudioDeviceTransportTypeBluetoothLE: return "bluetooth-le";
		case kAudioDeviceTransportTypeHDMI: return "hdmi";
		case kAudioDeviceTransportTypeDisplayPort: return "displayport";
		case kAudioDeviceTransportTypeAirPlay: return "airplay";
		case kAudioDeviceTransportTypeVirtual: return "virtual";
		case kAudioDeviceTransportTypeAggregate: return "aggregate";
		default: return "other";
	}
}

static int pc_window_is_fullscreen(CFDictionaryRef window) {
	CFDictionaryRef bounds_dict = (CFDictionaryRef)CFDictionaryGetValue(window, kCGWindowBounds);
	if (bounds_dict == NULL) {
		return 0;
	}
	CGRect bounds;
	if (!CGRectMakeWithDictionaryRepresentation(bounds_dict, &bounds)) {
		return 0;
	}
	CGRect display = CGDisplayBounds(CGMainDisplayID());
	return (bounds.origin.x <= 1 && bounds.origin.y <= 1 &&
	        bounds.size.width >= display.size.width - 2 &&
	        bounds.size.height >= display.size.height - 2) ? 1 : 0;
}

static int pc_owner_is_system(const char *name) {
	if (name == NULL) {
		return 1;
	}
	static const char *blocked[] = {
		"Window Server", "Dock", "Control Center", "SystemUIServer",
		"Spotlight", "Notification Center", NULL
	};
	for (int i = 0; blocked[i] != NULL; i++) {
		if (strcmp(name, blocked[i]) == 0) {
			return 1;
		}
	}
	return 0;
}

void pc_active_window(char **app_name, char **app_id, int *pid, char **title, int include_title, int *fullscreen, int *accessibility) {
	*app_name = NULL;
	*app_id = NULL;
	*title = NULL;
	*pid = 0;
	*fullscreen = 0;
	*accessibility = AXIsProcessTrusted() ? 1 : 0;

	CFArrayRef windows = CGWindowListCopyWindowInfo(
		kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements,
		kCGNullWindowID
	);
	if (windows != NULL) {
		for (CFIndex index = 0; index < CFArrayGetCount(windows); index++) {
			CFDictionaryRef window = (CFDictionaryRef)CFArrayGetValueAtIndex(windows, index);
			CFNumberRef layer_ref = (CFNumberRef)CFDictionaryGetValue(window, kCGWindowLayer);
			int layer = 0;
			if (layer_ref == NULL || !CFNumberGetValue(layer_ref, kCFNumberIntType, &layer) || layer != 0) {
				continue;
			}
			CFNumberRef pid_ref = (CFNumberRef)CFDictionaryGetValue(window, kCGWindowOwnerPID);
			int owner_pid = 0;
			if (pid_ref == NULL || !CFNumberGetValue(pid_ref, kCFNumberIntType, &owner_pid) || owner_pid == getpid()) {
				continue;
			}
			CFStringRef owner = (CFStringRef)CFDictionaryGetValue(window, kCGWindowOwnerName);
			if (owner == NULL) {
				continue;
			}
			char *owner_name = pc_copy_cfstring(owner);
			if (pc_owner_is_system(owner_name)) {
				free(owner_name);
				continue;
			}
			*app_name = owner_name;
			*pid = owner_pid;

			NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:owner_pid];
			if (app != nil) {
				if (app.bundleIdentifier != nil) {
					*app_id = pc_copy_nsstring(app.bundleIdentifier);
				}
				if (app.localizedName != nil) {
					free(*app_name);
					*app_name = pc_copy_nsstring(app.localizedName);
				}
			}

			if (include_title) {
				CFStringRef window_name = (CFStringRef)CFDictionaryGetValue(window, kCGWindowName);
				if (window_name != NULL) {
					*title = pc_copy_cfstring(window_name);
				}
				*fullscreen = pc_window_is_fullscreen(window);
			}
			break;
		}
		CFRelease(windows);
	}

	// If CGWindowList is unavailable, fall back to NSWorkspace. Note that
	// NSWorkspace can be unreliable when called from a background Go thread.
	if (*app_name == NULL) {
		NSRunningApplication *app = [[NSWorkspace sharedWorkspace] frontmostApplication];
		if (app != nil) {
			*app_name = pc_copy_nsstring(app.localizedName);
			*app_id = pc_copy_nsstring(app.bundleIdentifier);
			*pid = app.processIdentifier;
		}
	}

	if (!include_title) {
		return;
	}

	// CGWindowList may hide titles without Screen Recording. Fall back to the
	// Accessibility API when the user has granted it.
	if (*title == NULL && *accessibility != 0 && *pid != 0) {
		AXUIElementRef app_element = AXUIElementCreateApplication(*pid);
		if (app_element != NULL) {
			CFTypeRef window = NULL;
			if (AXUIElementCopyAttributeValue(app_element, kAXFocusedWindowAttribute, &window) == kAXErrorSuccess && window != NULL) {
				CFTypeRef title_value = NULL;
				if (AXUIElementCopyAttributeValue(window, kAXTitleAttribute, &title_value) == kAXErrorSuccess && title_value != NULL) {
					*title = pc_copy_cfstring((CFStringRef)title_value);
					CFRelease(title_value);
				}
				CFTypeRef fullscreen_value = NULL;
				if (AXUIElementCopyAttributeValue(window, CFSTR("AXFullScreen"), &fullscreen_value) == kAXErrorSuccess && fullscreen_value != NULL) {
					if (CFGetTypeID(fullscreen_value) == CFBooleanGetTypeID()) {
						*fullscreen = CFBooleanGetValue((CFBooleanRef)fullscreen_value) ? 1 : 0;
					}
					CFRelease(fullscreen_value);
				}
				CFRelease(window);
			}
			CFRelease(app_element);
		}
	}
}

int pc_microphone_in_use(void) {
	AudioObjectPropertyAddress default_address = {
		kAudioHardwarePropertyDefaultInputDevice,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	AudioDeviceID device = kAudioObjectUnknown;
	UInt32 size = sizeof(device);
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &default_address, 0, NULL, &size, &device) != noErr || device == kAudioObjectUnknown) {
		return 0;
	}

	AudioObjectPropertyAddress running_address = {
		kAudioDevicePropertyDeviceIsRunningSomewhere,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	UInt32 running = 0;
	size = sizeof(running);
	if (AudioObjectGetPropertyData(device, &running_address, 0, NULL, &size, &running) != noErr) {
		return 0;
	}
	return running ? 1 : 0;
}

void pc_audio_output(char **name, char **transport, int *headphones) {
	*name = NULL;
	*transport = NULL;
	*headphones = 0;

	AudioObjectPropertyAddress default_address = {
		kAudioHardwarePropertyDefaultOutputDevice,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	AudioDeviceID device = kAudioObjectUnknown;
	UInt32 size = sizeof(device);
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &default_address, 0, NULL, &size, &device) != noErr || device == kAudioObjectUnknown) {
		return;
	}

	AudioObjectPropertyAddress name_address = {
		kAudioDevicePropertyDeviceNameCFString,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	CFStringRef device_name = NULL;
	size = sizeof(device_name);
	if (AudioObjectGetPropertyData(device, &name_address, 0, NULL, &size, &device_name) == noErr && device_name != NULL) {
		*name = pc_copy_cfstring(device_name);
		CFRelease(device_name);
	}

	AudioObjectPropertyAddress transport_address = {
		kAudioDevicePropertyTransportType,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	UInt32 transport_type = 0;
	size = sizeof(transport_type);
	if (AudioObjectGetPropertyData(device, &transport_address, 0, NULL, &size, &transport_type) == noErr) {
		*transport = strdup(pc_transport_name(transport_type));
		if (transport_type == kAudioDeviceTransportTypeBluetooth || transport_type == kAudioDeviceTransportTypeBluetoothLE) {
			*headphones = 1;
		}
	}

	if (*name != NULL) {
		NSString *lower = [[NSString stringWithUTF8String:*name] lowercaseString];
		for (NSString *needle in @[@"headphone", @"headset", @"airpods", @"earpods", @"beats", @"buds"]) {
			if ([lower containsString:needle]) {
				*headphones = 1;
				break;
			}
		}
	}
}

int pc_accessibility_granted(void) {
	return AXIsProcessTrusted() ? 1 : 0;
}

void pc_request_accessibility(void) {
	NSDictionary *options = @{(__bridge NSString *)kAXTrustedCheckOptionPrompt: @YES};
	AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);
}

static int pc_audio_device_is_output(AudioDeviceID device) {
	AudioObjectPropertyAddress address = {
		kAudioDevicePropertyStreams,
		kAudioDevicePropertyScopeOutput,
		kAudioObjectPropertyElementMain
	};
	UInt32 size = 0;
	if (AudioObjectGetPropertyDataSize(device, &address, 0, NULL, &size) != noErr) {
		return 0;
	}
	return size > 0 ? 1 : 0;
}

static AudioDeviceID pc_default_output_device(void) {
	AudioDeviceID device = kAudioObjectUnknown;
	UInt32 size = sizeof(device);
	AudioObjectPropertyAddress address = {
		kAudioHardwarePropertyDefaultOutputDevice,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &address, 0, NULL, &size, &device) != noErr) {
		return kAudioObjectUnknown;
	}
	return device;
}

// Returns one line per output device: uid\tname\ttransport\theadphones\tdefault
char *pc_audio_devices_list(void) {
	AudioObjectPropertyAddress list_address = {
		kAudioHardwarePropertyDevices,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	UInt32 size = 0;
	if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &list_address, 0, NULL, &size) != noErr || size == 0) {
		return NULL;
	}
	UInt32 count = size / sizeof(AudioDeviceID);
	AudioDeviceID *devices = (AudioDeviceID *)malloc(size);
	if (devices == NULL) {
		return NULL;
	}
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &list_address, 0, NULL, &size, devices) != noErr) {
		free(devices);
		return NULL;
	}
	AudioDeviceID default_device = pc_default_output_device();
	NSMutableString *out = [NSMutableString string];
	for (UInt32 index = 0; index < count; index++) {
		AudioDeviceID device = devices[index];
		if (!pc_audio_device_is_output(device)) {
			continue;
		}
		CFStringRef uid = NULL;
		UInt32 uid_size = sizeof(uid);
		AudioObjectPropertyAddress uid_address = {
			kAudioDevicePropertyDeviceUID,
			kAudioObjectPropertyScopeGlobal,
			kAudioObjectPropertyElementMain
		};
		if (AudioObjectGetPropertyData(device, &uid_address, 0, NULL, &uid_size, &uid) != noErr || uid == NULL) {
			continue;
		}
		CFStringRef name = NULL;
		UInt32 name_size = sizeof(name);
		AudioObjectPropertyAddress name_address = {
			kAudioDevicePropertyDeviceNameCFString,
			kAudioObjectPropertyScopeGlobal,
			kAudioObjectPropertyElementMain
		};
		if (AudioObjectGetPropertyData(device, &name_address, 0, NULL, &name_size, &name) != noErr || name == NULL) {
			CFRelease(uid);
			continue;
		}
		UInt32 transport_type = 0;
		UInt32 transport_size = sizeof(transport_type);
		AudioObjectPropertyAddress transport_address = {
			kAudioDevicePropertyTransportType,
			kAudioObjectPropertyScopeGlobal,
			kAudioObjectPropertyElementMain
		};
		AudioObjectGetPropertyData(device, &transport_address, 0, NULL, &transport_size, &transport_type);

		int headphones = (transport_type == kAudioDeviceTransportTypeBluetooth || transport_type == kAudioDeviceTransportTypeBluetoothLE) ? 1 : 0;
		NSString *lower = [[(__bridge NSString *)name lowercaseString] copy];
		for (NSString *needle in @[@"headphone", @"headset", @"airpods", @"earpods", @"beats", @"buds"]) {
			if ([lower containsString:needle]) {
				headphones = 1;
				break;
			}
		}
		[out appendFormat:@"%s\t%s\t%s\t%d\t%d\n",
			[(__bridge NSString *)uid UTF8String],
			[(__bridge NSString *)name UTF8String],
			pc_transport_name(transport_type),
			headphones,
			device == default_device ? 1 : 0];
		CFRelease(uid);
		CFRelease(name);
	}
	free(devices);
	return strdup([out UTF8String]);
}

int pc_set_audio_output(const char *uid) {
	if (uid == NULL) {
		return 0;
	}
	AudioObjectPropertyAddress list_address = {
		kAudioHardwarePropertyDevices,
		kAudioObjectPropertyScopeGlobal,
		kAudioObjectPropertyElementMain
	};
	UInt32 size = 0;
	if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &list_address, 0, NULL, &size) != noErr || size == 0) {
		return 0;
	}
	UInt32 count = size / sizeof(AudioDeviceID);
	AudioDeviceID *devices = (AudioDeviceID *)malloc(size);
	if (devices == NULL) {
		return 0;
	}
	if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &list_address, 0, NULL, &size, devices) != noErr) {
		free(devices);
		return 0;
	}
	NSString *target = [NSString stringWithUTF8String:uid];
	int result = 0;
	for (UInt32 index = 0; index < count; index++) {
		AudioDeviceID device = devices[index];
		if (!pc_audio_device_is_output(device)) {
			continue;
		}
		CFStringRef device_uid = NULL;
		UInt32 uid_size = sizeof(device_uid);
		AudioObjectPropertyAddress uid_address = {
			kAudioDevicePropertyDeviceUID,
			kAudioObjectPropertyScopeGlobal,
			kAudioObjectPropertyElementMain
		};
		if (AudioObjectGetPropertyData(device, &uid_address, 0, NULL, &uid_size, &device_uid) != noErr || device_uid == NULL) {
			continue;
		}
		BOOL matches = [[(__bridge NSString *)device_uid copy] isEqualToString:target];
		CFRelease(device_uid);
		if (!matches) {
			continue;
		}
		AudioObjectPropertyAddress default_address = {
			kAudioHardwarePropertyDefaultOutputDevice,
			kAudioObjectPropertyScopeGlobal,
			kAudioObjectPropertyElementMain
		};
		if (AudioObjectSetPropertyData(kAudioObjectSystemObject, &default_address, 0, NULL, sizeof(device), &device) == noErr) {
			result = 1;
		}
		break;
	}
	free(devices);
	return result;
}
