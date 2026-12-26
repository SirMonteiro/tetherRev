#line 1 "device/src/TetherRevTweak.xm"

#import <Foundation/Foundation.h>
#include <objc/runtime.h>
#include <substrate.h>
#include <dlfcn.h>
#include <notify.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

typedef struct {
    int32_t domain;
    int32_t error;
} CTError;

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
static int gMisdToken = -1;
static BOOL gMisdEnabled = NO;

static void tb_log(NSString *fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    NSString *msg = [[NSString alloc] initWithFormat:fmt arguments:ap];
    va_end(ap);
    NSLog(@"[TetherRev] %@", msg);
}

static BOOL tb_preference(CFStringRef key, BOOL fallback) {
    CFPreferencesSynchronize(CFSTR("net.tetherrev.tetherrev"),
                             CFSTR("mobile"), kCFPreferencesAnyHost);
    CFPropertyListRef v = CFPreferencesCopyValue(key,
                          CFSTR("net.tetherrev.tetherrev"),
                          CFSTR("mobile"), kCFPreferencesAnyHost);
    if (!v) {
        v = CFPreferencesCopyAppValue(key, CFSTR("net.tetherrev.tetherrev"));
    }
    BOOL on = fallback;
    if (v) {
        if (CFGetTypeID(v) == CFBooleanGetTypeID()) on = CFBooleanGetValue(v);
        CFRelease(v);
    }
    return on;
}

static CFStringRef gKeyTethering;
static CFStringRef gResultAllowed;
static CFStringRef gKeyDataServices;
static CFStringRef gSvcInternet;
static CFStringRef gSvcAuth;
static CFStringRef gSvcTraffic;
static CFStringRef gKeyDataActive;
static CFStringRef gKeyDataIndicator;

static CTError (*orig_GetCarrierEntitlements)(void *, CFDictionaryRef *);
static CTError (*orig_GetDataServiceAvailability)(void *, CFDictionaryRef *);
static CTError (*orig_GetCellularDataIsEnabled)(void *, Boolean *);
static CTError (*orig_IsDataAttached)(void *, Boolean *);
static CTError (*orig_IsInHomeCountry)(void *, Boolean *);
static CTError (*orig_CopyDataStatus)(void *, int32_t, CFDictionaryRef *);
static CTError (*orig_GetPacketContextActive)(void *, CFStringRef, Boolean *, int32_t *);
static CTError (*orig_SetPacketProtocolActive)(void *, CFStringRef, uint32_t, Boolean);
static CTError (*orig_CopyPacketContextIfName)(void *, CFStringRef, CFStringRef *);
static CTError (*orig_TetheringAssertionCreate)(void *, CFStringRef, int32_t, CFStringRef, void *);

static inline CTError ct_ok(void) {
    CTError ok = {0, 0};
    return ok;
}

static CTError hook_GetCarrierEntitlements(void *conn, CFDictionaryRef *outDict) {
    if (!gMisdEnabled || !gKeyTethering || !gResultAllowed) {
        return orig_GetCarrierEntitlements(conn, outDict);
    }
    if (outDict) {
        const void *keys[] = {gKeyTethering};
        const void *vals[] = {gResultAllowed};
        *outDict = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 1,
                                      &kCFTypeDictionaryKeyCallBacks,
                                      &kCFTypeDictionaryValueCallBacks);
    }
    return ct_ok();
}

static CTError hook_GetDataServiceAvailability(void *conn, CFDictionaryRef *outDict) {
    if (!gMisdEnabled || !gKeyDataServices || !gSvcInternet || !gSvcAuth || !gSvcTraffic) {
        return orig_GetDataServiceAvailability(conn, outDict);
    }
    if (outDict) {
        const void *svcs[] = {gSvcInternet, gSvcAuth, gSvcTraffic};
        CFArrayRef arr = CFArrayCreate(kCFAllocatorDefault, svcs, 3, &kCFTypeArrayCallBacks);
        const void *keys[] = {gKeyDataServices};
        const void *vals[] = {arr};
        *outDict = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 1,
                                      &kCFTypeDictionaryKeyCallBacks,
                                      &kCFTypeDictionaryValueCallBacks);
        if (arr) CFRelease(arr);
    }
    return ct_ok();
}

static CTError hook_GetCellularDataIsEnabled(void *conn, Boolean *outEnabled) {
    if (!gMisdEnabled) {
        return orig_GetCellularDataIsEnabled(conn, outEnabled);
    }
    if (outEnabled) *outEnabled = true;
    return ct_ok();
}

static CTError hook_IsDataAttached(void *conn, Boolean *outAttached) {
    if (!gMisdEnabled) {
        return orig_IsDataAttached(conn, outAttached);
    }
    if (outAttached) *outAttached = true;
    return ct_ok();
}

static CTError hook_IsInHomeCountry(void *conn, Boolean *outHome) {
    if (!gMisdEnabled) {
        return orig_IsInHomeCountry(conn, outHome);
    }
    if (outHome) *outHome = true;
    return ct_ok();
}

static CTError hook_CopyDataStatus(void *conn, int32_t contextID, CFDictionaryRef *outDict) {
    if (!gMisdEnabled || !gKeyDataActive || !gKeyDataIndicator) {
        return orig_CopyDataStatus(conn, contextID, outDict);
    }
    if (outDict) {
        const void *keys[] = {gKeyDataActive, gKeyDataIndicator};
        const void *vals[] = {kCFBooleanTrue, CFSTR("kCTRegistrationDataIndicator3G")};
        *outDict = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 2,
                                      &kCFTypeDictionaryKeyCallBacks,
                                      &kCFTypeDictionaryValueCallBacks);
    }
    return ct_ok();
}

