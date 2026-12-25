#import <Foundation/Foundation.h>
#import <UIKit/UIKit.h>
#include <notify.h>
#import <Preferences/PSListController.h>
#import <Preferences/PSSpecifier.h>
#import <Preferences/PSListItemsController.h>

static NSString *const kDomain = @"net.tetherrev.tetherrev";
static NSString *const kNotify = @"net.tetherrev.preferences";

static id tb_get(NSString *key, id fallback) {
    CFPropertyListRef v = CFPreferencesCopyAppValue((__bridge CFStringRef)key,
                                                    (__bridge CFStringRef)kDomain);
    if (!v) return fallback;
    return (__bridge_transfer id)v;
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
    if (!_specifiers) {
        _specifiers = [self loadSpecifiersFromPlistName:@"Root" target:self];
    }
    return _specifiers;
}

- (id)getEnabled:(PSSpecifier *)spec { return @(tb_bool(@"Enabled", NO)); }
- (void)setEnabled:(id)v spec:(PSSpecifier *)spec {
    tb_set(@"Enabled", @([v boolValue]));
}

- (id)getShowBlueBar:(PSSpecifier *)spec { return @(tb_bool(@"ShowBlueBar", YES)); }
- (void)setShowBlueBar:(id)v spec:(PSSpecifier *)spec {
    tb_set(@"ShowBlueBar", @([v boolValue]));
}

- (id)getWAN:(PSSpecifier *)spec { return @(tb_bool(@"WAN", NO)); }
- (void)setWAN:(id)v spec:(PSSpecifier *)spec {
    tb_set(@"WAN", @([v boolValue]));
}

- (id)getProxy:(PSSpecifier *)spec { return @(tb_bool(@"Proxy", NO)); }
- (void)setProxy:(id)v spec:(PSSpecifier *)spec {
    tb_set(@"Proxy", @([v boolValue]));
}

- (id)getIface:(PSSpecifier *)spec {
    id v = tb_get(@"Interface", @"auto");
    return [v isKindOfClass:[NSString class]] ? v : @"auto";
}
- (void)setIface:(id)v spec:(PSSpecifier *)spec {
    tb_set(@"Interface", v);
}

@end
