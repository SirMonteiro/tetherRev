#import "tetherrev_compat.h"
// compat
// compat

/*
 * TetherRevUI.dylib
 *
 * Injected only into Preferences. It provides a real TetherRev controller so
 * the Settings pane is visible and interactive on iOS 7-9, where a bare
 * PreferenceLoader plist cannot be edited without a backing controller bundle.
 *
 * The controller writes the same domain as tetherrevd:
 *   net.tetherrev.tetherrev
 * and posts net.tetherrev.preferences so the daemon reacts immediately.
 */

static NSString *const kDomain = @"net.tetherrev.tetherrev";
static NSString *const kNotify = @"net.tetherrev.preferences";

static id tb_get(NSString *key, id fallback) {
    CFPropertyListRef v = CFPreferencesCopyAppValue((__bridge CFStringRef)key,
                                                    (__bridge CFStringRef)kDomain);
    if (!v) return fallback;
    id obj = (__bridge_transfer id)v;
    return obj;
}

static BOOL tb_bool(NSString *key, BOOL fallback) {
    id v = tb_get(key, nil);
    if ([v isKindOfClass:[NSNumber class]]) return [v boolValue];
    return fallback;
}

static void tb_set(NSString *key, id value) {
    CFPreferencesSetAppValue((__bridge CFStringRef)key,
                             (__bridge CFPropertyListRef)value,
                             (__bridge CFStringRef)kDomain);
    CFPreferencesAppSynchronize((__bridge CFStringRef)kDomain);
    notify_post(kNotify.UTF8String);
}

@interface TetherRevController : PSListController
@end

@implementation TetherRevController

- (id)specifiers {
    NSMutableArray *specs = [NSMutableArray array];

    PSSpecifier *group = [PSSpecifier groupSpecifierWithName:@"Reverse Tethering"];
    [specs addObject:group];

    PSSpecifier *enabled = [PSSpecifier preferenceSpecifierNamed:@"Enable TetherRev"
                                                          target:self
                                                             set:@selector(setEnabled:spec:)
                                                             get:@selector(getEnabled:)
                                                          detail:nil
                                                            cell:PSSwitchCellType
                                                            edit:nil];
    [specs addObject:enabled];

    PSSpecifier *wan = [PSSpecifier preferenceSpecifierNamed:@"Reverse WAN (internet via PC)"
                                                      target:self
                                                         set:@selector(setWAN:spec:)
                                                         get:@selector(getWAN:)
                                                      detail:nil
                                                        cell:PSSwitchCellType
                                                        edit:nil];
    [specs addObject:wan];

    PSSpecifier *iface = [PSSpecifier preferenceSpecifierNamed:@"USB interface"
                                                        target:self
                                                           set:@selector(setIface:spec:)
                                                           get:@selector(getIface:)
                                                        detail:[PSListItemsController class]
                                                          cell:PSLinkListCell
                                                          edit:nil];
    [iface setValues:@[@"auto", @"en0", @"en1", @"en2", @"en3", @"en4", @"en5"]
             titles:@[@"Auto", @"en0", @"en1", @"en2", @"en3", @"en4", @"en5"]];
    [specs addObject:iface];

    [specs addObject:[PSSpecifier groupSpecifierWithName:@"Optional host features"]];
    PSSpecifier *proxy = [PSSpecifier preferenceSpecifierNamed:@"Use host proxy"
                                                        target:self
                                                           set:@selector(setProxy:spec:)
                                                           get:@selector(getProxy:)
                                                        detail:nil
                                                          cell:PSSwitchCellType
                                                          edit:nil];
    [specs addObject:proxy];

    [specs addObject:[PSSpecifier groupSpecifierWithName:@"Host 10.43.0.1/24  Device 10.43.0.2/24"]];
    return specs;
}

- (id)getEnabled:(PSSpecifier *)spec { return @(tb_bool(@"Enabled", NO)); }
- (void)setEnabled:(id)v spec:(PSSpecifier *)spec { tb_set(@"Enabled", @([v boolValue])); }

- (id)getWAN:(PSSpecifier *)spec { return @(tb_bool(@"WAN", YES)); }
- (void)setWAN:(id)v spec:(PSSpecifier *)spec { tb_set(@"WAN", @([v boolValue])); }

- (id)getProxy:(PSSpecifier *)spec { return @(tb_bool(@"Proxy", NO)); }
- (void)setProxy:(id)v spec:(PSSpecifier *)spec { tb_set(@"Proxy", @([v boolValue])); }

- (id)getIface:(PSSpecifier *)spec {
    id v = tb_get(@"Interface", @"auto");
    return [v isKindOfClass:[NSString class]] ? v : @"auto";
}
- (void)setIface:(id)v spec:(PSSpecifier *)spec { tb_set(@"Interface", v); }

@end

// The real TetherMe uses PreferenceLoader to instantiate TetherMeListController.
// For TetherRev we register the class so the plist detail = TetherRevController.
__attribute__((constructor))
static void tetherrev_ui_init(void) {
    // Nothing to do; ObjC runtime discovers the class.
}