static CTError hook_GetPacketContextActive(void *conn, CFStringRef serviceType,
                                           Boolean *outActive, int32_t *outContextID) {
    if (!gMisdEnabled) {
        return orig_GetPacketContextActive(conn, serviceType, outActive, outContextID);
    }
    if (outActive) *outActive = true;
    if (outContextID) *outContextID = 0;
    return ct_ok();
}

static CTError hook_SetPacketProtocolActive(void *conn, CFStringRef serviceType,
                                            uint32_t proto, Boolean active) {
    if (!gMisdEnabled) {
        return orig_SetPacketProtocolActive(conn, serviceType, proto, active);
    }
    return ct_ok();
}

static CTError hook_CopyPacketContextIfName(void *conn, CFStringRef serviceType,
                                            CFStringRef *outIfName) {
    if (!gMisdEnabled) {
        return orig_CopyPacketContextIfName(conn, serviceType, outIfName);
    }
    if (outIfName) {
        *outIfName = CFStringCreateCopy(kCFAllocatorDefault, CFSTR("pdp_ip0"));
    }
    return ct_ok();
}

static CTError hook_TetheringAssertionCreate(void *conn, CFStringRef serviceType,
                                             int32_t contextID, CFStringRef name,
                                             void *outAssertion) {
    if (!gMisdEnabled) {
        return orig_TetheringAssertionCreate(conn, serviceType, contextID, name, outAssertion);
    }
    return ct_ok();
}

static CFStringRef load_cfstring_sym(void *handle, const char *name) {
    CFStringRef *ptr = (CFStringRef *)dlsym(handle, name);
    return (ptr && *ptr) ? *ptr : NULL;
}

static void tb_hook_ct(void *ct, const char *name, void *replacement, void **original) {
    void *sym = dlsym(ct, name);
    if (sym) {
        MSHookFunction(sym, replacement, original);
    }
}

static void tb_install_misd_hooks(void) {
    gMisdEnabled = tb_preference(CFSTR("Enabled"), NO);
    notify_register_dispatch("net.tetherrev.preferences", &gMisdToken,
                             dispatch_get_global_queue(DISPATCH_QUEUE_PRIORITY_DEFAULT, 0),
                             ^(int token) {
        (void)token;
        gMisdEnabled = tb_preference(CFSTR("Enabled"), NO);
        tb_log(@"misd enabled=%d", gMisdEnabled);
    });

    void *ct = dlopen("/System/Library/Frameworks/CoreTelephony.framework/CoreTelephony", RTLD_LAZY);
    if (!ct) {
        tb_log(@"misd: CoreTelephony unavailable");
        return;
    }

    gKeyTethering = load_cfstring_sym(ct, "kCTCarrierEntitlementKeyTethering");
    gResultAllowed = load_cfstring_sym(ct, "kCTCarrierEntitlementResultAllowed");
    gKeyDataServices = load_cfstring_sym(ct, "kCTRegistrationDataConnectionServices");
    gSvcInternet = load_cfstring_sym(ct, "kCTDataConnectionServiceTypeInternet");
    gSvcAuth = load_cfstring_sym(ct, "kCTDataConnectionServiceTypeWirelessModemAuthentication");
    gSvcTraffic = load_cfstring_sym(ct, "kCTDataConnectionServiceTypeWirelessModemTraffic");
    gKeyDataActive = load_cfstring_sym(ct, "kCTRegistrationDataActive");
    gKeyDataIndicator = load_cfstring_sym(ct, "kCTRegistrationDataIndicator");

    tb_hook_ct(ct, "_CTServerConnectionGetCarrierEntitlements",
               (void *)hook_GetCarrierEntitlements, (void **)&orig_GetCarrierEntitlements);
    tb_hook_ct(ct, "_CTServerConnectionGetDataServiceAvailability",
               (void *)hook_GetDataServiceAvailability, (void **)&orig_GetDataServiceAvailability);
    tb_hook_ct(ct, "_CTServerConnectionGetCellularDataIsEnabled",
               (void *)hook_GetCellularDataIsEnabled, (void **)&orig_GetCellularDataIsEnabled);
    tb_hook_ct(ct, "_CTServerConnectionIsDataAttached",
               (void *)hook_IsDataAttached, (void **)&orig_IsDataAttached);
    tb_hook_ct(ct, "_CTServerConnectionIsInHomeCountry",
               (void *)hook_IsInHomeCountry, (void **)&orig_IsInHomeCountry);
    tb_hook_ct(ct, "_CTServerConnectionCopyDataStatus",
               (void *)hook_CopyDataStatus, (void **)&orig_CopyDataStatus);
    tb_hook_ct(ct, "_CTServerConnectionGetPacketContextActiveByServiceType",
               (void *)hook_GetPacketContextActive, (void **)&orig_GetPacketContextActive);
    tb_hook_ct(ct, "_CTServerConnectionSetPacketProtocolActiveByServiceType",
               (void *)hook_SetPacketProtocolActive, (void **)&orig_SetPacketProtocolActive);
    tb_hook_ct(ct, "_CTServerConnectionCopyPacketContextInterfaceNameByServiceType",
               (void *)hook_CopyPacketContextIfName, (void **)&orig_CopyPacketContextIfName);
    tb_hook_ct(ct, "_CTServerConnectionTetheringAssertionCreate",
               (void *)hook_TetheringAssertionCreate, (void **)&orig_TetheringAssertionCreate);

    tb_log(@"misd hooks installed (enabled=%d)", gMisdEnabled);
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
            if (tb_preference(CFSTR("Enabled"), NO)) {
                tb_apply_attempt(YES, retriesLeft - 1);
            }
        });
    }
}

static void tb_refresh(void) {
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
    const char *prog = getprogname();
    if (prog && strcmp(prog, "misd") == 0) {
        tb_install_misd_hooks();
        return;
    }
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
