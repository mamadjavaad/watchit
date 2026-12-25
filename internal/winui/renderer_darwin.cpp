//go:build darwin

#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#import <CoreText/CoreText.h>
#import <ImageIO/ImageIO.h>
#import <QuartzCore/QuartzCore.h>

#include <math.h>
#include <stdlib.h>
#include <string.h>
#include <unordered_map>
#include <vector>

#include "renderer.h"

struct CachedImage {
    CGImageRef img;
    size_t     w;
    size_t     h;
    uint64_t   lastUsed;
};

static NSWindow*               g_window       = nil;
static NSView*                 g_view         = nil;
static id                      g_delegate     = nil;
static NSTimer*                g_animTimer    = nil;
static CGContextRef            g_ctx          = NULL;
static CGColorSpaceRef         g_colorSpace   = NULL;

static int                     g_clientW      = 1280;
static int                     g_clientH      = 780;
static float                   g_dpiScale     = 1.0f;
static bool                    g_fullscreen   = false;
static bool                    g_handCursor   = false;
static bool                    g_cursorHidden = false;
static bool                    g_nsCursorHidden = false;

static void ApplyCursorHiddenOnMainThread(bool want) {
    if (want == g_nsCursorHidden) return;
    g_nsCursorHidden = want;
    if (want) {
        [NSCursor hide];
    } else {
        [NSCursor unhide];
    }
}
static bool                    g_animActive   = false;
static bool                    g_closedOnce   = false;

static std::unordered_map<uint64_t, CachedImage> g_images;
static uint64_t                g_useTick      = 1;

static std::vector<uint8_t>    g_videoData;
static CGImageRef              g_videoImg     = NULL;
static int                     g_videoW       = 0;
static int                     g_videoH       = 0;

static void ReleaseVideoImage() {
    if (g_videoImg) {
        CGImageRelease(g_videoImg);
        g_videoImg = NULL;
    }
    g_videoW = 0;
    g_videoH = 0;
}

static void DiscardAllResources() {
    for (auto& kv : g_images) {
        if (kv.second.img) CGImageRelease(kv.second.img);
    }
    g_images.clear();
    ReleaseVideoImage();
    g_videoData.clear();
}

static NSString* Utf8ToNSString(const char* s) {
    if (!s || !*s) return @"";
    NSString* ns = [NSString stringWithUTF8String:s];
    return ns ? ns : @"";
}

static bool HasRTLCharsNS(NSString* s) {
    if (!s) return false;
    NSUInteger n = [s length];
    for (NSUInteger i = 0; i < n; i++) {
        unichar c = [s characterAtIndex:i];
        if ((c >= 0x0590 && c <= 0x08FF) || (c >= 0xFB50 && c <= 0xFDFF) || (c >= 0xFE70 && c <= 0xFEFF)) {
            return true;
        }
    }
    return false;
}

static CGFloat MapFontWeight(int weight) {
    if (weight >= 700) return NSFontWeightBold;
    if (weight >= 600) return NSFontWeightSemibold;
    if (weight >= 500) return NSFontWeightMedium;
    return NSFontWeightRegular;
}

static CTFontRef CreateWatchItFont(NSString* familyName, float fontSize, int weight, NSString* fallbackFamily) {
    CGFloat wVal = MapFontWeight(weight);
    NSDictionary* traits = @{(__bridge NSString*)kCTFontWeightTrait : @(wVal)};
    NSDictionary* attrs = @{
        (__bridge NSString*)kCTFontFamilyNameAttribute : familyName,
        (__bridge NSString*)kCTFontSizeAttribute : @(fontSize),
        (__bridge NSString*)kCTFontTraitsAttribute : traits,
    };
    CTFontDescriptorRef desc = CTFontDescriptorCreateWithAttributes((__bridge CFDictionaryRef)attrs);
    CTFontRef font = CTFontCreateWithFontDescriptor(desc, fontSize, NULL);
    CFRelease(desc);

    if (font) {
        NSString* actual = (__bridge_transfer NSString*)CTFontCopyFamilyName(font);
        if (actual && [actual caseInsensitiveCompare:familyName] == NSOrderedSame) {
            return font;
        }
        CFRelease(font);
    }
    if (fallbackFamily && [fallbackFamily length] > 0) {
        return CTFontCreateWithName((__bridge CFStringRef)fallbackFamily, fontSize, NULL);
    }
    return CTFontCreateUIFontForLanguage(kCTFontUIFontSystem, fontSize, NULL);
}

static CTFontRef CreateUIFont(float fontSize, int weight, bool isRTL) {
    if (isRTL) {
        return CreateWatchItFont(@"Vazirmatn", fontSize, weight, @"Geeza Pro");
    }
    CTFontDescriptorRef sysDesc = (__bridge CTFontDescriptorRef)[NSFont systemFontOfSize:fontSize weight:MapFontWeight(weight)].fontDescriptor;
    if (sysDesc) {
        return CTFontCreateWithFontDescriptor(sysDesc, fontSize, NULL);
    }
    return CreateWatchItFont(@"Vazirmatn", fontSize, weight, @"Helvetica Neue");
}

static CGColorRef CreateSRGBColor(float r, float g, float b, float a) {
    if (!g_colorSpace) {
        g_colorSpace = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
        if (!g_colorSpace) g_colorSpace = CGColorSpaceCreateDeviceRGB();
    }
    CGFloat comps[4] = {r, g, b, a};
    return CGColorCreate(g_colorSpace, comps);
}

static NSAttributedString* BuildAttributedText(NSString* nsText, float fontSize, int weight,
                                               float r, float g, float b, float a,
                                               int align, int wrap, int autoRTL,
                                               CTFontRef* outFont) {
    bool isRTL = HasRTLCharsNS(nsText);
    bool useRTL = (autoRTL != 0) && isRTL;
    CTFontRef font = CreateUIFont(fontSize, weight, isRTL);
    if (!font) {
        font = CTFontCreateUIFontForLanguage(kCTFontUIFontSystem, fontSize, NULL);
    }
    if (outFont) *outFont = font;

    CTWritingDirection dir = useRTL ? kCTWritingDirectionRightToLeft : kCTWritingDirectionLeftToRight;
    CTTextAlignment ctAlign = kCTTextAlignmentLeft;
    if (align == 1) {
        ctAlign = kCTTextAlignmentCenter;
    } else if (align == 0) {
        ctAlign = useRTL ? kCTTextAlignmentRight : kCTTextAlignmentLeft;
    } else {
        ctAlign = useRTL ? kCTTextAlignmentLeft : kCTTextAlignmentRight;
    }

    CTLineBreakMode lb = wrap ? kCTLineBreakByWordWrapping : kCTLineBreakByClipping;
    CGFloat minLH = 0.0f;
    CGFloat maxLH = 0.0f;
    if (wrap) {
        CGFloat lh = fontSize * (isRTL ? 1.58f : 1.48f);
        minLH = lh;
        maxLH = lh;
    }

    CTParagraphStyleSetting settings[] = {
        {kCTParagraphStyleSpecifierAlignment, sizeof(ctAlign), &ctAlign},
        {kCTParagraphStyleSpecifierBaseWritingDirection, sizeof(dir), &dir},
        {kCTParagraphStyleSpecifierLineBreakMode, sizeof(lb), &lb},
        {kCTParagraphStyleSpecifierMinimumLineHeight, sizeof(minLH), &minLH},
        {kCTParagraphStyleSpecifierMaximumLineHeight, sizeof(maxLH), &maxLH},
    };
    CTParagraphStyleRef pstyle = CTParagraphStyleCreate(settings, sizeof(settings) / sizeof(settings[0]));

    id cgCol = (__bridge_transfer id)CreateSRGBColor(r, g, b, a);
    NSDictionary* attrs = @{
        (__bridge NSString*)kCTFontAttributeName : (__bridge id)font,
        (__bridge NSString*)kCTForegroundColorAttributeName : cgCol,
        (__bridge NSString*)kCTParagraphStyleAttributeName : (__bridge_transfer id)pstyle,
    };
    return [[NSAttributedString alloc] initWithString:nsText attributes:attrs];
}

