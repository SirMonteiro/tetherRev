#line 1 "device/src/TetherRevTweak.xm"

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
typedef int (*NETRBClientGetGlobalServiceState_t)(NETRBClientRef, uint32_t *, uint32_t *);
typedef int (*NETRBClientSetGlobalServiceState_t)(NETRBClientRef, uint32_t);
typedef void (*NETRBClientDestroy_t)(NETRBClientRef);
typedef int (*WiFiManagerClientSetMISDiscoveryState_t)(void *, int, int);

@interface MISManager : NSObject
+ (instancetype)sharedManager;
- (void)authenticate;
- (BOOL)getState:(int *)state andReason:(int *)reason;
- (void)setState:(int)state;
@end

static NETRBClientCreate_t pCreate;
static NETRBClientGetGlobalServiceState_t pGetState;
static NETRBClientSetGlobalServiceState_t pSetState;
static NETRBClientDestroy_t pDestroy;
static WiFiManagerClientSetMISDiscoveryState_t pSetDiscovery;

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

static void tb_authenticate_mis(void) {
    Class mis = objc_getClass("MISManager");
    if (!mis) {
        NSBundle *wms = [NSBundle bundleWithPath:@"/System/Library/PreferenceBundles/WirelessModemSettings.bundle"];
        [wms load];
        mis = objc_getClass("MISManager");
    }
    if (!mis || !class_getClassMethod(mis, @selector(sharedManager))) return;
    id manager = [mis sharedManager];
    if ([manager respondsToSelector:@selector(authenticate)]) {
        [manager authenticate];
        tb_log(@"requested MIS authentication");
    }
}

static void tb_apply_attempt(BOOL on, int retriesLeft) {
    tb_load();
    if (!pCreate || !pSetState) {
        tb_log(@"Netrb unavailable");
        return;
    }
    dispatch_queue_t q = dispatch_queue_create("com.tetherrev.netrb", NULL);
    NETRBClientRef client = pCreate(kCFAllocatorDefault, q, NULL);
    if (!client) {
        tb_log(@"NETRBClientCreate failed");
        return;
    }
    uint32_t state = 0;
    uint32_t reason = 0;
    if (pGetState) (void)pGetState(client, &state, &reason);

    uint32_t desired = on ? 0x3ff : 0x3fe;
    if (state == desired) {
        if (pDestroy) pDestroy(client);
        return;
    }

    if (on && state != 0x3fe) {
        tb_authenticate_mis();
    }

    if (on) {
        if (pSetDiscovery) (void)pSetDiscovery(client, 1, 0);
        (void)pSetState(client, 0x3ff);
    } else {
        (void)pSetState(client, 0x3fe);
        if (pSetDiscovery) (void)pSetDiscovery(client, 0, 1);
    }

    uint32_t afterState = 0;
    uint32_t afterReason = 0;
    if (pGetState) (void)pGetState(client, &afterState, &afterReason);
    if (pDestroy) pDestroy(client);

    tb_log(@"hotspot %@ (was %u reason %u, now %u reason %u)",
           on ? @"on" : @"off", state, reason, afterState, afterReason);

    if (on && afterState != 0x3ff && retriesLeft > 0) {
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(2 * NSEC_PER_SEC)),
                       dispatch_get_main_queue(), ^{
            CFPreferencesAppSynchronize(CFSTR("net.tetherrev.tetherrev"));
            if (tb_preference(CFSTR("Enabled"), NO)) {
                tb_apply_attempt(YES, retriesLeft - 1);
            }
        });
    }
}

