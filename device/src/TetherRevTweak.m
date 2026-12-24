// declared in compat
#import "tetherrev_compat.h"
//
//  TetherRevTweak.m
//  Preprocessed from TetherRevTweak.xm. MobileSubstrate's MSHookMessageEx is
//  used directly so this builds with a plain clang command line.
//

// compat
// compat
// compat

typedef void *NETRBClientRef;
typedef NETRBClientRef (*NETRBClientCreate_t)(CFAllocatorRef, dispatch_queue_t, void *);
typedef int (*NETRBClientGetGlobalServiceState_t)(NETRBClientRef, uint32_t *, void **);
typedef int (*NETRBClientSetGlobalServiceState_t)(NETRBClientRef, uint32_t);
typedef void (*NETRBClientDestroy_t)(NETRBClientRef);
typedef int (*WiFiManagerClientSetMISDiscoveryState_t)(void *, int, int);
typedef void (*MSHookMessageEx_t)(Class, SEL, IMP, IMP *);

static NETRBClientCreate_t pCreate;
static NETRBClientGetGlobalServiceState_t pGetState;
static NETRBClientSetGlobalServiceState_t pSetState;
static NETRBClientDestroy_t pDestroy;
static WiFiManagerClientSetMISDiscoveryState_t pSetDiscovery;
static MSHookMessageEx_t pMSHookMessageEx;

static int gApplied = -1;
static int gToken = -1;

static void tb_log(NSString *fmt, ...) {
    va_list ap;
    va_start(ap, fmt);
    NSString *msg = [[NSString alloc] initWithFormat:fmt arguments:ap];
    va_end(ap);
    NSLog(@"[TetherRev] %@", msg);
}

static BOOL tb_enabled(void) {
    CFPropertyListRef v = CFPreferencesCopyAppValue(CFSTR("Enabled"),
                          CFSTR("net.tetherrev.tetherrev"));
    BOOL on = NO;
    if (v) {
        if (CFGetTypeID(v) == CFBooleanGetTypeID()) on = CFBooleanGetValue(v);
        CFRelease(v);
    }
    return on;
}

static void tb_load(void) {
    if (pCreate) return;
    void *netrb = dlopen("/System/Library/PrivateFrameworks/Netrb.framework/Netrb", RTLD_LAZY);
    if (netrb) {
        pCreate = (NETRBClientCreate_t)dlsym(netrb, "_NETRBClientCreate");
        pGetState = (NETRBClientGetGlobalServiceState_t)dlsym(netrb, "_NETRBClientGetGlobalServiceState");
        pSetState = (NETRBClientSetGlobalServiceState_t)dlsym(netrb, "_NETRBClientSetGlobalServiceState");
        pDestroy = (NETRBClientDestroy_t)dlsym(netrb, "_NETRBClientDestroy");
    }
    void *wifi = dlopen("/System/Library/PrivateFrameworks/MobileWiFi.framework/MobileWiFi", RTLD_LAZY);
    if (wifi) {
        pSetDiscovery = (WiFiManagerClientSetMISDiscoveryState_t)dlsym(wifi, "_WiFiManagerClientSetMISDiscoveryState");
    }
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
    tb_apply(tb_enabled());
}

static void tb_sb_finish(UIApplication *self, SEL _cmd, NSDictionary *opts) {
    IMP orig = NULL;
    Class cls = objc_getClass("SpringBoard");
    Method m = class_getInstanceMethod(cls, _cmd);
    if (m) orig = method_getImplementation(m);
    if (orig) ((void (*)(id, SEL, id))orig)(self, _cmd, opts);
    tb_refresh();
    notify_register_dispatch("net.tetherrev.preferences", &gToken,
                             dispatch_get_main_queue(), ^(int token) {
        (void)token;
        tb_refresh();
    });
}

static void tb_prefs_finish(UIApplication *self, SEL _cmd, NSDictionary *opts) {
    IMP orig = NULL;
    Class cls = objc_getClass("Preferences");
    Method m = class_getInstanceMethod(cls, _cmd);
    if (m) orig = method_getImplementation(m);
    if (orig) ((void (*)(id, SEL, id))orig)(self, _cmd, opts);
    tb_refresh();
}

__attribute__((constructor))
static void tetherrev_init(void) {
    void *substrate = dlopen("/usr/lib/libsubstrate.dylib", RTLD_LAZY);
    if (substrate) {
        pMSHookMessageEx = (MSHookMessageEx_t)dlsym(substrate, "MSHookMessageEx");
    }
    if (!pMSHookMessageEx) {
        void *substitute = dlopen("/usr/lib/libsubstitute.dylib", RTLD_LAZY);
        if (substitute) pMSHookMessageEx = (MSHookMessageEx_t)dlsym(substitute, "MSHookMessageEx");
    }
    if (pMSHookMessageEx) {
        SEL sel = @selector(applicationDidFinishLaunching:);
        Class sb = objc_getClass("SpringBoard");
        if (sb) pMSHookMessageEx(sb, sel, (IMP)tb_sb_finish, NULL);
        Class prefs = objc_getClass("Preferences");
        if (prefs) pMSHookMessageEx(prefs, sel, (IMP)tb_prefs_finish, NULL);
    }
}
