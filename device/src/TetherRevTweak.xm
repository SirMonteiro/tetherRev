// TetherRev.dylib - minimal iOS 7-9 tweak that enables the native hotspot so
// the USB NCM interface leaves NO-CARRIER, then lets tetherrevd own the LAN.
//
// It hooks SpringBoard + Preferences and listens for the TetherRev domain.
// Netrb is called through dlsym so the same dylib builds without Netrb headers.

#import <Foundation/Foundation.h>
#import <UIKit/UIKit.h>
#include <objc/runtime.h>
#include <substrate.h>
#include <dlfcn.h>
#include <notify.h>
#include <string.h>
#include <unistd.h>

typedef void *NETRBClientRef;
typedef NETRBClientRef (*NETRBClientCreate_t)(CFAllocatorRef, dispatch_queue_t, void *);
typedef int (*NETRBClientGetGlobalServiceState_t)(NETRBClientRef, uint32_t *, void **);
typedef int (*NETRBClientSetGlobalServiceState_t)(NETRBClientRef, uint32_t);
typedef void (*NETRBClientDestroy_t)(NETRBClientRef);
typedef int (*WiFiManagerClientSetMISDiscoveryState_t)(void *, int, int);

static NETRBClientCreate_t pCreate;
static NETRBClientGetGlobalServiceState_t pGetState;
static NETRBClientSetGlobalServiceState_t pSetState;
static NETRBClientDestroy_t pDestroy;
static WiFiManagerClientSetMISDiscoveryState_t pSetDiscovery;

static int gApplied = -1;
static int gToken = -1;

static void tb_log(NSString *fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    NSString *msg = [[NSString alloc] initWithFormat:fmt arguments:ap];
    va_end(ap);
    NSLog(@"[TetherRev] %@", msg);
}

static BOOL tb_preference(CFStringRef key, BOOL fallback) {
    CFPropertyListRef v = CFPreferencesCopyAppValue(key,
                          CFSTR("net.tetherrev.tetherrev"));
    BOOL on = fallback;
    if (v) {
        if (CFGetTypeID(v) == CFBooleanGetTypeID()) on = CFBooleanGetValue(v);
        CFRelease(v);
    }
    return on;
}

static void tb_load(void) {
    if (pCreate) return;
    void *netrb = dlopen("/System/Library/PrivateFrameworks/Netrb.framework/Netrb", RTLD_LAZY);
    if (!netrb) return;
    pCreate = (NETRBClientCreate_t)dlsym(netrb, "_NETRBClientCreate");
    pGetState = (NETRBClientGetGlobalServiceState_t)dlsym(netrb, "_NETRBClientGetGlobalServiceState");
    pSetState = (NETRBClientSetGlobalServiceState_t)dlsym(netrb, "_NETRBClientSetGlobalServiceState");
    pDestroy = (NETRBClientDestroy_t)dlsym(netrb, "_NETRBClientDestroy");

    void *wifi = dlopen("/System/Library/PrivateFrameworks/MobileWiFi.framework/MobileWiFi", RTLD_LAZY);
    if (wifi) pSetDiscovery = (WiFiManagerClientSetMISDiscoveryState_t)dlsym(wifi, "_WiFiManagerClientSetMISDiscoveryState");
}

static void tb_apply(BOOL on) {
    tb_load();
    if (!pCreate || !pSetState) {
        tb_log(@"Netrb unavailable");
        return;
    }
    if (gApplied == (on ? 1 : 0)) return;
    dispatch_queue_t q = dispatch_queue_create("com.tetherrev.netrb", NULL);
    NETRBClientRef client = pCreate(kCFAllocatorDefault, q, NULL);
    if (!client) {
        tb_log(@"NETRBClientCreate failed");
        return;
    }
    uint32_t state = 0;
    if (pGetState) (void)pGetState(client, &state, NULL);
    if (on) {
        if (pSetDiscovery) (void)pSetDiscovery(client, 1, 0);
        (void)pSetState(client, 0x3ff);
    } else {
        (void)pSetState(client, 0x3fe);
        if (pSetDiscovery) (void)pSetDiscovery(client, 0, 1);
    }
    if (pDestroy) pDestroy(client);
    gApplied = on ? 1 : 0;
    tb_log(@"hotspot %@ (was %u)", on ? @"on" : @"off", state);
}

static void tb_refresh(void) {
    CFPreferencesAppSynchronize(CFSTR("net.tetherrev.tetherrev"));
    tb_apply(tb_preference(CFSTR("Enabled"), NO));
}

@interface SBStatusBarStateAggregator : NSObject
+ (instancetype)sharedInstance;
- (void)_updateTetheringState;
- (void)_removeTetheringStatusBarStyleOverrideAssertion;
@end

static Class gStatusBarAggregator;
static BOOL gHideBlueBar;
static void (*tb_orig_update_tethering)(id, SEL);

static void tb_update_tethering(SBStatusBarStateAggregator *aggregator, SEL command) {
    if (gHideBlueBar) {
        [aggregator _removeTetheringStatusBarStyleOverrideAssertion];
        return;
    }
    tb_orig_update_tethering(aggregator, command);
}

static void tb_refresh_blue_bar(void) {
    if (!gStatusBarAggregator) return;
    BOOL hide = tb_preference(CFSTR("Enabled"), NO) &&
                !tb_preference(CFSTR("ShowBlueBar"), YES);
    if (gHideBlueBar == hide) return;

    gHideBlueBar = hide;
    [[gStatusBarAggregator sharedInstance] _updateTetheringState];
}

static void tb_hook_blue_bar(void) {
    Class aggregator = objc_getClass("SBStatusBarStateAggregator");
    SEL update = @selector(_updateTetheringState);
    if (!aggregator || !class_getClassMethod(aggregator, @selector(sharedInstance)) ||
        !class_getInstanceMethod(aggregator, update) ||
        !class_getInstanceMethod(aggregator, @selector(_removeTetheringStatusBarStyleOverrideAssertion))) {
        return;
    }
    MSHookMessageEx(aggregator, update, (IMP)tb_update_tethering, (IMP *)&tb_orig_update_tethering);
    gStatusBarAggregator = aggregator;
}

%hook SpringBoard

- (void)applicationDidFinishLaunching:(id)app {
    %orig;
    tb_refresh();
    tb_refresh_blue_bar();
    notify_register_dispatch("net.tetherrev.preferences", &gToken,
                             dispatch_get_main_queue(), ^(int token) {
        (void)token;
        tb_refresh();
        tb_refresh_blue_bar();
    });
}

%end

%hook Preferences

- (void)applicationDidFinishLaunching:(id)app {
    %orig;
    tb_refresh();
}

%end

%ctor {
    if (objc_getClass("SpringBoard")) tb_hook_blue_bar();
    %init;
}
