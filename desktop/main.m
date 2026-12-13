// The UI, catalogue and speaker service are bundled. Only SoYes can request
// a native panel. Network shares are opened by Finder for system sign-in.
#ifdef SOYES_LLVM_CROSS
#import "cross.h"
#else
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#endif

static NSMenu *submenu(NSMenu *bar, NSString *name) {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name action:NULL keyEquivalent:@""];
    [bar addItem:item];
    item.submenu = [[NSMenu alloc] initWithTitle:name];
    return item.submenu;
}

@interface SoYes : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler>
@property (strong) NSApplication *app;
@property (strong) NSWindow *window;
@property (strong) WKWebView *web;
@property (strong) NSTask *service;
@property (strong) NSPipe *parent;
@property (strong) NSNumber *port;
@property (assign) BOOL closing;
@property (assign) BOOL movieTransition;
@property (copy) NSString *moviePending;
@end

@implementation SoYes

- (void)command:(NSMenuItem *)item {
    NSString *action = item.representedObject;
    // The action comes exclusively from the fixed menu below.
    NSString *script = [NSString stringWithFormat:
        @"window.dispatchEvent(new CustomEvent('soyes-control',{detail:'%@'}));", action];
    [self.web evaluateJavaScript:script completionHandler:nil];
}

- (void)add:(NSString *)title action:(NSString *)action key:(NSString *)key menu:(NSMenu *)menu {
    NSMenuItem *item = [menu addItemWithTitle:title action:@selector(command:) keyEquivalent:key];
    item.target = self;
    item.representedObject = action;
}