static int MapMacKeyToVK(unsigned short keyCode, NSString* charsIgnMod) {
    switch (keyCode) {
    case 0x33: return 0x08; // Backspace -> VKBack
    case 0x30: return 0x09; // Tab
    case 0x24: // Return
    case 0x4C: return 0x0D; // Keypad Enter -> VKReturn
    case 0x35: return 0x1B; // Escape -> VKEscape
    case 0x31: return 0x20; // Space -> VKSpace
    case 0x74: return 0x21; // Page Up
    case 0x79: return 0x22; // Page Down
    case 0x77: return 0x23; // End
    case 0x73: return 0x24; // Home
    case 0x7B: return 0x25; // Left -> VKLeft
    case 0x7E: return 0x26; // Up -> VKUp
    case 0x7C: return 0x27; // Right -> VKRight
    case 0x7D: return 0x28; // Down -> VKDown
    case 0x75: return 0x2E; // Forward Delete -> VKDelete
    case 0x60: return 0x74; // F5
    case 0x67: return 0x7A; // F11
    }
    if (charsIgnMod && [charsIgnMod length] > 0) {
        unichar ch = [charsIgnMod characterAtIndex:0];
        if (ch >= 'a' && ch <= 'z') return (int)(ch - 'a' + 'A');
        if (ch >= 'A' && ch <= 'Z') return (int)ch;
        if (ch >= '0' && ch <= '9') return (int)ch;
    }
    return 0;
}

static void EnsureTimerOnMainThread(bool want) {
    if (want == g_animActive) return;
    g_animActive = want;
    if (g_animTimer) {
        [g_animTimer invalidate];
        g_animTimer = nil;
    }
    if (want && g_view) {
        g_animTimer = [NSTimer scheduledTimerWithTimeInterval:(1.0 / 60.0)
                                                      repeats:YES
                                                        block:^(NSTimer* _Nonnull timer) {
            (void)timer;
            if (g_view) {
                [g_view setNeedsDisplay:YES];
            }
        }];
        [[NSRunLoop mainRunLoop] addTimer:g_animTimer forMode:NSRunLoopCommonModes];
    }
}

@interface WatchItView : NSView
@property (nonatomic, strong) NSTrackingArea* trackArea;
@end

@implementation WatchItView

- (BOOL)isFlipped {
    return YES;
}

- (BOOL)isOpaque {
    return YES;
}

- (BOOL)acceptsFirstResponder {
    return YES;
}

- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if (self.trackArea) {
        [self removeTrackingArea:self.trackArea];
        self.trackArea = nil;
    }
    NSTrackingAreaOptions opts = NSTrackingMouseMoved | NSTrackingActiveInKeyWindow | NSTrackingInVisibleRect;
    self.trackArea = [[NSTrackingArea alloc] initWithRect:self.bounds options:opts owner:self userInfo:nil];
    [self addTrackingArea:self.trackArea];
}

- (void)resetCursorRects {
    [self discardCursorRects];
    NSCursor* cur = g_handCursor ? [NSCursor pointingHandCursor] : [NSCursor arrowCursor];
    [self addCursorRect:self.bounds cursor:cur];
}

- (void)setFrameSize:(NSSize)newSize {
    [super setFrameSize:newSize];
    g_clientW = (int)(newSize.width > 1 ? newSize.width : 1);
    g_clientH = (int)(newSize.height > 1 ? newSize.height : 1);
    if (g_window) {
        g_dpiScale = (float)[g_window backingScaleFactor];
        if (g_dpiScale <= 0.0f) g_dpiScale = 1.0f;
    }
    goOnResize(g_clientW, g_clientH, g_dpiScale);
    [self setNeedsDisplay:YES];
}

- (void)drawRect:(NSRect)dirtyRect {
    (void)dirtyRect;
    NSGraphicsContext* nsCtx = [NSGraphicsContext currentContext];
    if (!nsCtx) return;

    NSRect bounds = self.bounds;
    g_clientW = (int)(bounds.size.width > 1 ? bounds.size.width : 1);
    g_clientH = (int)(bounds.size.height > 1 ? bounds.size.height : 1);
    if (g_window) {
        g_dpiScale = (float)[g_window backingScaleFactor];
        if (g_dpiScale <= 0.0f) g_dpiScale = 1.0f;
    }

    g_ctx = [nsCtx CGContext];
    goOnRender(g_clientW, g_clientH, g_dpiScale);
    g_ctx = NULL;
}

- (NSPoint)localPos:(NSEvent*)ev {
    return [self convertPoint:[ev locationInWindow] fromView:nil];
}

- (void)mouseMoved:(NSEvent*)ev {
    g_cursorHidden = false;
    ApplyCursorHiddenOnMainThread(false);
    NSPoint p = [self localPos:ev];
    goOnMouseMove((float)p.x, (float)p.y);
}

- (void)mouseDragged:(NSEvent*)ev {
    NSPoint p = [self localPos:ev];
    goOnMouseMove((float)p.x, (float)p.y);
}

- (void)rightMouseDragged:(NSEvent*)ev {
    NSPoint p = [self localPos:ev];
    goOnMouseMove((float)p.x, (float)p.y);
}

- (void)otherMouseDragged:(NSEvent*)ev {
    NSPoint p = [self localPos:ev];
    goOnMouseMove((float)p.x, (float)p.y);
}

- (void)mouseDown:(NSEvent*)ev {
    g_cursorHidden = false;
    ApplyCursorHiddenOnMainThread(false);
    [self.window makeFirstResponder:self];
    NSPoint p = [self localPos:ev];
    goOnMouseButton(0, 1, (float)p.x, (float)p.y);
}

- (void)mouseUp:(NSEvent*)ev {
    NSPoint p = [self localPos:ev];
    goOnMouseButton(0, 0, (float)p.x, (float)p.y);
}

- (void)rightMouseDown:(NSEvent*)ev {
    g_cursorHidden = false;
    ApplyCursorHiddenOnMainThread(false);
    NSPoint p = [self localPos:ev];
    goOnMouseButton(1, 1, (float)p.x, (float)p.y);
}

- (void)rightMouseUp:(NSEvent*)ev {
    NSPoint p = [self localPos:ev];
    goOnMouseButton(1, 0, (float)p.x, (float)p.y);
}

- (void)otherMouseDown:(NSEvent*)ev {
    if (ev.buttonNumber == 3) {
        NSPoint p = [self localPos:ev];
        goOnMouseButton(3, 1, (float)p.x, (float)p.y);
    }
}

- (void)scrollWheel:(NSEvent*)ev {
    NSPoint p = [self localPos:ev];
    float dy = (float)ev.scrollingDeltaY;
    float dx = (float)ev.scrollingDeltaX;
    int shift = (ev.modifierFlags & NSEventModifierFlagShift) != 0 ? 1 : 0;

    if (ev.hasPreciseScrollingDeltas) {
        if (fabsf(dx) > fabsf(dy) && fabsf(dx) > 0.5f) {
            // Horizontal two-finger trackpad swipe scrolls rails naturally
            float delta = dx / 22.0f;
            goOnMouseWheel(delta, (float)p.x, (float)p.y, 1);
            return;
        }
        dy /= 24.0f;
    }
    if (fabsf(dy) > 0.001f) {
        goOnMouseWheel(dy, (float)p.x, (float)p.y, shift);
    }
}

- (void)keyDown:(NSEvent*)ev {
    NSEventModifierFlags flags = ev.modifierFlags;
    int ctrl  = (flags & (NSEventModifierFlagCommand | NSEventModifierFlagControl)) != 0 ? 1 : 0;
    int shift = (flags & NSEventModifierFlagShift) != 0 ? 1 : 0;
    int alt   = (flags & NSEventModifierFlagOption) != 0 ? 1 : 0;

    int vk = MapMacKeyToVK(ev.keyCode, ev.charactersIgnoringModifiers);
    if (vk != 0) {
        goOnKeyDown(vk, ctrl, shift, alt);
    }

    if (!ctrl && ev.characters && [ev.characters length] > 0) {
        NSString* chars = ev.characters;
        NSUInteger n = [chars length];
        for (NSUInteger i = 0; i < n; i++) {
            unichar c1 = [chars characterAtIndex:i];
            uint32_t codepoint = c1;
            if (CFStringIsSurrogateHighCharacter(c1) && i + 1 < n) {
                unichar c2 = [chars characterAtIndex:i + 1];
                if (CFStringIsSurrogateLowCharacter(c2)) {
                    codepoint = CFStringGetLongCharacterForSurrogatePair(c1, c2);
                    i++;
                }
            }
            if (codepoint >= 0x20 && codepoint != 0x7F && !(codepoint >= 0xF700 && codepoint <= 0xF8FF)) {
                goOnChar(codepoint);
            }
        }
    }
}

