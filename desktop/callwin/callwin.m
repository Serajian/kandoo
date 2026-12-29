#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

#include "callwin.h"

// The menu of Kandoo acts on the windows of Wails, and this is none of them.
@interface KandooCallWindow : NSWindow
@property(nonatomic) BOOL over; // the page is gone
@end
@implementation KandooCallWindow
// At the end of a full screen WebKit shows the window again, even one that was closed meanwhile.
- (void)makeKeyAndOrderFront:(id)sender {
	if (!self.over) [super makeKeyAndOrderFront:sender];
}
- (BOOL)performKeyEquivalent:(NSEvent *)e {
	NSEventModifierFlags keys = e.modifierFlags & (NSEventModifierFlagCommand | NSEventModifierFlagShift | NSEventModifierFlagOption | NSEventModifierFlagControl);
	if (keys == NSEventModifierFlagCommand && e.keyCode == 13) { // W, on every keyboard
		[self performClose:nil];
		return YES;
	}
	if (keys == NSEventModifierFlagCommand && e.keyCode == 46) { // M
		[self performMiniaturize:nil];
		return YES;
	}
	return [super performKeyEquivalent:e];
}
@end

@interface KandooCall : NSObject <NSWindowDelegate, WKUIDelegate>
@property(nonatomic, strong) KandooCallWindow *window;
@property(nonatomic, strong) WKWebView *page;
@end

static KandooCall *theCall; // there is one call at a time

@implementation KandooCall
- (instancetype)initWith:(WKWebViewConfiguration *)config {
	if (!(self = [super init])) return nil;
	NSRect at = NSMakeRect(0, 0, 960, 640);
	NSColor *dark = [NSColor colorWithSRGBRed:0x2C / 255.0 green:0x2C / 255.0 blue:0x2C / 255.0 alpha:1];
	self.page = [[WKWebView alloc] initWithFrame:at configuration:config];
	self.page.UIDelegate = self;
	[self.page setValue:@NO forKey:@"drawsBackground"]; // it would be white until the page is there
	self.window = [[KandooCallWindow alloc] initWithContentRect:at
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
		backing:NSBackingStoreBuffered defer:NO];
	self.window.releasedWhenClosed = NO;
	self.window.delegate = self;
	self.window.contentView = self.page;
	self.window.contentMinSize = NSMakeSize(560, 400);
	self.window.backgroundColor = dark;
	self.window.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	self.window.collectionBehavior = NSWindowCollectionBehaviorFullScreenPrimary;
	self.window.title = @"Kandoo";
	[self.page addObserver:self forKeyPath:@"title" options:0 context:NULL];
	[self.page addObserver:self forKeyPath:@"fullscreenState" options:0 context:NULL];
	if (![self.window setFrameUsingName:@"call"]) [self.window center];
	self.window.frameAutosaveName = @"call"; // where the user left it
	[self.window makeKeyAndOrderFront:nil];
	return self;
}
- (void)observeValueForKeyPath:(NSString *)path ofObject:(id)object change:(NSDictionary *)change context:(void *)context {
	if (self.window.over) [self end];
	else if (self.page.title.length) self.window.title = self.page.title;
}
// The page takes the call back first and then closes the window. One without a call in it just closes.
- (BOOL)windowShouldClose:(NSWindow *)window {
	[self.page evaluateJavaScript:@"dispatchEvent(new Event('leave', {cancelable:true})) && close()" completionHandler:nil];
	return NO;
}
// It is the page of Kandoo, which may use both in its own window too. The Mac still asks the user.
- (void)webView:(WKWebView *)page requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)origin initiatedByFrame:(WKFrameInfo *)frame type:(WKMediaCaptureType)type decisionHandler:(void (^)(WKPermissionDecision))decide {
	decide(WKPermissionDecisionGrant);
}
- (void)webViewDidClose:(WKWebView *)page {
	self.window.over = YES;
	[self end];
}
// The way back from a full screen takes a moment, and needs the window.
- (void)end {
	if (self.page.fullscreenState != WKFullscreenStateNotInFullscreen) return;
	[self.page removeObserver:self forKeyPath:@"title"];
	[self.page removeObserver:self forKeyPath:@"fullscreenState"];
	self.page.UIDelegate = nil;
	self.window.delegate = nil;
	[self.window close];
	self.window.contentView = nil;
	if (theCall == self) theCall = nil;
}
@end

static WKWebView *pageIn(NSView *view) {
	if ([view isKindOfClass:WKWebView.class]) return (WKWebView *)view;
	for (NSView *v in view.subviews) {
		WKWebView *page = pageIn(v);
		if (page) return page;
	}
	return nil;
}

bool callwin_allow(void *window) {
	WKWebView *page = pageIn(((__bridge NSWindow *)window).contentView);
	id<WKUIDelegate> host = page.UIDelegate;
	if (!host) return false;
	__weak WKWebView *kandoo = page;
	IMP make = imp_implementationWithBlock(^WKWebView *(id self, WKWebView *from, WKWebViewConfiguration *config, WKNavigationAction *action, WKWindowFeatures *features) {
		NSString *url = action.request.URL.absoluteString;
		if (from != kandoo || theCall || (url.length && ![url isEqualToString:@"about:blank"])) return nil; // nothing from outside
		theCall = [[KandooCall alloc] initWith:config];
		return theCall.page;
	});
	if (!class_addMethod([host class], @selector(webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:), make, "@@:@@@@")) return false;
	page.UIDelegate = nil; // WebKit asks only here what a delegate can do
	page.UIDelegate = host;
	return true;
}
