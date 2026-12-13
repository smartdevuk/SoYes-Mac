// Minimal 64-bit ABI declarations for the LLVM cross-build only.
// Normal Mac builds include the framework headers instead. No SDK or
// system libraries are copied into this project or the app bundle.
#if !defined(__LP64__) || !defined(__APPLE__)
#error Only the 64-bit Apple Objective-C ABI is supported.
#endif
typedef unsigned long NSUInteger;
typedef long NSInteger;
#if defined(__arm64__)
typedef _Bool BOOL;
#else
typedef signed char BOOL;
#endif
typedef struct {double x,y;} NSPoint;
typedef struct {double width,height;} NSSize;
typedef struct {NSPoint origin; NSSize size;} NSRect;
typedef NSInteger NSModalResponse;
typedef NSInteger WKNavigationActionPolicy;
#define YES ((BOOL)1)
#define NO ((BOOL)0)
#define nil ((id)0)
#define NULL ((void*)0)
enum { NSApplicationActivationPolicyRegular = 0, NSBackingStoreBuffered = 2,
       NSWindowStyleMaskTitled = 1, NSWindowStyleMaskClosable = 2,
       NSWindowStyleMaskMiniaturizable = 4, NSWindowStyleMaskResizable = 8,
       NSWindowStyleMaskFullScreen = 1 << 14,
       NSUTF8StringEncoding = 4, NSModalResponseOK = 1,
       WKNavigationActionPolicyCancel = 0, WKNavigationActionPolicyAllow = 1,
       WKAudiovisualMediaTypeNone = 0 };