@end

@interface WatchItAppDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate>
@end

@implementation WatchItAppDelegate

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication*)sender {
    (void)sender;
    return YES;
}

- (void)windowDidEnterFullScreen:(NSNotification*)notification {
    (void)notification;
    g_fullscreen = true;
    if (g_view) [g_view setNeedsDisplay:YES];
}

- (void)windowDidExitFullScreen:(NSNotification*)notification {
    (void)notification;
    g_fullscreen = false;
    if (g_view) [g_view setNeedsDisplay:YES];
}

- (void)windowDidChangeBackingProperties:(NSNotification*)notification {
    (void)notification;
    if (g_window && g_view) {
        g_dpiScale = (float)[g_window backingScaleFactor];
        if (g_dpiScale <= 0.0f) g_dpiScale = 1.0f;
        goOnResize(g_clientW, g_clientH, g_dpiScale);
        [g_view setNeedsDisplay:YES];
    }
}

- (void)windowDidResignKey:(NSNotification*)notification {
    (void)notification;
    g_cursorHidden = false;
    ApplyCursorHiddenOnMainThread(false);
}

- (BOOL)windowShouldClose:(NSWindow*)sender {
    (void)sender;
    g_cursorHidden = false;
    ApplyCursorHiddenOnMainThread(false);
    if (!g_closedOnce) {
        g_closedOnce = true;
        EnsureTimerOnMainThread(false);
        goOnClose();
    }
    return YES;
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication*)sender {
    (void)sender;
    g_cursorHidden = false;
    ApplyCursorHiddenOnMainThread(false);
    if (!g_closedOnce) {
        g_closedOnce = true;
        EnsureTimerOnMainThread(false);
        goOnClose();
    }
    return NSTerminateNow;
}

@end

void wi_load_persian_fonts(const char** paths, int count) {
    if (!paths || count <= 0) return;
    for (int i = 0; i < count; i++) {
        if (!paths[i] || !*paths[i]) continue;
        NSString* nsPath = Utf8ToNSString(paths[i]);
        if ([nsPath length] == 0) continue;
        NSURL* url = [NSURL fileURLWithPath:nsPath];
        if (url) {
            CTFontManagerRegisterFontsForURL((__bridge CFURLRef)url, kCTFontManagerScopeProcess, NULL);
        }
    }
}

int wi_init_and_run(const char* title_utf8, int width, int height) {
    @autoreleasepool {
        if (!g_colorSpace) {
            g_colorSpace = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
            if (!g_colorSpace) g_colorSpace = CGColorSpaceCreateDeviceRGB();
        }

        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        [NSApp setAppearance:[NSAppearance appearanceNamed:NSAppearanceNameDarkAqua]];

        WatchItAppDelegate* delegate = [[WatchItAppDelegate alloc] init];
        g_delegate = delegate;
        [NSApp setDelegate:delegate];

        // Minimal macOS menu bar with Cmd+Q
        NSMenu* mainMenu = [[NSMenu alloc] init];
        NSMenuItem* appMenuItem = [[NSMenuItem alloc] init];
        [mainMenu addItem:appMenuItem];
        NSMenu* appMenu = [[NSMenu alloc] init];
        NSMenuItem* quitItem = [[NSMenuItem alloc] initWithTitle:@"Quit WatchIt"
                                                          action:@selector(terminate:)
                                                   keyEquivalent:@"q"];
        [appMenu addItem:quitItem];
        [appMenuItem setSubmenu:appMenu];
        [NSApp setMainMenu:mainMenu];

        NSRect frame = NSMakeRect(0, 0, width > 460 ? width : 1280, height > 440 ? height : 800);
        NSWindowStyleMask mask = NSWindowStyleMaskTitled |
                                 NSWindowStyleMaskClosable |
                                 NSWindowStyleMaskMiniaturizable |
                                 NSWindowStyleMaskResizable;

        g_window = [[NSWindow alloc] initWithContentRect:frame
                                               styleMask:mask
                                                 backing:NSBackingStoreBuffered
                                                   defer:NO];
        [g_window setTitle:Utf8ToNSString(title_utf8)];
        [g_window setMinSize:NSMakeSize(460, 440)];
        [g_window setBackgroundColor:[NSColor colorWithSRGBRed:(15.0/255.0) green:(15.0/255.0) blue:(15.0/255.0) alpha:1.0]];
        [g_window setCollectionBehavior:NSWindowCollectionBehaviorFullScreenPrimary];
        [g_window setAcceptsMouseMovedEvents:YES];
        [g_window setDelegate:delegate];
        [g_window center];

        g_view = [[WatchItView alloc] initWithFrame:frame];
        [g_window setContentView:g_view];

        g_clientW = (int)frame.size.width;
        g_clientH = (int)frame.size.height;
        g_dpiScale = (float)[g_window backingScaleFactor];
        if (g_dpiScale <= 0.0f) g_dpiScale = 1.0f;

        [g_window makeKeyAndOrderFront:nil];
        [g_window makeFirstResponder:g_view];
        [NSApp activateIgnoringOtherApps:YES];

        [NSApp run];

        EnsureTimerOnMainThread(false);
        DiscardAllResources();
        if (g_colorSpace) {
            CGColorSpaceRelease(g_colorSpace);
            g_colorSpace = NULL;
        }
        g_view = nil;
        g_window = nil;
        g_delegate = nil;
    }
    return 0;
}

void wi_request_redraw(void) {
    if (!g_view) return;
    if ([NSThread isMainThread]) {
        [g_view setNeedsDisplay:YES];
    } else {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (g_view) [g_view setNeedsDisplay:YES];
        });
    }
}

void wi_post_wake(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (g_view) [g_view setNeedsDisplay:YES];
    });
}

void wi_set_anim_timer(int enable) {
    bool want = enable != 0;
    if ([NSThread isMainThread]) {
        EnsureTimerOnMainThread(want);
    } else {
        dispatch_async(dispatch_get_main_queue(), ^{
            EnsureTimerOnMainThread(want);
        });
    }
}

void wi_toggle_fullscreen(void) {
    if (!g_window) return;
    if ([NSThread isMainThread]) {
        [g_window toggleFullScreen:nil];
    } else {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (g_window) [g_window toggleFullScreen:nil];
        });
    }
}

int wi_is_fullscreen(void) {
    return g_fullscreen ? 1 : 0;
}

void wi_set_cursor_hand(int hand) {
    bool want = hand != 0;
    if (want == g_handCursor) return;
    g_handCursor = want;
    if (g_cursorHidden) return;
    if ([NSThread isMainThread]) {
        NSCursor* cur = g_handCursor ? [NSCursor pointingHandCursor] : [NSCursor arrowCursor];
        [cur set];
        if (g_window && g_view) {
            [g_window invalidateCursorRectsForView:g_view];
        }
    } else {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (g_cursorHidden) return;
            NSCursor* cur = g_handCursor ? [NSCursor pointingHandCursor] : [NSCursor arrowCursor];
            [cur set];
            if (g_window && g_view) {
                [g_window invalidateCursorRectsForView:g_view];
            }
        });
    }
}

void wi_set_cursor_hidden(int hidden) {
    bool want = hidden != 0;
    if (want == g_cursorHidden) return;
    g_cursorHidden = want;
    if ([NSThread isMainThread]) {
        ApplyCursorHiddenOnMainThread(want);
    } else {
        dispatch_async(dispatch_get_main_queue(), ^{
            ApplyCursorHiddenOnMainThread(want);
        });
    }
}

float wi_get_dpi_scale(void) {
    return g_dpiScale;
}

void wi_quit(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp terminate:nil];
    });
}

