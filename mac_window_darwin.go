package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// useWindowedZoom makes the green button zoom.
//
// Dispatched to the main queue because AppKit window mutations must run on the UI thread.
static void useWindowedZoom() {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *win = [NSApp mainWindow];
        if (win == nil) {
            win = [[NSApp windows] firstObject];
        }
        if (win != nil) {
            NSWindowCollectionBehavior behaviour = [win collectionBehavior];
            behaviour &= ~(NSWindowCollectionBehaviorFullScreenPrimary | NSWindowCollectionBehaviorFullScreenAuxiliary);
            behaviour |= NSWindowCollectionBehaviorFullScreenNone;
            [win setCollectionBehavior:behaviour];
        }
    });
}
*/
import "C"

// useWindowedZoom switches the green button from fullscreen to windowed zoom.
func useWindowedZoom() {
	C.useWindowedZoom()
}