@class NSString, NSURL, NSData, NSError, NSCharacterSet, NSNotification, WKNavigation, WKOpenPanelParameters;
@protocol NSApplicationDelegate @end
@protocol NSWindowDelegate @end
@protocol WKUIDelegate @end
@protocol WKNavigationDelegate @end
@protocol WKScriptMessageHandler @end
__attribute__((objc_root_class))
@interface NSObject
+ (instancetype)alloc;
+ (instancetype)new;
+ (Class)class;
- (BOOL)isEqual:(id)obj;
- (BOOL)isKindOfClass:(Class)cls;
@end
@interface NSNumber : NSObject @end
@interface NSArray<__covariant T> : NSObject
+ (instancetype)arrayWithObjects:(const id[])objects count:(NSUInteger)count;
@end
@interface NSDictionary : NSObject
+ (instancetype)dictionaryWithObjects:(const id[])obj forKeys:(const id[])keys count:(NSUInteger)count;
- (id)objectForKeyedSubscript:(id)key;
@end
@interface NSString : NSObject
+ (instancetype)stringWithFormat:(NSString *)fmt,...;
- (instancetype)initWithData:(NSData *)data encoding:(NSUInteger)enc;
- (NSString *)stringByTrimmingCharactersInSet:(NSCharacterSet *)chars;
- (BOOL)isEqualToString:(NSString *)other;
- (BOOL)hasPrefix:(NSString *)prefix;
- (NSUInteger)length;
- (BOOL)writeToURL:(NSURL *)url atomically:(BOOL)flag encoding:(NSUInteger)enc error:(NSError **)error;
@end
@interface NSCharacterSet : NSObject
+ (instancetype)whitespaceAndNewlineCharacterSet;
@end
@interface NSNull : NSObject
+ (instancetype)null;
@end
@interface NSJSONSerialization : NSObject
+ (NSData *)dataWithJSONObject:(id)obj options:(NSUInteger)opt error:(NSError **)err;
@end
@interface NSError : NSObject
- (NSInteger)code;
- (NSString *)localizedDescription;
@end
@interface NSURL : NSObject
+ (instancetype)URLWithString:(NSString *)string;
- (NSURL *)URLByDeletingLastPathComponent;
- (NSURL *)URLByAppendingPathComponent:(NSString *)path;
- (NSString *)scheme;
- (NSString *)host;
- (NSString *)path;
- (NSString *)user;
- (NSString *)password;
- (NSString *)query;
- (NSString *)fragment;
- (NSNumber *)port;
@end
@interface NSURLRequest : NSObject
+ (instancetype)requestWithURL:(NSURL *)url;
- (NSURL *)URL;
@end
@interface NSBundle : NSObject
+ (instancetype)mainBundle;
- (NSURL *)executableURL;
@end
@interface NSFileHandle : NSObject
- (void)closeFile;
- (NSData *)availableData;
@end
@interface NSPipe : NSObject
+ (instancetype)pipe;
- (NSFileHandle *)fileHandleForReading;
- (NSFileHandle *)fileHandleForWriting;
@end
@interface NSTask : NSObject
@property (copy) NSURL *executableURL;
@property (copy) NSArray *arguments;
@property (strong) id standardInput;
@property (strong) id standardOutput;
@property (copy) void (^terminationHandler)(NSTask *);
- (BOOL)launchAndReturnError:(NSError **)err;
@end
@interface NSThread : NSObject
+ (void)detachNewThreadWithBlock:(void(^)(void))body;
@end
@interface NSOperationQueue : NSObject
+ (instancetype)mainQueue;
- (void)addOperationWithBlock:(void(^)(void))body;
@end
@class NSMenuItem;
@interface NSMenu : NSObject
- (instancetype)initWithTitle:(NSString *)name;
- (void)addItem:(NSMenuItem *)item;
- (NSMenuItem *)addItemWithTitle:(NSString *)name action:(SEL)selector keyEquivalent:(NSString *)key;
@end
@interface NSMenuItem : NSObject
+ (instancetype)separatorItem;
- (instancetype)initWithTitle:(NSString *)name action:(SEL)selector keyEquivalent:(NSString *)key;
@property (strong) NSMenu *submenu;
@property (strong) id target;
@property (strong) id representedObject;
@end
@interface NSApplication : NSObject
+ (instancetype)sharedApplication;
@property (strong) NSMenu *mainMenu;
@property (strong) NSMenu *windowsMenu;
@property (strong) id delegate;
- (BOOL)setActivationPolicy:(NSInteger)policy;
- (void)activateIgnoringOtherApps:(BOOL)flag;
- (void)run;
- (void)terminate:(id)sender;
@end
@interface NSWorkspace : NSObject
+ (instancetype)sharedWorkspace;
- (BOOL)openURL:(NSURL *)url;
@end
@interface NSAlert : NSObject
@property (copy) NSString *messageText;
@property (copy) NSString *informativeText;
- (NSModalResponse)runModal;
@end
@interface NSScreen : NSObject
+ (instancetype)mainScreen;
- (NSRect)visibleFrame;
@end
@interface NSColor : NSObject
+ (instancetype)colorWithSRGBRed:(double)red green:(double)green blue:(double)blue alpha:(double)alpha;
@end
extern NSString *const NSAppearanceNameDarkAqua;
@interface NSAppearance : NSObject
+ (instancetype)appearanceNamed:(NSString *)name;
@end
@interface NSView : NSObject
@property NSRect frame;
- (NSRect)bounds;
- (void)addSubview:(NSView *)view;
@end
@interface NSTextField : NSView
+ (instancetype)labelWithString:(NSString *)value;
@end
@interface NSWindow : NSObject
@property (assign) id<NSWindowDelegate> delegate;
@property (readonly) NSUInteger styleMask;
- (void)toggleFullScreen:(id)sender;
- (instancetype)initWithContentRect:(NSRect)frame styleMask:(NSUInteger)style backing:(NSUInteger)type defer:(BOOL)flag;
@property (copy) NSString *title;
@property BOOL releasedWhenClosed;
@property NSSize contentMinSize;
@property (strong) NSColor *backgroundColor;
@property (strong) NSAppearance *appearance;
@property (strong) NSView *contentView;
- (void)center;
- (BOOL)setFrameAutosaveName:(NSString *)name;
- (void)makeKeyAndOrderFront:(id)sender;
- (BOOL)makeFirstResponder:(id)view;
@end
@interface NSSavePanel : NSWindow
+ (instancetype)savePanel;
- (NSURL *)URL;
@property (copy) NSString *nameFieldStringValue;
- (void)beginSheetModalForWindow:(NSWindow *)parent completionHandler:(void(^)(NSModalResponse))handler;
@end
@interface NSOpenPanel : NSSavePanel
+ (instancetype)openPanel;
@property BOOL canChooseDirectories;
@property BOOL canChooseFiles;
@property BOOL allowsMultipleSelection;
- (NSArray<NSURL *> *)URLs;
@end
@interface WKWebsiteDataStore : NSObject
+ (instancetype)nonPersistentDataStore;
@end
@interface WKUserContentController : NSObject
- (void)addScriptMessageHandler:(id)handler name:(NSString *)name;
@end
@interface WKWebViewConfiguration : NSObject
@property (strong) WKWebsiteDataStore *websiteDataStore;
@property NSUInteger mediaTypesRequiringUserActionForPlayback;
- (WKUserContentController *)userContentController;
@end
@interface WKWebView : NSView
- (instancetype)initWithFrame:(NSRect)frame configuration:(WKWebViewConfiguration *)config;
@property (strong) id navigationDelegate;
@property (strong) id UIDelegate;
@property BOOL allowsMagnification;
@property (strong) NSColor *underPageBackgroundColor;
- (NSURL *)URL;
- (WKNavigation *)loadRequest:(NSURLRequest *)request;
- (void)evaluateJavaScript:(NSString *)string completionHandler:(void(^)(id,NSError *))block;
@end
@interface WKFrameInfo : NSObject
- (BOOL)isMainFrame;
@end
@interface WKNavigationAction : NSObject
- (WKFrameInfo *)targetFrame;
- (NSURLRequest *)request;
@end
@interface WKScriptMessage : NSObject
- (WKFrameInfo *)frameInfo;
- (id)body;
@end