char* wi_get_clipboard(void) {
    @autoreleasepool {
        NSPasteboard* pb = [NSPasteboard generalPasteboard];
        NSString* str = [pb stringForType:NSPasteboardTypeString];
        if (!str) return NULL;
        const char* utf8 = [str UTF8String];
        if (!utf8) return NULL;
        return strdup(utf8);
    }
}

void wi_set_clipboard(const char* text_utf8) {
    @autoreleasepool {
        NSPasteboard* pb = [NSPasteboard generalPasteboard];
        [pb clearContents];
        [pb setString:Utf8ToNSString(text_utf8) forType:NSPasteboardTypeString];
    }
}

void wi_free(void* p) {
    free(p);
}

void wi_clear(float r, float g, float b, float a) {
    if (!g_ctx) return;
    CGContextSetRGBFillColor(g_ctx, r, g, b, a);
    CGContextFillRect(g_ctx, CGRectMake(0, 0, (CGFloat)g_clientW, (CGFloat)g_clientH));
}

void wi_fill_rect(float x, float y, float w, float h, float r, float g, float b, float a) {
    if (!g_ctx || a <= 0.001f || w <= 0 || h <= 0) return;
    CGContextSetRGBFillColor(g_ctx, r, g, b, a);
    CGContextFillRect(g_ctx, CGRectMake(x, y, w, h));
}

static CGPathRef CreateRoundedRectPath(float x, float y, float w, float h, float rx, float ry) {
    if (rx <= 0.1f && ry <= 0.1f) {
        return CGPathCreateWithRect(CGRectMake(x, y, w, h), NULL);
    }
    CGFloat maxRx = w * 0.5f;
    CGFloat maxRy = h * 0.5f;
    CGFloat crx = rx > maxRx ? maxRx : (rx < 0 ? 0 : rx);
    CGFloat cry = ry > maxRy ? maxRy : (ry < 0 ? 0 : ry);
    return CGPathCreateWithRoundedRect(CGRectMake(x, y, w, h), crx, cry, NULL);
}

void wi_fill_rounded_rect(float x, float y, float w, float h, float rx, float ry, float r, float g, float b, float a) {
    if (!g_ctx || a <= 0.001f || w <= 0 || h <= 0) return;
    CGContextSetRGBFillColor(g_ctx, r, g, b, a);
    CGPathRef p = CreateRoundedRectPath(x, y, w, h, rx, ry);
    CGContextAddPath(g_ctx, p);
    CGContextFillPath(g_ctx);
    CGPathRelease(p);
}

void wi_stroke_rounded_rect(float x, float y, float w, float h, float rx, float ry, float strokeW, float r, float g, float b, float a) {
    if (!g_ctx || a <= 0.001f || w <= 0 || h <= 0 || strokeW <= 0) return;
    CGContextSetRGBStrokeColor(g_ctx, r, g, b, a);
    CGContextSetLineWidth(g_ctx, strokeW);
    CGPathRef p = CreateRoundedRectPath(x, y, w, h, rx, ry);
    CGContextAddPath(g_ctx, p);
    CGContextStrokePath(g_ctx);
    CGPathRelease(p);
}

static void DrawLinearGradientInRoundedRect(float x, float y, float w, float h, float rx,
                                            CGPoint p0, CGPoint p1,
                                            const CGFloat* comps, const CGFloat* locs, size_t count) {
    if (!g_ctx || !g_colorSpace || w <= 0 || h <= 0) return;
    CGGradientRef grad = CGGradientCreateWithColorComponents(g_colorSpace, comps, locs, count);
    if (!grad) return;

    CGContextSaveGState(g_ctx);
    CGPathRef clipPath = CreateRoundedRectPath(x, y, w, h, rx, rx);
    CGContextAddPath(g_ctx, clipPath);
    CGContextClip(g_ctx);
    CGPathRelease(clipPath);

    CGContextDrawLinearGradient(
        g_ctx, grad, p0, p1,
        kCGGradientDrawsBeforeStartLocation | kCGGradientDrawsAfterEndLocation
    );
    CGContextRestoreGState(g_ctx);
    CGGradientRelease(grad);
}

void wi_fill_linear_grad_rect(float x, float y, float w, float h, float rx,
                              int vertical,
                              float r0, float g0, float b0, float a0,
                              float r1, float g1, float b1, float a1) {
    CGFloat comps[8] = {r0, g0, b0, a0, r1, g1, b1, a1};
    CGFloat locs[2]  = {0.0f, 1.0f};
    CGPoint p0 = CGPointMake(x, y);
    CGPoint p1 = vertical ? CGPointMake(x, y + h) : CGPointMake(x + w, y);
    DrawLinearGradientInRoundedRect(x, y, w, h, rx, p0, p1, comps, locs, 2);
}

void wi_fill_diag_grad_rect(float x, float y, float w, float h, float rx,
                            float r0, float g0, float b0, float a0,
                            float r1, float g1, float b1, float a1) {
    CGFloat comps[8] = {r0, g0, b0, a0, r1, g1, b1, a1};
    CGFloat locs[2]  = {0.0f, 1.0f};
    DrawLinearGradientInRoundedRect(x, y, w, h, rx, CGPointMake(x, y), CGPointMake(x + w, y + h), comps, locs, 2);
}

void wi_fill_angle_grad_rect(float x, float y, float w, float h, float rx,
                             float angleDeg, float stop1Pos,
                             float r0, float g0, float b0, float a0,
                             float r1, float g1, float b1, float a1) {
    if (stop1Pos < 0.01f) stop1Pos = 0.01f;
    if (stop1Pos > 1.0f) stop1Pos = 1.0f;
    const float kRad = angleDeg * (3.14159265f / 180.0f);
    const float ux = sinf(kRad);
    const float uy = -cosf(kRad);
    const float cx = x + w * 0.5f;
    const float cy = y + h * 0.5f;
    const float halfLen = (fabsf(w * ux) + fabsf(h * uy)) * 0.5f;

    CGFloat comps[8] = {r0, g0, b0, a0, r1, g1, b1, a1};
    CGFloat locs[2]  = {0.0f, stop1Pos};
    DrawLinearGradientInRoundedRect(
        x, y, w, h, rx,
        CGPointMake(cx - ux * halfLen, cy - uy * halfLen),
        CGPointMake(cx + ux * halfLen, cy + uy * halfLen),
        comps, locs, 2
    );
}

void wi_fill_grad4_rect(float x, float y, float w, float h, float rx, int vertical,
                        float p1, float p2,
                        float r0, float g0, float b0, float a0,
                        float r1, float g1, float b1, float a1,
                        float r2, float g2, float b2, float a2,
                        float r3, float g3, float b3, float a3) {
    if (p1 < 0.0f) p1 = 0.0f;
    if (p1 > 1.0f) p1 = 1.0f;
    if (p2 < p1) p2 = p1;
    if (p2 > 1.0f) p2 = 1.0f;

    CGFloat comps[16] = {
        r0, g0, b0, a0,
        r1, g1, b1, a1,
        r2, g2, b2, a2,
        r3, g3, b3, a3,
    };
    CGFloat locs[4] = {0.0f, p1, p2, 1.0f};
    CGPoint pt0 = CGPointMake(x, y);
    CGPoint pt1 = vertical ? CGPointMake(x, y + h) : CGPointMake(x + w, y);
    DrawLinearGradientInRoundedRect(x, y, w, h, rx, pt0, pt1, comps, locs, 4);
}

void wi_fill_circle(float cx, float cy, float radius, float r, float g, float b, float a) {
    if (!g_ctx || a <= 0.001f || radius <= 0.1f) return;
    CGContextSetRGBFillColor(g_ctx, r, g, b, a);
    CGContextFillEllipseInRect(g_ctx, CGRectMake(cx - radius, cy - radius, radius * 2.0f, radius * 2.0f));
}

static void FillPoly3CG(CGPoint p0, CGPoint p1, CGPoint p2) {
    CGContextBeginPath(g_ctx);
    CGContextMoveToPoint(g_ctx, p0.x, p0.y);
    CGContextAddLineToPoint(g_ctx, p1.x, p1.y);
    CGContextAddLineToPoint(g_ctx, p2.x, p2.y);
    CGContextClosePath(g_ctx);
    CGContextFillPath(g_ctx);
}

