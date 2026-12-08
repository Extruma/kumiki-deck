// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <CoreText/CoreText.h>
#import <IOKit/hidsystem/ev_keymap.h>
#import <IOKit/hidsystem/IOLLEvent.h>

#include "native_darwin.h"
#include "_cgo_export.h"

@interface KDTray : NSObject
@property uintptr_t handle;
- (void)openSettings:(id)sender;
- (void)quit:(id)sender;
@end

@implementation KDTray
- (void)openSettings:(id)sender { kd_tray_action(self.handle, 0); }
- (void)quit:(id)sender { kd_tray_action(self.handle, 1); }
@end

void kd_run_tray(uintptr_t handle) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyAccessory];

        KDTray *target = [[KDTray alloc] init];
        target.handle = handle;
        NSStatusItem *item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
        NSImage *image = [NSImage imageWithSystemSymbolName:@"square.grid.3x3"
                                  accessibilityDescription:@"Kumiki Deck"];
        item.button.image = image;
        item.button.toolTip = @"Kumiki Deck";
        NSMenu *menu = [[NSMenu alloc] initWithTitle:@"Kumiki Deck"];
        [menu addItemWithTitle:@"Einstellungen öffnen" action:@selector(openSettings:) keyEquivalent:@""].target = target;
        [menu addItem:[NSMenuItem separatorItem]];
        [menu addItemWithTitle:@"Beenden" action:@selector(quit:) keyEquivalent:@""].target = target;
        item.menu = menu;
        [app run];
        [[NSStatusBar systemStatusBar] removeStatusItem:item];
        [menu release];
        [target release];
    }
}

void kd_stop_tray(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp stop:nil];
        // Wake AppKit so it can observe the stop request even with no input pending.
        NSEvent *event = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
                           modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
        [NSApp postEvent:event atStart:YES];
    });
}

static NSString *app_name(NSRunningApplication *app) {
    return app.bundleURL.lastPathComponent ?: app.executableURL.lastPathComponent;
}

char *kd_frontmost(void) {
    @autoreleasepool {
        return strdup((app_name(NSWorkspace.sharedWorkspace.frontmostApplication) ?: @"").UTF8String);
    }
}

char *kd_running_apps(void) {
    @autoreleasepool {
        NSMutableSet<NSString *> *names = [NSMutableSet set];
        for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
            NSString *name = app_name(app);
            if (app.activationPolicy == NSApplicationActivationPolicyRegular && name) {
                [names addObject:name];
            }
        }
        return strdup([[names allObjects] componentsJoinedByString:@"\n"].UTF8String);
    }
}

int kd_focus(const char *name) {
    @autoreleasepool {
        NSString *query = [NSString stringWithUTF8String:name];
        if (!query.length) return 0;
        for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
            NSString *bundle = app_name(app);
            if ((bundle && [bundle caseInsensitiveCompare:query] == NSOrderedSame) ||
                [app.bundleIdentifier isEqualToString:query] || [app.bundleURL.path isEqualToString:query]) {
                return [app activateWithOptions:0];
            }
        }
        return 0;
    }
}

char *kd_fonts(void) {
    @autoreleasepool {
        CFArrayRef names = CTFontManagerCopyAvailableFontFamilyNames();
        char *result = strdup([(NSArray *)names componentsJoinedByString:@"\n"].UTF8String);
        CFRelease(names);
        return result;
    }
}

int kd_can_post(void) { return CGPreflightPostEventAccess(); }

static int post_key(CGKeyCode key, CGEventFlags flags, const uint16_t *text, int length) {
    CGEventRef down = CGEventCreateKeyboardEvent(NULL, key, true);
    CGEventRef up = CGEventCreateKeyboardEvent(NULL, key, false);
    if (down && up) {
        CGEventSetFlags(down, flags);
        CGEventSetFlags(up, flags);
        if (text) {
            CGEventKeyboardSetUnicodeString(down, length, text);
            CGEventKeyboardSetUnicodeString(up, length, text);
        }
        CGEventPost(kCGHIDEventTap, down);
        CGEventPost(kCGHIDEventTap, up);
    }
    int success = down && up;
    if (down) CFRelease(down);
    if (up) CFRelease(up);
    return success;
}

int kd_hotkey(int key, unsigned int modifiers) { return post_key(key, modifiers, NULL, 0); }
int kd_type(const uint16_t *text, int length) { return post_key(0, 0, text, length); }

int kd_media(int key) {
    @autoreleasepool {
        for (int state = NX_KEYDOWN; state <= NX_KEYUP; state++) {
            NSEvent *event = [NSEvent otherEventWithType:NSEventTypeSystemDefined location:NSZeroPoint
                              modifierFlags:state << 8 timestamp:0 windowNumber:0 context:nil
                              subtype:NX_SUBTYPE_AUX_CONTROL_BUTTONS data1:(key << 16) | (state << 8) data2:-1];
            if (!event.CGEvent) return 0;
            CGEventPost(kCGHIDEventTap, event.CGEvent);
        }
        return 1;
    }
}
