// Minimal iOS-compatible declarations for TetherRevUI.dylib / TetherRev.dylib.
// No SDK or host libc headers are included; only compiler-provided headers.

#ifndef TETHERREV_COMPAT_H
#define TETHERREV_COMPAT_H

#include <stdarg.h>
#include <stdint.h>
#include <stddef.h>

#define nil ((id)0)
#define RTLD_LAZY 1

extern void *dlopen(const char *path, int mode);
extern void *dlsym(void *handle, const char *symbol);
extern size_t strlen(const char *s);
extern int strcmp(const char *a, const char *b);
extern void *memset(void *p, int c, size_t n);
extern void *memcpy(void *d, const void *s, size_t n);
extern unsigned int sleep(unsigned int seconds);

typedef signed char BOOL;
#define YES ((BOOL)1)
#define NO  ((BOOL)0)
typedef unsigned long NSUInteger;
typedef long NSInteger;
typedef struct objc_object *id;
typedef struct objc_method *Method;
typedef const void *CFTypeRef;
typedef const void *CFPropertyListRef;
typedef const void *CFStringRef;
typedef const void *CFAllocatorRef;
typedef const void *CFBooleanRef;
typedef void *dispatch_queue_t;

extern const CFAllocatorRef kCFAllocatorDefault;
extern CFPropertyListRef CFPreferencesCopyAppValue(CFStringRef key, CFStringRef app);
extern void CFPreferencesSetAppValue(CFStringRef key, CFPropertyListRef value, CFStringRef app);
extern BOOL CFPreferencesAppSynchronize(CFStringRef app);
extern unsigned long CFGetTypeID(CFTypeRef cf);
extern unsigned long CFBooleanGetTypeID(void);
extern BOOL CFBooleanGetValue(CFBooleanRef b);
extern void CFRelease(CFTypeRef cf);
extern CFStringRef __CFStringMakeConstantString(const char *s);
#define CFSTR(s) ((CFStringRef)__CFStringMakeConstantString(s))

typedef void (*IMP)(id, SEL, ...);
typedef struct objc_class *Class;
extern id objc_getClass(const char *name);
extern id objc_msgSend(id self, SEL op, ...);
extern SEL sel_registerName(const char *name);
extern Class class_getSuperclass(Class cls);
extern Method class_getInstanceMethod(Class cls, SEL name);
extern IMP method_getImplementation(Method m);
extern void class_addMethod(Class cls, SEL name, IMP imp, const char *types);
extern void NSLog(id format, ...);

extern dispatch_queue_t dispatch_queue_create(const char *label, void *attr);
extern dispatch_queue_t dispatch_get_main_queue(void);
extern uint32_t notify_register_dispatch(const char *name, int *token,
                                         dispatch_queue_t queue, void (^handler)(int));
extern uint32_t notify_post(const char *name);

@interface NSObject
+ (id)alloc;
+ (Class)class;
- (Class)class;
- (id)init;
- (id)autorelease;
- (id)retain;
- (void)release;
- (BOOL)isKindOfClass:(Class)c;
@end

@interface NSString : NSObject
+ (id)stringWithUTF8String:(const char *)s;
- (id)initWithFormat:(id)fmt arguments:(va_list)ap;
- (const char *)UTF8String;
@end

@interface NSNumber : NSObject
+ (id)numberWithBool:(BOOL)b;
- (BOOL)boolValue;
@end

@interface NSArray : NSObject
+ (id)arrayWithObjects:(const id *)objects count:(NSUInteger)count;
@end

@interface NSMutableArray : NSArray
+ (id)array;
- (void)addObject:(id)o;
@end

@interface NSDictionary : NSObject
@end

@interface PSListController : NSObject
- (id)specifiers;
@end

@interface PSSpecifier : NSObject
+ (id)groupSpecifierWithName:(id)name;
+ (id)preferenceSpecifierNamed:(id)name target:(id)t set:(SEL)set get:(SEL)get
                        detail:(Class)d cell:(int)cell edit:(id)e;
- (void)setValues:(id)v titles:(id)t;
@end

@interface PSListItemsController : NSObject
@end

@interface UIApplication : NSObject
@end

enum {
    PSSwitchCellType = 6,
    PSLinkListCell = 2,
    PSGroupCell = 0,
    PSTitleValueCell = 8,
};

#endif