static void DrawPolylineCG(const CGPoint* pts, int count, float strokeW, bool closed) {
    if (count < 2) return;
    CGContextSetLineWidth(g_ctx, strokeW);
    CGContextSetLineCap(g_ctx, kCGLineCapRound);
    CGContextSetLineJoin(g_ctx, kCGLineJoinRound);
    CGContextBeginPath(g_ctx);
    CGContextMoveToPoint(g_ctx, pts[0].x, pts[0].y);
    for (int i = 1; i < count; i++) {
        CGContextAddLineToPoint(g_ctx, pts[i].x, pts[i].y);
    }
    if (closed) CGContextClosePath(g_ctx);
    CGContextStrokePath(g_ctx);
}

static void DrawLineCG(CGPoint a, CGPoint b, float strokeW) {
    CGContextSetLineWidth(g_ctx, strokeW);
    CGContextSetLineCap(g_ctx, kCGLineCapRound);
    CGContextBeginPath(g_ctx);
    CGContextMoveToPoint(g_ctx, a.x, a.y);
    CGContextAddLineToPoint(g_ctx, b.x, b.y);
    CGContextStrokePath(g_ctx);
}

static void DrawArcCG(float cx, float cy, float radius, float a0, float a1, float strokeW) {
    CGContextSetLineWidth(g_ctx, strokeW);
    CGContextSetLineCap(g_ctx, kCGLineCapRound);
    CGContextBeginPath(g_ctx);
    CGContextAddArc(g_ctx, cx, cy, radius, a0, a1, 0);
    CGContextStrokePath(g_ctx);
}