- (void)menus {
    NSMenu *bar = [NSMenu new];
    NSMenu *app = submenu(bar, @"SoYes");
    [app addItemWithTitle:@"About SoYes" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
    [app addItem:[NSMenuItem separatorItem]];
    [self add:@"Settings…" action:@"settings" key:@"," menu:app];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:@"Hide SoYes" action:@selector(hide:) keyEquivalent:@"h"];
    [app addItemWithTitle:@"Quit SoYes" action:@selector(terminate:) keyEquivalent:@"q"];

    NSMenu *edit = submenu(bar, @"Edit");
    [edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
    [edit addItem:[NSMenuItem separatorItem]];
    [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];

    NSMenu *play = submenu(bar, @"Playback");
    [self add:@"Play or Pause" action:@"toggle" key:@"p" menu:play];
    [self add:@"Previous" action:@"previous" key:@"[" menu:play];
    [self add:@"Next" action:@"next" key:@"]" menu:play];
    [self add:@"Stop" action:@"stop" key:@"" menu:play];
    [play addItem:[NSMenuItem separatorItem]];
    [self add:@"Rooms" action:@"rooms" key:@"g" menu:play];
    [self add:@"Queue" action:@"queue" key:@"j" menu:play];

    NSMenu *window = submenu(bar, @"Window");
    [window addItemWithTitle:@"Minimise" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
    [window addItemWithTitle:@"Close Window" action:@selector(performClose:) keyEquivalent:@"w"];
    self.app.windowsMenu = window;
    [self add:@"Keyboard Shortcuts" action:@"help" key:@"" menu:submenu(bar, @"Help")];
    self.app.mainMenu = bar;
}

- (void)fail:(NSString *)message {
    if (self.closing) return;
    self.closing = YES;
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"SoYes could not continue";
    alert.informativeText = message;
    [alert runModal];
    [self.app terminate:nil];
}

- (BOOL)local:(NSURL *)url {
    return [url.scheme isEqualToString:@"http"] && [url.host isEqualToString:@"127.0.0.1"]
        && [url.port isEqual:self.port] && [url.path isEqualToString:@"/"] && !url.user && !url.password;
}

- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [self menus];
    NSRect frame = [NSScreen mainScreen].visibleFrame;
    double width = frame.size.width * 0.94;
    double height = frame.size.height * 0.92;
    NSRect rect = {{0,0},{width,height}};
    self.window = [[NSWindow alloc] initWithContentRect:rect
        styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                   NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable)
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title = @"SoYes";
    self.window.delegate = self;
    self.window.releasedWhenClosed = NO;
    self.window.contentMinSize = (NSSize){780, 550};
    self.window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
    self.window.backgroundColor = [NSColor colorWithSRGBRed:0.035 green:0.047 blue:0.067 alpha:1.0];
    [self.window center];
    [self.window setFrameAutosaveName:@"SoYes Main Window"];
    [self.window makeKeyAndOrderFront:nil];
    [self.app activateIgnoringOtherApps:YES];

    NSTextField *status = [NSTextField labelWithString:@"Opening SoYes…"];
    status.frame = (NSRect){{26,26},{320,28}};
    [self.window.contentView addSubview:status];

    self.service = [NSTask new];
    self.service.executableURL = [[[NSBundle mainBundle] executableURL].URLByDeletingLastPathComponent
                                   URLByAppendingPathComponent:@"soyes-core"];
    self.service.arguments = @[@"-desktop"];
    self.parent = [NSPipe pipe];
    self.service.standardInput = self.parent;
    NSPipe *output = [NSPipe pipe];
    self.service.standardOutput = output;
    __weak SoYes *owner = self;
    self.service.terminationHandler = ^(NSTask *task) {
        [[NSOperationQueue mainQueue] addOperationWithBlock:^{
            [owner fail:@"The local controller stopped. Close other SoYes windows, check that your profile is writable and reopen SoYes."];
        }];
    };
    NSError *error = nil;
    if (![self.service launchAndReturnError:&error]) {
        [self fail:error.localizedDescription];
        return;
    }

    // Never block the UI while loading a large saved index.
    [NSThread detachNewThreadWithBlock:^{
        @autoreleasepool {
            NSData *data = [[output fileHandleForReading] availableData];
            NSString *link = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
            NSURL *url = [NSURL URLWithString:[link stringByTrimmingCharactersInSet:
                                              [NSCharacterSet whitespaceAndNewlineCharacterSet]] ?: @""];
            [[NSOperationQueue mainQueue] addOperationWithBlock:^{
                if (self.closing) return;
                self.port = url.port;
                if (![self local:url] || ![url.query hasPrefix:@"session="] || url.query.length != 72) {
                    [self fail:@"Could not start the local controller. Check for another copy of SoYes and reopen the app."];
                    return;
                }
                [self open:url];
            }];
        }
    }];
}

- (void)open:(NSURL *)url {
    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
    config.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeNone;
    [config.userContentController addScriptMessageHandler:self name:@"soyes"];
    self.web = [[WKWebView alloc] initWithFrame:self.window.contentView.bounds configuration:config];
    self.web.navigationDelegate = self;
    self.web.UIDelegate = self;
    self.web.allowsMagnification = YES;
    self.web.underPageBackgroundColor = self.window.backgroundColor;
    self.window.contentView = self.web;
    [self.window makeFirstResponder:self.web];
    [self.web loadRequest:[NSURLRequest requestWithURL:url]];
}

- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action
 decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
    handler(action.targetFrame.isMainFrame && [self local:action.request.URL]
        ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)nav withError:(NSError *)error {
    if (error.code != -999) [self fail:@"The private window could not connect to SoYes. Please reopen the app."];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web {
    [self fail:@"The player window closed unexpectedly. Reopen SoYes to continue."];
}

- (void)webView:(WKWebView *)web runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters
 initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *))handler {
    if (!frame.isMainFrame || ![self local:web.URL]) { handler(nil); return; }
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.title = @"Choose a local file";
    panel.canChooseDirectories = NO;
    panel.canChooseFiles = YES;
    panel.allowsMultipleSelection = NO;
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        handler(result == NSModalResponseOK ? panel.URLs : nil);
    }];
}

- (void)reply:(NSNumber *)key value:(id)value error:(NSString *)error {
    NSDictionary *result = @{@"id":key, @"data":value ?: [NSNull null], @"error":error ?: [NSNull null]};
    NSData *data = [NSJSONSerialization dataWithJSONObject:result options:0 error:NULL];
    NSString *json = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    if (!json || self.closing) return;
    NSString *script = [NSString stringWithFormat:
        @"window.dispatchEvent(new CustomEvent('soyes-result',{detail:%@}));", json];
    [self.web evaluateJavaScript:script completionHandler:nil];
}

- (BOOL)movieFull {
    return (self.window.styleMask & NSWindowStyleMaskFullScreen) != 0;
}