static void tb_refresh(void) {
    CFPreferencesAppSynchronize(CFSTR("net.tetherrev.tetherrev"));
    tb_apply_attempt(tb_preference(CFSTR("Enabled"), NO), 3);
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

#include <substrate.h>
#if defined(__clang__)
#if __has_feature(objc_arc)
#define _LOGOS_SELF_TYPE_NORMAL __unsafe_unretained
#define _LOGOS_SELF_TYPE_INIT __attribute__((ns_consumed))
#define _LOGOS_SELF_CONST const
#define _LOGOS_RETURN_RETAINED __attribute__((ns_returns_retained))
#else
#define _LOGOS_SELF_TYPE_NORMAL
#define _LOGOS_SELF_TYPE_INIT
#define _LOGOS_SELF_CONST
#define _LOGOS_RETURN_RETAINED
#endif
#else
#define _LOGOS_SELF_TYPE_NORMAL
#define _LOGOS_SELF_TYPE_INIT
#define _LOGOS_SELF_CONST
#define _LOGOS_RETURN_RETAINED
#endif

__asm__(".linker_option \"-framework\", \"CydiaSubstrate\"");

@class SpringBoard; @class Preferences;
static void (*_logos_orig$_ungrouped$SpringBoard$applicationDidFinishLaunching$)(_LOGOS_SELF_TYPE_NORMAL SpringBoard* _LOGOS_SELF_CONST, SEL, id);
static void _logos_method$_ungrouped$SpringBoard$applicationDidFinishLaunching$(_LOGOS_SELF_TYPE_NORMAL SpringBoard* _LOGOS_SELF_CONST, SEL, id);
static void (*_logos_orig$_ungrouped$Preferences$applicationDidFinishLaunching$)(_LOGOS_SELF_TYPE_NORMAL Preferences* _LOGOS_SELF_CONST, SEL, id);
static void _logos_method$_ungrouped$Preferences$applicationDidFinishLaunching$(_LOGOS_SELF_TYPE_NORMAL Preferences* _LOGOS_SELF_CONST, SEL, id);

static void _logos_method$_ungrouped$SpringBoard$applicationDidFinishLaunching$(_LOGOS_SELF_TYPE_NORMAL SpringBoard* _LOGOS_SELF_CONST __unused self, SEL __unused _cmd, id app) {
    _logos_orig$_ungrouped$SpringBoard$applicationDidFinishLaunching$(self, _cmd, app);
    tb_refresh();
    tb_refresh_blue_bar();
    notify_register_dispatch("net.tetherrev.preferences", &gToken,
                             dispatch_get_main_queue(), ^(int token) {
        (void)token;
        tb_refresh();
        tb_refresh_blue_bar();
    });
}

static void _logos_method$_ungrouped$Preferences$applicationDidFinishLaunching$(_LOGOS_SELF_TYPE_NORMAL Preferences* _LOGOS_SELF_CONST __unused self, SEL __unused _cmd, id app) {
    _logos_orig$_ungrouped$Preferences$applicationDidFinishLaunching$(self, _cmd, app);
    tb_refresh();
}

static __attribute__((constructor)) void _logosLocalCtor_a40d8748(int __attribute__((__unused__)) argc, char __attribute__((__unused__)) **argv, char __attribute__((__unused__)) **envp) {
    if (objc_getClass("SpringBoard")) tb_hook_blue_bar();
    {
        Class _logos_class$_ungrouped$SpringBoard = objc_getClass("SpringBoard");
        if (_logos_class$_ungrouped$SpringBoard) {
            MSHookMessageEx(_logos_class$_ungrouped$SpringBoard, @selector(applicationDidFinishLaunching:), (IMP)&_logos_method$_ungrouped$SpringBoard$applicationDidFinishLaunching$, (IMP*)&_logos_orig$_ungrouped$SpringBoard$applicationDidFinishLaunching$);
        }
        Class _logos_class$_ungrouped$Preferences = objc_getClass("Preferences");
        if (_logos_class$_ungrouped$Preferences) {
            MSHookMessageEx(_logos_class$_ungrouped$Preferences, @selector(applicationDidFinishLaunching:), (IMP)&_logos_method$_ungrouped$Preferences$applicationDidFinishLaunching$, (IMP*)&_logos_orig$_ungrouped$Preferences$applicationDidFinishLaunching$);
        }
    }
}