void wi_draw_vector_icon(int kind, float cx, float cy, float size, float strokeW, float r, float g, float b, float a) {
    if (!g_ctx || a <= 0.001f) return;
    CGContextSetRGBFillColor(g_ctx, r, g, b, a);
    CGContextSetRGBStrokeColor(g_ctx, r, g, b, a);
    float s = size * 0.5f;
    if (strokeW <= 0) strokeW = 1.8f;

    switch (kind) {
    case 0: // IconPlay
        FillPoly3CG(
            CGPointMake(cx - s * 0.34f, cy - s * 0.52f),
            CGPointMake(cx - s * 0.34f, cy + s * 0.52f),
            CGPointMake(cx + s * 0.54f, cy)
        );
        break;

    case 1: { // IconPause
        float bw = s * 0.24f;
        float bh = s * 0.92f;
        float gap = s * 0.20f;
        wi_fill_rounded_rect(cx - gap - bw, cy - bh * 0.5f, bw, bh, bw * 0.35f, bw * 0.35f, r, g, b, a);
        wi_fill_rounded_rect(cx + gap, cy - bh * 0.5f, bw, bh, bw * 0.35f, bw * 0.35f, r, g, b, a);
        break;
    }

    case 2: // IconVolume
    case 3: { // IconVolumeMute
        CGContextBeginPath(g_ctx);
        CGContextMoveToPoint(g_ctx, cx - s * 0.62f, cy - s * 0.24f);
        CGContextAddLineToPoint(g_ctx, cx - s * 0.32f, cy - s * 0.24f);
        CGContextAddLineToPoint(g_ctx, cx + s * 0.04f, cy - s * 0.54f);
        CGContextAddLineToPoint(g_ctx, cx + s * 0.04f, cy + s * 0.54f);
        CGContextAddLineToPoint(g_ctx, cx - s * 0.32f, cy + s * 0.24f);
        CGContextAddLineToPoint(g_ctx, cx - s * 0.62f, cy + s * 0.24f);
        CGContextClosePath(g_ctx);
        CGContextFillPath(g_ctx);

        if (kind == 2) {
            DrawArcCG(cx + s * 0.06f, cy, s * 0.30f, -0.78f, 0.78f, strokeW);
            DrawArcCG(cx + s * 0.08f, cy, s * 0.54f, -0.82f, 0.82f, strokeW);
        } else {
            DrawLineCG(CGPointMake(cx + s * 0.24f, cy - s * 0.22f), CGPointMake(cx + s * 0.62f, cy + s * 0.22f), strokeW);
            DrawLineCG(CGPointMake(cx + s * 0.62f, cy - s * 0.22f), CGPointMake(cx + s * 0.24f, cy + s * 0.22f), strokeW);
        }
        break;
    }

    case 4: { // IconTracks
        wi_stroke_rounded_rect(cx - s * 0.62f, cy - s * 0.44f, s * 1.24f, s * 0.84f, s * 0.16f, s * 0.16f, strokeW, r, g, b, a);
        DrawLineCG(CGPointMake(cx - s * 0.34f, cy - s * 0.12f), CGPointMake(cx + s * 0.34f, cy - s * 0.12f), strokeW * 0.9f);
        DrawLineCG(CGPointMake(cx - s * 0.34f, cy + s * 0.14f), CGPointMake(cx + s * 0.08f, cy + s * 0.14f), strokeW * 0.9f);
        DrawLineCG(CGPointMake(cx + s * 0.22f, cy + s * 0.14f), CGPointMake(cx + s * 0.34f, cy + s * 0.14f), strokeW * 0.9f);
        break;
    }

    case 5: { // IconFullscreen
        float arm = s * 0.32f;
        float e = s * 0.56f;
        CGPoint tl[3] = {CGPointMake(cx - e, cy - e + arm), CGPointMake(cx - e, cy - e), CGPointMake(cx - e + arm, cy - e)};
        CGPoint tr[3] = {CGPointMake(cx + e - arm, cy - e), CGPointMake(cx + e, cy - e), CGPointMake(cx + e, cy - e + arm)};
        CGPoint br[3] = {CGPointMake(cx + e, cy + e - arm), CGPointMake(cx + e, cy + e), CGPointMake(cx + e - arm, cy + e)};
        CGPoint bl[3] = {CGPointMake(cx - e + arm, cy + e), CGPointMake(cx - e, cy + e), CGPointMake(cx - e, cy + e - arm)};
        DrawPolylineCG(tl, 3, strokeW, false);
        DrawPolylineCG(tr, 3, strokeW, false);
        DrawPolylineCG(br, 3, strokeW, false);
        DrawPolylineCG(bl, 3, strokeW, false);
        break;
    }

    case 6: { // IconExitFullscreen
        float arm = s * 0.30f;
        float e = s * 0.24f;
        CGPoint tl[3] = {CGPointMake(cx - e - arm, cy - e), CGPointMake(cx - e, cy - e), CGPointMake(cx - e, cy - e - arm)};
        CGPoint tr[3] = {CGPointMake(cx + e, cy - e - arm), CGPointMake(cx + e, cy - e), CGPointMake(cx + e + arm, cy - e)};
        CGPoint br[3] = {CGPointMake(cx + e + arm, cy + e), CGPointMake(cx + e, cy + e), CGPointMake(cx + e, cy + e + arm)};
        CGPoint bl[3] = {CGPointMake(cx - e, cy + e + arm), CGPointMake(cx - e, cy + e), CGPointMake(cx - e - arm, cy + e)};
        DrawPolylineCG(tl, 3, strokeW, false);
        DrawPolylineCG(tr, 3, strokeW, false);
        DrawPolylineCG(br, 3, strokeW, false);
        DrawPolylineCG(bl, 3, strokeW, false);
        break;
    }

    case 7: { // IconClose
        float d = s * 0.48f;
        DrawLineCG(CGPointMake(cx - d, cy - d), CGPointMake(cx + d, cy + d), strokeW);
        DrawLineCG(CGPointMake(cx + d, cy - d), CGPointMake(cx - d, cy + d), strokeW);
        break;
    }

    case 8: { // IconSearch
        float rCirc = s * 0.38f;
        float ox = cx - s * 0.12f;
        float oy = cy - s * 0.12f;
        CGContextSetLineWidth(g_ctx, strokeW);
        CGContextStrokeEllipseInRect(g_ctx, CGRectMake(ox - rCirc, oy - rCirc, rCirc * 2.0f, rCirc * 2.0f));
        DrawLineCG(CGPointMake(ox + rCirc * 0.72f, oy + rCirc * 0.72f), CGPointMake(cx + s * 0.56f, cy + s * 0.56f), strokeW);
        break;
    }

    case 9: { // IconBack
        CGPoint ch[3] = {CGPointMake(cx + s * 0.04f, cy - s * 0.40f), CGPointMake(cx - s * 0.40f, cy), CGPointMake(cx + s * 0.04f, cy + s * 0.40f)};
        DrawPolylineCG(ch, 3, strokeW, false);
        DrawLineCG(CGPointMake(cx - s * 0.36f, cy), CGPointMake(cx + s * 0.48f, cy), strokeW);
        break;
    }

    case 10: { // IconChevronLeft
        CGPoint ch[3] = {CGPointMake(cx + s * 0.22f, cy - s * 0.46f), CGPointMake(cx - s * 0.24f, cy), CGPointMake(cx + s * 0.22f, cy + s * 0.46f)};
        DrawPolylineCG(ch, 3, strokeW, false);
        break;
    }

    case 11: { // IconChevronRight
        CGPoint ch[3] = {CGPointMake(cx - s * 0.22f, cy - s * 0.46f), CGPointMake(cx + s * 0.24f, cy), CGPointMake(cx - s * 0.22f, cy + s * 0.46f)};
        DrawPolylineCG(ch, 3, strokeW, false);
        break;
    }

    case 12: { // IconChevronDown
        CGPoint ch[3] = {CGPointMake(cx - s * 0.46f, cy - s * 0.20f), CGPointMake(cx, cy + s * 0.24f), CGPointMake(cx + s * 0.46f, cy - s * 0.20f)};
        DrawPolylineCG(ch, 3, strokeW, false);
        break;
    }

    case 13: { // IconRefresh
        float rad = s * 0.48f;
        DrawArcCG(cx, cy, rad, -1.0f, 3.85f, strokeW);
        CGPoint ax[3] = {
            CGPointMake(cx + cosf(-1.0f) * rad - s * 0.24f, cy + sinf(-1.0f) * rad - s * 0.04f),
            CGPointMake(cx + cosf(-1.0f) * rad, cy + sinf(-1.0f) * rad),
            CGPointMake(cx + cosf(-1.0f) * rad + s * 0.06f, cy + sinf(-1.0f) * rad - s * 0.26f)
        };
        DrawPolylineCG(ax, 3, strokeW, false);
        break;
    }

    case 14: { // IconSliders
        float y0 = cy - s * 0.34f, y1 = cy, y2 = cy + s * 0.34f;
        DrawLineCG(CGPointMake(cx - s * 0.56f, y0), CGPointMake(cx + s * 0.56f, y0), strokeW * 0.9f);
        DrawLineCG(CGPointMake(cx - s * 0.56f, y1), CGPointMake(cx + s * 0.56f, y1), strokeW * 0.9f);
        DrawLineCG(CGPointMake(cx - s * 0.56f, y2), CGPointMake(cx + s * 0.56f, y2), strokeW * 0.9f);
        float kr = s * 0.14f;
        CGContextFillEllipseInRect(g_ctx, CGRectMake(cx - s * 0.18f - kr, y0 - kr, kr * 2.0f, kr * 2.0f));
        CGContextFillEllipseInRect(g_ctx, CGRectMake(cx + s * 0.22f - kr, y1 - kr, kr * 2.0f, kr * 2.0f));
        CGContextFillEllipseInRect(g_ctx, CGRectMake(cx - s * 0.04f - kr, y2 - kr, kr * 2.0f, kr * 2.0f));
        break;
    }

    case 15: { // IconSkipBack (counter-clockwise time-rewind circular arrow)
        float rad = s * 0.78f;
        float acy = cy + s * 0.08f;
        float topY = acy - rad;
        float sw = strokeW * 0.88f;
        DrawArcCG(cx, acy, rad, -1.5708f, 3.65f, sw);
        CGPoint ax[3] = {
            CGPointMake(cx + s * 0.24f, topY - s * 0.21f),
            CGPointMake(cx, topY),
            CGPointMake(cx + s * 0.24f, topY + s * 0.21f)
        };
        DrawPolylineCG(ax, 3, sw, false);
        break;
    }

    case 16: { // IconSkipFwd (clockwise time-forward circular arrow)
        float rad = s * 0.78f;
        float acy = cy + s * 0.08f;
        float topY = acy - rad;
        float sw = strokeW * 0.88f;
        DrawArcCG(cx, acy, rad, -0.51f, 4.7124f, sw);
        CGPoint ax[3] = {
            CGPointMake(cx - s * 0.24f, topY - s * 0.21f),
            CGPointMake(cx, topY),
            CGPointMake(cx - s * 0.24f, topY + s * 0.21f)
        };
        DrawPolylineCG(ax, 3, sw, false);
        break;
    }

    case 17: { // IconCopy
        wi_stroke_rounded_rect(cx - s * 0.22f, cy - s * 0.44f, s * 0.70f, s * 0.72f, s * 0.12f, s * 0.12f, strokeW, r, g, b, a);
        CGPoint back[4] = {
            CGPointMake(cx - s * 0.22f, cy - s * 0.18f),
            CGPointMake(cx - s * 0.48f, cy - s * 0.18f),
            CGPointMake(cx - s * 0.48f, cy + s * 0.48f),
            CGPointMake(cx + s * 0.22f, cy + s * 0.48f)
        };
        DrawPolylineCG(back, 4, strokeW, false);
        break;
    }

    case 18: { // IconCheck
        CGPoint chk[3] = {
            CGPointMake(cx - s * 0.44f, cy + s * 0.04f),
            CGPointMake(cx - s * 0.12f, cy + s * 0.38f),
            CGPointMake(cx + s * 0.48f, cy - s * 0.34f)
        };
        DrawPolylineCG(chk, 3, strokeW, false);
        break;
    }

    case 19: { // IconGear
        const float kPi = 3.14159265f;
        const int teeth = 6;
        const float rIn = s * 0.60f;
        const float rOut = s * 0.88f;
        const float rHole = s * 0.27f;
        const float halfTooth = 0.16f;
        const float halfBase = 0.28f;

        CGPoint pts[24];
        for (int i = 0; i < teeth; i++) {
            float ang = -kPi * 0.5f + (2.0f * kPi * (float)i) / (float)teeth;
            pts[i * 4 + 0] = CGPointMake(cx + cosf(ang - halfBase) * rIn,  cy + sinf(ang - halfBase) * rIn);
            pts[i * 4 + 1] = CGPointMake(cx + cosf(ang - halfTooth) * rOut, cy + sinf(ang - halfTooth) * rOut);
            pts[i * 4 + 2] = CGPointMake(cx + cosf(ang + halfTooth) * rOut, cy + sinf(ang + halfTooth) * rOut);
            pts[i * 4 + 3] = CGPointMake(cx + cosf(ang + halfBase) * rIn,  cy + sinf(ang + halfBase) * rIn);
        }
        DrawPolylineCG(pts, 24, strokeW, true);
        CGContextSetLineWidth(g_ctx, strokeW);
        CGContextStrokeEllipseInRect(g_ctx, CGRectMake(cx - rHole, cy - rHole, rHole * 2.0f, rHole * 2.0f));
        break;
    }
    }
}

void wi_draw_radial_glow(float cx, float cy, float rx, float ry, float r, float g, float b, float innerAlpha) {
    if (!g_ctx || !g_colorSpace || rx <= 1.0f || ry <= 1.0f || innerAlpha <= 0.001f) return;

    CGFloat comps[12] = {
        r, g, b, innerAlpha,
        r, g, b, innerAlpha * 0.36f,
        r, g, b, 0.0f,
    };
    CGFloat locs[3] = {0.0f, 0.45f, 1.0f};
    CGGradientRef grad = CGGradientCreateWithColorComponents(g_colorSpace, comps, locs, 3);
    if (!grad) return;

    CGContextSaveGState(g_ctx);
    CGContextTranslateCTM(g_ctx, cx, cy);
    CGContextScaleCTM(g_ctx, 1.0f, ry / rx);
    CGContextDrawRadialGradient(g_ctx, grad, CGPointZero, 0.0f, CGPointZero, rx, 0);
    CGContextRestoreGState(g_ctx);
    CGGradientRelease(grad);
}