- (void)movieMode:(NSString *)mode {
    if (self.movieTransition) {
        self.moviePending = mode;
    } else if ([mode isEqualToString:@"enter"] != [self movieFull]) {
        self.movieTransition = YES;
        [self.window toggleFullScreen:nil];
    }
}

- (void)movieChanged {
    self.movieTransition = NO;
    if (self.web && !self.closing && [self local:self.web.URL]) {
        NSString *script = [self movieFull]
            ? @"window.dispatchEvent(new CustomEvent('soyes-fullscreen',{detail:true}))"
            : @"window.dispatchEvent(new CustomEvent('soyes-fullscreen',{detail:false}))";
        [self.web evaluateJavaScript:script completionHandler:nil];
    }
    NSString *mode = self.moviePending;
    self.moviePending = nil;
    if (mode) [self movieMode:mode];
}

- (void)windowDidEnterFullScreen:(NSNotification *)note { [self movieChanged]; }
- (void)windowDidExitFullScreen:(NSNotification *)note { [self movieChanged]; }
- (void)windowDidFailToEnterFullScreen:(NSWindow *)window { [self movieChanged]; }
- (void)windowDidFailToExitFullScreen:(NSWindow *)window { [self movieChanged]; }

- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
    if (!message.frameInfo.isMainFrame || ![self local:self.web.URL]) return;
    if (![message.body isKindOfClass:[NSDictionary class]]) return;
    NSDictionary *request = message.body;
    NSNumber *key = request[@"id"];
    NSString *op = request[@"op"];
    if (![key isKindOfClass:[NSNumber class]] || ![op isKindOfClass:[NSString class]]) return;
    if ([op isEqualToString:@"movieScreen"] && [request[@"mode"] isKindOfClass:[NSString class]]) {
        NSString *mode = request[@"mode"];
        if ([mode isEqualToString:@"enter"] || [mode isEqualToString:@"leave"]) [self movieMode:mode];
        [self reply:key value:[mode isEqualToString:@"query"] ? ([self movieFull] ? @"enter" : @"leave") : mode error:nil];
        return;
    }
    if ([op isEqualToString:@"folder"]) {
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        panel.title = @"Choose a library folder";
        panel.canChooseDirectories = YES;
        panel.canChooseFiles = NO;
        panel.allowsMultipleSelection = NO;
        [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
            NSString *path = result == NSModalResponseOK ? panel.URL.path : nil;
            [self reply:key value:path ? @{@"path":path} : nil error:nil];
        }];
        return;
    }
    if ([op isEqualToString:@"opml"] && [request[@"xml"] isKindOfClass:[NSString class]]) {
        NSSavePanel *panel = [NSSavePanel savePanel];
        panel.title = @"Export subscriptions";
        panel.nameFieldStringValue = @"SoYes-subscriptions.opml";
        [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
            if (result != NSModalResponseOK) { [self reply:key value:nil error:nil]; return; }
            NSError *err = nil;
            BOOL saved = [request[@"xml"] writeToURL:panel.URL atomically:YES encoding:NSUTF8StringEncoding error:&err];
            [self reply:key value:saved ? @"saved" : nil error:err.localizedDescription];
        }];
        return;
    }
    if ([op isEqualToString:@"mount"] && [request[@"url"] isKindOfClass:[NSString class]]) {
        NSURL *url = [NSURL URLWithString:request[@"url"]];
        if ([url.scheme isEqualToString:@"smb"] && url.host.length && !url.user && !url.password &&
            !url.port && !url.query && !url.fragment && url.path.length > 1 &&
            [[NSWorkspace sharedWorkspace] openURL:url]) {
            [self reply:key value:@"opened" error:nil];
        } else {
            [self reply:key value:nil error:@"Open this share in Finder, then select it under Locations."];
        }
        return;
    }
    [self reply:key value:nil error:@"Unknown desktop action."];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender { return YES; }

- (void)applicationWillTerminate:(NSNotification *)note {
    self.closing = YES;
    [self.parent.fileHandleForWriting closeFile];
}

@end

int main(void) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        SoYes * __attribute__((objc_precise_lifetime)) delegate = [SoYes new];
        delegate.app = app;
        app.delegate = delegate;
        [app run];
    }
    return 0;
}