void wi_draw_arc_spinner(float cx, float cy, float radius, float strokeW, float angleRad, float r, float g, float b, float a) {
    if (!g_ctx || a <= 0.001f || radius <= 0.5f) return;
    CGContextSetRGBStrokeColor(g_ctx, r, g, b, a);
    DrawArcCG(cx, cy, radius, angleRad, angleRad + 2.2f, strokeW);
}

void wi_push_rect_clip(float x, float y, float w, float h) {
    if (!g_ctx) return;
    CGContextSaveGState(g_ctx);
    CGContextClipToRect(g_ctx, CGRectMake(x, y, w, h));
}

void wi_pop_rect_clip(void) {
    if (!g_ctx) return;
    CGContextRestoreGState(g_ctx);
}

void wi_push_rounded_clip(float x, float y, float w, float h, float radius) {
    if (!g_ctx) return;
    CGContextSaveGState(g_ctx);
    CGPathRef p = CreateRoundedRectPath(x, y, w, h, radius, radius);
    CGContextAddPath(g_ctx, p);
    CGContextClip(g_ctx);
    CGPathRelease(p);
}

void wi_pop_rounded_clip(void) {
    if (!g_ctx) return;
    CGContextRestoreGState(g_ctx);
}

void wi_draw_text(const char* text_utf8, float x, float y, float w, float h,
                  float fontSize, int weight,
                  float r, float g, float b, float a,
                  int align, int vAlign, int wrap, int autoRTL) {
    if (!g_ctx || !text_utf8 || !*text_utf8 || a <= 0.001f || w <= 1.0f || h <= 1.0f) return;

    @autoreleasepool {
        NSString* ns = Utf8ToNSString(text_utf8);
        if ([ns length] == 0) return;

        CTFontRef font = NULL;
        NSAttributedString* attr = BuildAttributedText(ns, fontSize, weight, r, g, b, a, align, wrap, autoRTL, &font);

        if (!wrap) {
            CTLineRef fullLine = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)attr);
            double lineW = CTLineGetTypographicBounds(fullLine, NULL, NULL, NULL);
            CTLineRef drawLine = fullLine;
            if (lineW > (double)w) {
                NSDictionary* ellAttrs = @{
                    (__bridge NSString*)kCTFontAttributeName : (__bridge id)font,
                    (__bridge NSString*)kCTForegroundColorAttributeName : (__bridge_transfer id)CreateSRGBColor(r, g, b, a),
                };
                NSAttributedString* ellStr = [[NSAttributedString alloc] initWithString:@"..." attributes:ellAttrs];
                CTLineRef ellToken = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)ellStr);
                CTLineRef trunc = CTLineCreateTruncatedLine(fullLine, w, kCTLineTruncationEnd, ellToken);
                CFRelease(ellToken);
                if (trunc) {
                    drawLine = trunc;
                    lineW = CTLineGetTypographicBounds(drawLine, NULL, NULL, NULL);
                }
            }

            CGFloat asc = CTFontGetAscent(font);
            CGFloat desc = CTFontGetDescent(font);
            CGFloat textH = asc + desc;
            double penX = 0.0;
            bool useRTL = (autoRTL != 0) && HasRTLCharsNS(ns);
            if (align == 1) {
                penX = ((double)w - lineW) * 0.5;
            } else if ((align == 0 && useRTL) || (align == 2 && !useRTL)) {
                penX = (double)w - lineW;
            }
            if (penX < 0.0 && align != 1) {
                if ((align == 0 && useRTL) || (align == 2 && !useRTL)) penX = (double)w - lineW;
                else penX = 0.0;
            }

            CGFloat topOffset = 0.0f;
            if (vAlign == 1) topOffset = (h - (float)textH) * 0.5f;
            else if (vAlign == 2) topOffset = h - (float)textH;
            CGFloat baselineY = y + topOffset + asc;

            CGContextSaveGState(g_ctx);
            CGContextClipToRect(g_ctx, CGRectMake(x, y, w, h));
            CGContextSetTextMatrix(g_ctx, CGAffineTransformMakeScale(1.0f, -1.0f));
            CGContextSetTextPosition(g_ctx, (CGFloat)x + (CGFloat)penX, baselineY);
            CTLineDraw(drawLine, g_ctx);
            CGContextRestoreGState(g_ctx);

            if (drawLine != fullLine) CFRelease(drawLine);
            CFRelease(fullLine);
            if (font) CFRelease(font);
            return;
        }

        CTFramesetterRef fs = CTFramesetterCreateWithAttributedString((__bridge CFAttributedStringRef)attr);
        CGSize fitSize = CTFramesetterSuggestFrameSizeWithConstraints(
            fs, CFRangeMake(0, 0), NULL, CGSizeMake(w, 10000.0f), NULL
        );

        CGFloat drawH = fitSize.height;
        if (drawH < h) drawH = h;
        CGFloat topOffset = 0.0f;
        if (vAlign == 1 && fitSize.height < h) {
            topOffset = (h - (float)fitSize.height) * 0.5f;
        } else if (vAlign == 2 && fitSize.height < h) {
            topOffset = h - (float)fitSize.height;
        }

        CGContextSaveGState(g_ctx);
        CGContextClipToRect(g_ctx, CGRectMake(x, y, w, h));
        CGContextSetTextMatrix(g_ctx, CGAffineTransformIdentity);
        CGContextTranslateCTM(g_ctx, x, y + h);
        CGContextScaleCTM(g_ctx, 1.0f, -1.0f);

        CGFloat boxY = h - topOffset - drawH;
        CGPathRef framePath = CGPathCreateWithRect(CGRectMake(0, boxY, w, drawH), NULL);
        CTFrameRef frame = CTFramesetterCreateFrame(fs, CFRangeMake(0, 0), framePath, NULL);
        CTFrameDraw(frame, g_ctx);
        CFRelease(frame);
        CGPathRelease(framePath);
        CGContextRestoreGState(g_ctx);

        CFRelease(fs);
        if (font) CFRelease(font);
    }
}

void wi_draw_brand_text(const char* text_utf8, float x, float y, float w, float h,
                        float fontSize, float letterSpacing,
                        float r, float g, float b, float a) {
    if (!g_ctx || !text_utf8 || !*text_utf8 || a <= 0.001f) return;

    @autoreleasepool {
        NSString* ns = Utf8ToNSString(text_utf8);
        if ([ns length] == 0) return;

        CTFontRef font = CreateWatchItFont(@"Audiowide", fontSize, 700, @"Avenir Next Bold");
        if (!font) {
            font = CTFontCreateUIFontForLanguage(kCTFontUIFontSystem, fontSize, NULL);
        }
        id cgCol = (__bridge_transfer id)CreateSRGBColor(r, g, b, a);
        CGFloat asc = CTFontGetAscent(font);
        CGFloat desc = CTFontGetDescent(font);
        CGFloat baselineY = y + (h - (asc + desc)) * 0.5f + asc;

        CGContextSaveGState(g_ctx);
        CGContextClipToRect(g_ctx, CGRectMake(x, y, w, h));
        CGContextSetTextMatrix(g_ctx, CGAffineTransformMakeScale(1.0f, -1.0f));

        if (letterSpacing > 0.01f) {
            float curX = x;
            NSUInteger n = [ns length];
            for (NSUInteger i = 0; i < n; i++) {
                if (curX > x + w) break;
                NSString* ch = [ns substringWithRange:NSMakeRange(i, 1)];
                NSDictionary* attrs = @{
                    (__bridge NSString*)kCTFontAttributeName : (__bridge id)font,
                    (__bridge NSString*)kCTForegroundColorAttributeName : cgCol,
                };
                NSAttributedString* as = [[NSAttributedString alloc] initWithString:ch attributes:attrs];
                CTLineRef line = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)as);
                double adv = CTLineGetTypographicBounds(line, NULL, NULL, NULL);
                CGContextSetTextPosition(g_ctx, curX, baselineY);
                CTLineDraw(line, g_ctx);
                CFRelease(line);
                curX += (float)adv + letterSpacing;
            }
        } else {
            NSDictionary* attrs = @{
                (__bridge NSString*)kCTFontAttributeName : (__bridge id)font,
                (__bridge NSString*)kCTForegroundColorAttributeName : cgCol,
            };
            NSAttributedString* as = [[NSAttributedString alloc] initWithString:ns attributes:attrs];
            CTLineRef line = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)as);
            CGContextSetTextPosition(g_ctx, x, baselineY);
            CTLineDraw(line, g_ctx);
            CFRelease(line);
        }

        CGContextRestoreGState(g_ctx);
        if (font) CFRelease(font);
    }
}

float wi_measure_text_height(const char* text_utf8, float maxW, float fontSize, int weight, int autoRTL) {
    if (!text_utf8 || !*text_utf8) return 0.0f;
    @autoreleasepool {
        NSString* ns = Utf8ToNSString(text_utf8);
        if ([ns length] == 0) return 0.0f;
        CTFontRef font = NULL;
        NSAttributedString* attr = BuildAttributedText(ns, fontSize, weight, 1, 1, 1, 1, 0, 1, autoRTL, &font);
        CTFramesetterRef fs = CTFramesetterCreateWithAttributedString((__bridge CFAttributedStringRef)attr);
        CGSize sz = CTFramesetterSuggestFrameSizeWithConstraints(
            fs, CFRangeMake(0, 0), NULL, CGSizeMake(maxW > 1.0f ? maxW : 1.0f, 10000.0f), NULL
        );
        CFRelease(fs);
        if (font) CFRelease(font);
        return (float)ceil(sz.height);
    }
}

float wi_measure_text_width(const char* text_utf8, float fontSize, int weight) {
    if (!text_utf8 || !*text_utf8) return 0.0f;
    @autoreleasepool {
        NSString* ns = Utf8ToNSString(text_utf8);
        if ([ns length] == 0) return 0.0f;
        CTFontRef font = NULL;
        NSAttributedString* attr = BuildAttributedText(ns, fontSize, weight, 1, 1, 1, 1, 0, 0, 1, &font);
        CTLineRef line = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)attr);
        double w = CTLineGetTypographicBounds(line, NULL, NULL, NULL);
        CFRelease(line);
        if (font) CFRelease(font);
        return (float)w;
    }
}

int wi_has_image(uint64_t id) {
    auto it = g_images.find(id);
    if (it != g_images.end() && it->second.img != NULL) {
        it->second.lastUsed = ++g_useTick;
        return 1;
    }
    return 0;
}

int wi_upload_image(uint64_t id, const void* bytes, int len) {
    if (!bytes || len <= 0) return 0;
    if (wi_has_image(id)) return 1;

    CFDataRef data = CFDataCreate(kCFAllocatorDefault, (const UInt8*)bytes, (CFIndex)len);
    if (!data) return 0;
    CGImageSourceRef src = CGImageSourceCreateWithData(data, NULL);
    CFRelease(data);
    if (!src) return 0;

    CGImageRef img = CGImageSourceCreateImageAtIndex(src, 0, NULL);
    CFRelease(src);
    if (!img) return 0;

    size_t w = CGImageGetWidth(img);
    size_t h = CGImageGetHeight(img);
    if (w == 0 || h == 0) {
        CGImageRelease(img);
        return 0;
    }
    g_images[id] = CachedImage{img, w, h, ++g_useTick};
    return 1;
}

void wi_draw_image_aligned(uint64_t id, float x, float y, float w, float h, float radius, int coverMode, float alignY, float opacity) {
    if (!g_ctx || opacity <= 0.001f || w <= 0 || h <= 0) return;
    auto it = g_images.find(id);
    if (it == g_images.end() || !it->second.img) return;
    it->second.lastUsed = ++g_useTick;

    CGImageRef img = it->second.img;
    float bw = (float)it->second.w;
    float bh = (float)it->second.h;
    if (bw <= 0 || bh <= 0) return;

    if (alignY < 0.0f) alignY = 0.0f;
    if (alignY > 1.0f) alignY = 1.0f;

    CGImageRef drawImg = img;
    bool releaseDrawImg = false;
    if (coverMode) {
        float targetAspect = w / h;
        float imgAspect = bw / bh;
        CGRect cropRect = CGRectMake(0, 0, bw, bh);
        if (imgAspect > targetAspect) {
            float cropW = bh * targetAspect;
            float dx = (bw - cropW) * 0.5f;
            cropRect = CGRectMake(dx, 0, cropW, bh);
        } else {
            float cropH = bw / targetAspect;
            float dy = (bh - cropH) * alignY;
            cropRect = CGRectMake(0, dy, bw, cropH);
        }
        CGImageRef sub = CGImageCreateWithImageInRect(img, cropRect);
        if (sub) {
            drawImg = sub;
            releaseDrawImg = true;
        }
    }

    CGContextSaveGState(g_ctx);
    if (radius > 0.5f) {
        CGPathRef p = CreateRoundedRectPath(x, y, w, h, radius, radius);
        CGContextAddPath(g_ctx, p);
        CGContextClip(g_ctx);
        CGPathRelease(p);
    }
    CGContextSetAlpha(g_ctx, opacity);
    CGContextTranslateCTM(g_ctx, x, y + h);
    CGContextScaleCTM(g_ctx, 1.0f, -1.0f);
    CGContextDrawImage(g_ctx, CGRectMake(0, 0, w, h), drawImg);
    CGContextRestoreGState(g_ctx);

    if (releaseDrawImg) {
        CGImageRelease(drawImg);
    }
}

void wi_draw_image(uint64_t id, float x, float y, float w, float h, float radius, int coverMode, float opacity) {
    wi_draw_image_aligned(id, x, y, w, h, radius, coverMode, 0.5f, opacity);
}

void wi_evict_images(int maxCount) {
    if ((int)g_images.size() <= maxCount) return;
    while ((int)g_images.size() > maxCount) {
        auto oldest = g_images.begin();
        for (auto it = g_images.begin(); it != g_images.end(); ++it) {
            if (it->second.lastUsed < oldest->second.lastUsed) {
                oldest = it;
            }
        }
        if (oldest->second.img) CGImageRelease(oldest->second.img);
        g_images.erase(oldest);
    }
}

void wi_update_video_frame(const void* bgra, int w, int h) {
    if (!g_colorSpace || !bgra || w <= 0 || h <= 0) return;
    size_t byteCount = (size_t)w * (size_t)h * 4;
    if (g_videoData.size() != byteCount) {
        g_videoData.resize(byteCount);
    }
    memcpy(g_videoData.data(), bgra, byteCount);

    ReleaseVideoImage();
    CFDataRef cfData = CFDataCreateWithBytesNoCopy(
        kCFAllocatorDefault, g_videoData.data(), (CFIndex)byteCount, kCFAllocatorNull
    );
    if (!cfData) return;
    CGDataProviderRef provider = CGDataProviderCreateWithCFData(cfData);
    CFRelease(cfData);
    if (!provider) return;

    CGBitmapInfo info = (CGBitmapInfo)((uint32_t)kCGImageAlphaNoneSkipFirst | (uint32_t)kCGBitmapByteOrder32Little);
    g_videoImg = CGImageCreate(
        (size_t)w, (size_t)h, 8, 32, (size_t)w * 4,
        g_colorSpace, info, provider, NULL, true, kCGRenderingIntentDefault
    );
    CGDataProviderRelease(provider);
    if (g_videoImg) {
        g_videoW = w;
        g_videoH = h;
    }
}

void wi_draw_video_frame(float x, float y, float w, float h) {
    if (!g_ctx || !g_videoImg || g_videoW <= 0 || g_videoH <= 0 || w <= 0 || h <= 0) return;
    float targetAspect = w / h;
    float vidAspect = (float)g_videoW / (float)g_videoH;
    float dw = w, dh = h, dx = x, dy = y;
    if (vidAspect > targetAspect) {
        dh = w / vidAspect;
        dy = y + (h - dh) * 0.5f;
    } else {
        dw = h * vidAspect;
        dx = x + (w - dw) * 0.5f;
    }
    CGContextSaveGState(g_ctx);
    CGContextSetInterpolationQuality(g_ctx, kCGInterpolationMedium);
    CGContextTranslateCTM(g_ctx, dx, dy + dh);
    CGContextScaleCTM(g_ctx, 1.0f, -1.0f);
    CGContextDrawImage(g_ctx, CGRectMake(0, 0, dw, dh), g_videoImg);
    CGContextRestoreGState(g_ctx);
}
